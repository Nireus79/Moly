package database

import (
	"path/filepath"
	"testing"
	"time"

	"moly/models"
)

func peopleDB(t *testing.T) (*Database, *MemoryStore, ApplyOptions) {
	t.Helper()
	db, err := initWithKey(filepath.Join(t.TempDir(), "p.db"), testKey(t))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	c := db.GetConnection()
	c.Exec(`PRAGMA foreign_keys = ON`)
	for _, u := range []string{"u1", "u2"} {
		c.Exec(`INSERT INTO users (id, created_at, last_active) VALUES (?, ?, ?)`, u, now, now)
	}
	for _, cv := range [][2]string{{"c1", "u1"}, {"c2", "u1"}, {"c9", "u2"}} {
		c.Exec(`INSERT INTO conversations (id, user_id, name, created_at, updated_at) VALUES (?, ?, 'n', ?, ?)`, cv[0], cv[1], now, now)
	}
	return db, NewMemoryStore(c), ApplyOptions{UserID: "u1", ConversationID: "c1", MessageID: "m1"}
}

func countRows(t *testing.T, db *Database, q string, args ...interface{}) int {
	t.Helper()
	var n int
	if err := db.GetConnection().QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Finding pinned before a people screen relies on the two stores.
func TestWhatDeletingTheOnlyConversationOfANamedPersonLeavesInTheContacts(t *testing.T) {
	db, s, o := peopleDB(t)
	o.Sources = []string{"my manager Dana"}
	s.Apply(o, []models.MemoryOp{
		{Op: models.OpAddPerson, Name: "Dana", Evidence: "Dana"},
		{Op: models.OpSetRole, Person: "new1", Role: "manager", Of: models.MemoryUser, Evidence: "my manager Dana"},
	})
	if err := s.ProjectToContacts(NewContactRepository(db).InConversation("c1"), "u1", "c1"); err != nil {
		t.Fatal(err)
	}
	if countRows(t, db, `SELECT COUNT(*) FROM contacts WHERE user_id='u1' AND name='Dana'`) != 1 {
		t.Fatal("setup: Dana is projected")
	}
	if err := DeleteConversationData(db.GetConnection(), "u1", "c1"); err != nil {
		t.Fatal(err)
	}
	mem := countRows(t, db, `SELECT COUNT(*) FROM memory_people WHERE name='Dana'`)
	con := countRows(t, db, `SELECT COUNT(*) FROM contacts WHERE user_id='u1' AND name='Dana'`)
	t.Logf("after deleting her only conversation: memory people %d, contacts %d", mem, con)
	if mem != con {
		t.Fatalf("the two stores disagree: memory %d, contacts %d", mem, con)
	}
}

func TestAPersonAnotherConversationMentionsKeepsHerContactWhenOneConversationIsDeleted(t *testing.T) {
	db, s, o := peopleDB(t)
	o.Sources = []string{"my manager Dana"}
	s.Apply(o, []models.MemoryOp{{Op: models.OpAddPerson, Name: "Dana", Evidence: "Dana"}})
	o2 := o
	o2.ConversationID, o2.MessageID, o2.Sources = "c2", "m2", []string{"Dana again"}
	s.Apply(o2, []models.MemoryOp{{Op: models.OpAddPerson, Name: "Dana", Evidence: "Dana"}})
	s.ProjectToContacts(NewContactRepository(db).InConversation("c1"), "u1", "c1")
	if err := DeleteConversationData(db.GetConnection(), "u1", "c1"); err != nil {
		t.Fatal(err)
	}
	if countRows(t, db, `SELECT COUNT(*) FROM memory_people WHERE name='Dana'`) != 1 || countRows(t, db, `SELECT COUNT(*) FROM contacts WHERE name='Dana'`) != 1 {
		t.Fatal("Dana stays in both stores while another conversation mentions her")
	}
}
