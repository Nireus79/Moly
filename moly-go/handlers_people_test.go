package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func peopleMux(srv *APIServer) *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/people", srv.PeopleListHandler)
	m.HandleFunc("DELETE /api/people/{personID}", srv.PersonHandler)
	m.HandleFunc("PUT /api/people/{personID}", srv.PersonHandler)
	m.HandleFunc("DELETE /api/people/{personID}/{kind}/{entryID}", srv.PersonHandler)
	m.HandleFunc("PUT /api/people/{personID}/{kind}/{entryID}", srv.PersonHandler)
	return m
}

func peopleCall(m *http.ServeMux, method, path, token, body string) (int, map[string]interface{}) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	m.ServeHTTP(w, req)
	var out map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestThePeopleRoutesListEditAndMakeMolyForget(t *testing.T) {
	srv, db, userID, token := memoryModeServer(t, func(prompt string) string {
		if strings.Contains(lastMessage(prompt), "my manager Dana") {
			return `{"ops": [{"op":"add_person","name":"Dana","evidence":"Dana"},{"op":"set_role","person":"new1","role":"manager","of":"user","evidence":"my manager Dana"},{"op":"add_trait","person":"new1","trait":"strict about deadlines","evidence":"my manager Dana"}], "next": {"action":"answer"}}`
		}
		return `{"ops": [], "next": {"action":"answer"}}`
	})
	// the other scenarios share this database and read person ids ("p1") from their scripts: leave the id counters where they were
	seq := map[string]int64{}
	for _, tb := range []string{"memory_people", "memory_roles", "memory_traits", "memory_facts", "memory_ops", "memory_questions"} {
		var n int64
		db.GetConnection().QueryRow(`SELECT COALESCE((SELECT seq FROM sqlite_sequence WHERE name = ?), 0)`, tb).Scan(&n)
		seq[tb] = n
	}
	t.Cleanup(func() {
		for tb, n := range seq {
			db.GetConnection().Exec(`UPDATE sqlite_sequence SET seq = ? WHERE name = ?`, n, tb)
		}
	})
	_, convID, _ := sendMessage(t, srv, token, "", "Hi Moly")
	sendMessage(t, srv, token, convID, "I need help with my manager Dana.")
	m := peopleMux(srv)

	if code, _ := peopleCall(m, "GET", "/api/people", "", ""); code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", code)
	}
	code, out := peopleCall(m, "GET", "/api/people", token, "")
	list, _ := out["people"].([]interface{})
	if code != 200 || len(list) != 1 {
		t.Fatalf("%d %v", code, out)
	}
	p := list[0].(map[string]interface{})
	pid := int64(p["id"].(float64))
	base := "/api/people/" + itoa(pid)
	trait := p["traits"].([]interface{})[0].(map[string]interface{})
	tpath := base + "/trait/" + itoa(int64(trait["id"].(float64)))

	if code, _ := peopleCall(m, "PUT", tpath, token, `{"text":"fair but firm"}`); code != 200 {
		t.Fatalf("edit trait: %d", code)
	}
	if code, _ := peopleCall(m, "PUT", tpath, token, `{"text":""}`); code != 400 {
		t.Fatalf("empty text: %d", code)
	}
	if code, _ := peopleCall(m, "PUT", base, token, `{"name":"Danae"}`); code != 200 {
		t.Fatalf("rename: %d", code)
	}
	if code, _ := peopleCall(m, "PUT", base+"/nonsense/1", token, `{"text":"x"}`); code != 404 {
		t.Fatalf("unknown kind: %d", code)
	}
	if code, _ := peopleCall(m, "PUT", "/api/people/abc", token, `{"name":"x"}`); code != 404 {
		t.Fatalf("bad id: %d", code)
	}
	if rows := contactsFor(t, db, userID); len(rows) != 1 || rows[0].Name != "Danae" {
		t.Fatalf("contact follows: %+v", rows)
	}
	if code, _ := peopleCall(m, "DELETE", tpath, token, ""); code != 200 {
		t.Fatalf("delete trait: %d", code)
	}
	if code, _ := peopleCall(m, "DELETE", base, token, ""); code != 200 {
		t.Fatalf("delete person: %d", code)
	}
	if code, _ := peopleCall(m, "DELETE", base, token, ""); code != 404 {
		t.Fatalf("second delete: %d", code)
	}
	if rows := contactsFor(t, db, userID); len(rows) != 0 {
		t.Fatalf("Moly still reads her: %+v", rows)
	}
	if _, out = peopleCall(m, "GET", "/api/people", token, ""); len(out["people"].([]interface{})) != 0 {
		t.Fatalf("list after delete: %v", out)
	}
}

func itoa(n int64) string { return fmtInt(n) }

func fmtInt(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
