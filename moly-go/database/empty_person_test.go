package database

import (
	"testing"

	"moly/models"
)

// A person who is only named ("I need to talk to Dana") is saved with nothing in her, to be filled later. That must cause no complication anywhere.
func TestAPersonSavedWithNothingInHerIsListedFilledLaterDeletedAndToldToTheReplyAsAName(t *testing.T) {
	db, s, o := peopleDB(t)
	repo := NewContactRepository(db)
	o.Sources = []string{"I need to talk to Dana."}
	if r, _ := s.Apply(o, []models.MemoryOp{{Op: models.OpAddPerson, Name: "Dana", Evidence: "talk to Dana"}}); !r[0].Applied {
		t.Fatalf("%+v", r)
	}
	if err := s.ProjectToContacts(repo.InConversation("c1"), "u1", "c1"); err != nil {
		t.Fatal(err)
	}
	// listed, with nothing in her
	people, err := s.ListPeople("u1")
	if err != nil || len(people) != 1 || people[0].Name != "Dana" || len(people[0].Roles)+len(people[0].Traits)+len(people[0].Facts) != 0 {
		t.Fatalf("listed empty: %+v %v", people, err)
	}
	// the reply is told her name and nothing invented about her
	b := &AnalysisContextBuilder{db: db}
	told := b.extractRelevantContacts("u1", "c1", []models.Message{{Role: "user", Content: "I need to talk to Dana."}})
	if len(told) != 1 || PersonLine(&told[0]) != "Dana" {
		t.Fatalf("the reply knows only the name: %+v", told)
	}
	// filled later, in another conversation: the same Dana, no second one
	o2 := earlierOpts(o)
	o2.Sources = []string{"Dana is my manager, and she is strict about deadlines."}
	r, _ := s.Apply(o2, []models.MemoryOp{
		{Op: models.OpLinkPerson, Person: "p1", Evidence: "Dana is my manager"},
		{Op: models.OpSetRole, Person: "p1", Role: "manager", Of: models.MemoryUser, Evidence: "Dana is my manager"},
		{Op: models.OpAddTrait, Person: "p1", Trait: "strict about deadlines", Evidence: "strict about deadlines"},
	})
	for i, x := range r {
		if !x.Applied {
			t.Fatalf("op %d: %+v", i, x)
		}
	}
	people, _ = s.ListPeople("u1")
	if len(people) != 1 || len(people[0].Roles) != 1 || len(people[0].Traits) != 1 {
		t.Fatalf("one Dana, now filled: %+v", people)
	}
	// a plain mention of "Dana" again, without distinct, links the one Dana and does not make another
	db.GetConnection().Exec(`INSERT INTO conversations (id, user_id, name, created_at, updated_at) VALUES ('c3', 'u1', 'n', 1, 1)`)
	o3 := o
	o3.ConversationID, o3.MessageID, o3.Sources = "c3", "m3", []string{"Dana called again."}
	r, _ = s.Apply(o3, []models.MemoryOp{{Op: models.OpAddPerson, Name: "Dana", Evidence: "Dana called"}})
	if !r[0].Applied {
		t.Fatalf("%+v", r[0])
	}
	if people, _ = s.ListPeople("u1"); len(people) != 1 {
		t.Fatalf("still one Dana: %+v", people)
	}
	// delete: she and her contact go
	if err := s.DeletePerson("u1", people[0].ID); err != nil {
		t.Fatal(err)
	}
	if people, _ = s.ListPeople("u1"); len(people) != 0 {
		t.Fatalf("deleted: %+v", people)
	}
	if got := b.extractRelevantContacts("u1", "c1", []models.Message{{Role: "user", Content: "Dana"}}); len(got) != 0 {
		t.Fatalf("the reply no longer knows her: %+v", got)
	}
}

// Deleting an empty person who was never filled works the same.
func TestAnEmptyPersonCanBeDeletedRenamedAndStaysOneContact(t *testing.T) {
	db, s, o := peopleDB(t)
	repo := NewContactRepository(db)
	o.Sources = []string{"I need to talk to Dana."}
	s.Apply(o, []models.MemoryOp{{Op: models.OpAddPerson, Name: "Dana", Evidence: "talk to Dana"}})
	s.ProjectToContacts(repo.InConversation("c1"), "u1", "c1")
	people, _ := s.ListPeople("u1")
	if err := s.RenamePerson("u1", people[0].ID, "Dana K."); err != nil {
		t.Fatal(err)
	}
	s.ProjectToContacts(repo.InConversation("c1"), "u1", "c1")
	cs, _ := repo.GetByUserID("u1")
	if len(cs) != 1 || cs[0].Name != "Dana K." {
		t.Fatalf("one contact, renamed: %+v", cs)
	}
	if err := s.DeletePerson("u1", people[0].ID); err != nil {
		t.Fatal(err)
	}
	if cs, _ = repo.GetByUserID("u1"); len(cs) != 0 {
		t.Fatalf("the contact goes with her: %+v", cs)
	}
}
