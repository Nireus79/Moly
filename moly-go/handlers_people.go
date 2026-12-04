package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"moly/database"
	"moly/schema"
)

// The people screen's routes: what Moly remembers of each named person, to see, correct and delete. Memory-based and scoped by the user's token
// (the older /api/contacts routes work on the projection and cannot make Moly forget a person).

func (srv *APIServer) peopleUser(w http.ResponseWriter, r *http.Request) (string, *database.MemoryStore, bool) {
	userID, err := extractAndValidateToken(r, srv.database)
	if err != nil {
		schema.RespondError(w, http.StatusUnauthorized, err.Error())
		return "", nil, false
	}
	return userID, database.NewMemoryStore(srv.database.GetConnection()), true
}

func peopleError(w http.ResponseWriter, err error) {
	switch {
	case err == nil:
	case errors.Is(err, database.ErrNotFound):
		schema.RespondError(w, http.StatusNotFound, "Not found")
	case errors.Is(err, database.ErrInvalid):
		schema.RespondError(w, http.StatusBadRequest, "That text cannot be used")
	default:
		schema.RespondError(w, http.StatusInternalServerError, "Could not change what Moly remembers")
	}
}

func (srv *APIServer) PeopleListHandler(w http.ResponseWriter, r *http.Request) {
	userID, store, ok := srv.peopleUser(w, r)
	if !ok {
		return
	}
	people, err := store.ListPeople(userID)
	if err != nil {
		schema.RespondError(w, http.StatusInternalServerError, "Could not read the people")
		return
	}
	schema.RespondSuccess(w, http.StatusOK, "people", people)
}

func (srv *APIServer) PersonHandler(w http.ResponseWriter, r *http.Request) {
	userID, store, ok := srv.peopleUser(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("personID"), 10, 64)
	if err != nil {
		schema.RespondError(w, http.StatusNotFound, "Not found")
		return
	}
	kind, entry := r.PathValue("kind"), r.PathValue("entryID")
	var entryID int64
	if kind != "" {
		if entryID, err = strconv.ParseInt(entry, 10, 64); err != nil {
			schema.RespondError(w, http.StatusNotFound, "Not found")
			return
		}
	}
	var body struct {
		Name string `json:"name"`
		Text string `json:"text"`
	}
	if r.Method == http.MethodPut {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			schema.RespondError(w, http.StatusBadRequest, "Invalid request")
			return
		}
	}
	switch {
	case r.Method == http.MethodDelete && kind == "":
		err = store.DeletePerson(userID, id)
	case r.Method == http.MethodDelete:
		err = store.DeleteEntry(userID, id, kind, entryID)
	case r.Method == http.MethodPut && kind == "":
		err = store.RenamePerson(userID, id, body.Name)
	default:
		err = store.EditEntry(userID, id, kind, entryID, body.Text)
	}
	if err != nil {
		peopleError(w, err)
		return
	}
	schema.RespondSuccess(w, http.StatusOK, "ok", true)
}
