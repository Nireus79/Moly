package database

import (
	"testing"

	"moly/models"
)

func danaWithNotes(t *testing.T) (*Database, *MemoryStore, int64) {
	t.Helper()
	db, s, o := peopleDB(t)
	o.Sources = []string{"my manager Dana is strict about deadlines"}
	s.Apply(o, []models.MemoryOp{
		{Op: models.OpAddPerson, Name: "Dana", Evidence: "Dana"},
		{Op: models.OpSetRole, Person: "new1", Role: "manager", Of: models.MemoryUser, Evidence: "my manager Dana"},
		{Op: models.OpAddTrait, Person: "new1", Trait: "strict about deadlines", Evidence: "strict about deadlines"},
		{Op: models.OpAddFact, Person: "new1", Fact: "wants reports on Mondays", Evidence: "strict about deadlines"},
		{Op: models.OpSetGoal, Goal: "ask Dana for Friday off", Evidence: "my manager Dana"},
	})
	if err := s.ProjectToContacts(NewContactRepository(db).InConversation("c1"), "u1", "c1"); err != nil {
		t.Fatal(err)
	}
	var id int64
	db.GetConnection().QueryRow(`SELECT id FROM memory_people WHERE name='Dana'`).Scan(&id)
	return db, s, id
}

func TestThePeopleListShowsWhatMolyKnows(t *testing.T) {
	_, s, id := danaWithNotes(t)
	list, err := s.ListPeople("u1")
	if err != nil || len(list) != 1 {
		t.Fatalf("%+v %v", list, err)
	}
	p := list[0]
	if p.ID != id || p.Name != "Dana" || len(p.Roles) != 1 || p.Roles[0].Role != "manager" || p.Roles[0].Of != "you" ||
		len(p.Traits) != 1 || len(p.Facts) != 1 || p.Facts[0].Evidence == "" || len(p.Matters) != 2 || p.Matters[0].Said != "strict about deadlines" || p.Matters[1].Said != "my manager Dana" {
		t.Fatalf("%+v", p)
	}
	if other, _ := s.ListPeople("u2"); len(other) != 0 {
		t.Fatalf("another user sees %+v", other)
	}
}

func TestDeletingAPersonRemovesMemoryContactAndNotes(t *testing.T) {
	db, s, id := danaWithNotes(t)
	if err := s.DeletePerson("u2", id); err != ErrNotFound {
		t.Fatalf("another user: %v", err)
	}
	if err := s.DeletePerson("u1", id); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`SELECT COUNT(*) FROM memory_people`, `SELECT COUNT(*) FROM memory_roles`, `SELECT COUNT(*) FROM memory_traits`,
		`SELECT COUNT(*) FROM memory_facts`, `SELECT COUNT(*) FROM contacts WHERE name='Dana'`, `SELECT COUNT(*) FROM contact_relations`} {
		if n := countRows(t, db, q); n != 0 {
			t.Fatalf("%s left %d", q, n)
		}
	}
	if err := s.DeletePerson("u1", id); err != ErrNotFound {
		t.Fatalf("second delete: %v", err)
	}
	if m, _ := s.SnapshotFor("u1", "c2", []string{"Dana"}); len(m.People) != 0 {
		t.Fatalf("Moly still knows her: %+v", m.People)
	}
}

func TestEditingATraitFactRoleAndNameAreWrittenToTheContactToo(t *testing.T) {
	db, s, id := danaWithNotes(t)
	list, _ := s.ListPeople("u1")
	p := list[0]
	if err := s.EditEntry("u1", id, "trait", p.Traits[0].ID, "fair but firm"); err != nil {
		t.Fatal(err)
	}
	if err := s.EditEntry("u1", id, "fact", p.Facts[0].ID, "wants reports on Tuesdays"); err != nil {
		t.Fatal(err)
	}
	if err := s.EditEntry("u1", id, "role", p.Roles[0].ID, "colleague"); err != nil {
		t.Fatal(err)
	}
	if err := s.RenamePerson("u1", id, "Danae"); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListPeople("u1")
	p = list[0]
	if p.Name != "Danae" || p.Traits[0].Text != "fair but firm" || p.Facts[0].Text != "wants reports on Tuesdays" || p.Roles[0].Role != "colleague" {
		t.Fatalf("%+v", p)
	}
	if countRows(t, db, `SELECT COUNT(*) FROM contacts WHERE name='Danae'`) != 1 || countRows(t, db, `SELECT COUNT(*) FROM contact_relations WHERE relation='colleague'`) != 1 ||
		countRows(t, db, `SELECT COUNT(*) FROM contact_relations WHERE relation='manager'`) != 0 {
		t.Fatal("the contact follows the memory")
	}
}

func TestEditsAreRefusedForBadInputOtherUsersAndOtherPeoplesEntries(t *testing.T) {
	db, s, id := danaWithNotes(t)
	list, _ := s.ListPeople("u1")
	tr := list[0].Traits[0].ID
	if err := s.EditEntry("u1", id, "trait", tr, "   "); err != ErrInvalid {
		t.Fatalf("empty: %v", err)
	}
	long := make([]rune, maxPeopleText+1)
	for i := range long {
		long[i] = 'x'
	}
	if err := s.EditEntry("u1", id, "trait", tr, string(long)); err != ErrInvalid {
		t.Fatalf("long: %v", err)
	}
	if err := s.EditEntry("u2", id, "trait", tr, "x"); err != ErrNotFound {
		t.Fatalf("other user: %v", err)
	}
	if err := s.EditEntry("u1", id, "trait", tr+999, "x"); err != ErrNotFound {
		t.Fatalf("unknown entry: %v", err)
	}
	if err := s.EditEntry("u1", id, "goal", tr, "x"); err != ErrNotFound {
		t.Fatalf("unknown kind: %v", err)
	}
	if err := s.DeleteEntry("u2", id, "fact", list[0].Facts[0].ID); err != ErrNotFound {
		t.Fatalf("other user delete: %v", err)
	}
	// a second person: a name that is taken is refused, and her id does not reach Dana's entries
	o := ApplyOptions{UserID: "u1", ConversationID: "c1", MessageID: "m2", Sources: []string{"Kyle"}}
	s.Apply(o, []models.MemoryOp{{Op: models.OpAddPerson, Name: "Kyle", Evidence: "Kyle"}})
	var kyle int64
	db.GetConnection().QueryRow(`SELECT id FROM memory_people WHERE name='Kyle'`).Scan(&kyle)
	if err := s.RenamePerson("u1", kyle, "dana"); err != ErrInvalid {
		t.Fatalf("name taken: %v", err)
	}
	if err := s.EditEntry("u1", kyle, "trait", tr, "x"); err != ErrNotFound {
		t.Fatalf("Dana's trait through Kyle: %v", err)
	}
	if err := s.DeleteEntry("u1", kyle, "trait", tr); err != ErrNotFound {
		t.Fatalf("Dana's trait deleted through Kyle: %v", err)
	}
	if err := s.DeleteEntry("u1", id, "trait", tr); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteEntry("u1", id, "trait", tr); err != ErrNotFound {
		t.Fatalf("second: %v", err)
	}
}
