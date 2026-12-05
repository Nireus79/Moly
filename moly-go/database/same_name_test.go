package database

import (
	"path/filepath"
	"strings"
	"testing"

	"moly/models"
)

// A name is a hint, not an identity: the second John is not the first John.

func johnColleague(t *testing.T) (*MemoryStore, ApplyOptions) {
	t.Helper()
	s, o := memoryTestStore(t)
	s.db.Exec(`PRAGMA foreign_keys = ON`)
	o.Sources = []string{"my colleague John is slow with invoices"}
	r, err := s.Apply(o, []models.MemoryOp{
		{Op: models.OpAddPerson, Name: "John", Evidence: "my colleague John"},
		{Op: models.OpSetRole, Person: "new1", Role: "colleague", Of: models.MemoryUser, Evidence: "my colleague John"},
		{Op: models.OpAddFact, Person: "new1", Fact: "is slow with invoices", Evidence: "slow with invoices"},
	})
	if err != nil || !r[0].Applied || !r[1].Applied || !r[2].Applied {
		t.Fatalf("setup %+v %v", r, err)
	}
	return s, o
}

func count(t *testing.T, s *MemoryStore, q string, args ...interface{}) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestASecondJohnIsASecondPersonWhenTheModelSaysSo(t *testing.T) {
	s, o := johnColleague(t)
	o2 := earlierOpts(o)
	o2.Sources = []string{"my plumber John is coming on Monday"}
	r, _ := s.Apply(o2, []models.MemoryOp{
		{Op: models.OpAddPerson, Name: "John", Distinct: true, Evidence: "my plumber John"},
		{Op: models.OpSetRole, Person: "new1", Role: "plumber", Of: models.MemoryUser, Evidence: "my plumber John"},
	})
	if !r[0].Applied || r[0].Person == "p1" || !r[1].Applied {
		t.Fatalf("a new person: %+v", r)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM memory_people WHERE name = 'John' AND status = 'active'`); n != 2 {
		t.Fatalf("%d Johns, want 2", n)
	}
	// the plumber has the plumber's role only; the colleague keeps his notes
	m, _ := s.Snapshot("u1", "c2")
	if len(m.People) != 1 || len(m.People[0].Roles) != 1 || m.People[0].Roles[0].Role != "plumber" || len(m.Facts) != 0 {
		t.Fatalf("c2 holds only the plumber: %+v %+v", m.People, m.Facts)
	}
	old, _ := s.Snapshot("u1", "c1")
	if len(old.People) != 1 || old.People[0].Roles[0].Role != "colleague" || len(old.Facts) != 1 {
		t.Fatalf("c1 still holds the colleague: %+v", old)
	}
}

func TestWithoutDistinctTheNameIsTheOnePersonTheUserHas(t *testing.T) {
	s, o := johnColleague(t)
	o2 := earlierOpts(o)
	o2.Sources = []string{"John called"}
	r, _ := s.Apply(o2, []models.MemoryOp{{Op: models.OpAddPerson, Name: "John", Evidence: "John called"}})
	if !r[0].Applied || r[0].Person != "p1" {
		t.Fatalf("linked to the John known: %+v", r[0])
	}
	if n := count(t, s, `SELECT COUNT(*) FROM memory_people WHERE name = 'John'`); n != 1 {
		t.Fatalf("no second John was made: %d", n)
	}
}

func TestWhenSeveralPeopleHaveTheNameTheModelMustSayWhich(t *testing.T) {
	s, o := johnColleague(t)
	o2 := earlierOpts(o)
	o2.Sources = []string{"my plumber John"}
	s.Apply(o2, []models.MemoryOp{{Op: models.OpAddPerson, Name: "John", Distinct: true, Evidence: "my plumber John"}})
	o3 := o
	o3.ConversationID, o3.MessageID = "c3", "m3"
	s.db.Exec(`INSERT INTO conversations (id, user_id, name, created_at, updated_at) VALUES ('c3', 'u1', 'n', 1, 1)`)
	o3.Sources = []string{"John called"}
	r, _ := s.Apply(o3, []models.MemoryOp{{Op: models.OpAddPerson, Name: "John", Evidence: "John called"}})
	if r[0].Applied || !strings.Contains(r[0].Reason, "several people") {
		t.Fatalf("an ambiguous name is not guessed: %+v", r[0])
	}
	if m, _ := s.Snapshot("u1", "c3"); len(m.People) != 0 {
		t.Fatalf("nobody was linked: %+v", m.People)
	}
}

func TestEveryJohnIsOfferedToTheUpdateButNotWhenTheConversationHasItsOwn(t *testing.T) {
	s, o := johnColleague(t)
	o2 := earlierOpts(o)
	o2.Sources = []string{"my plumber John"}
	s.Apply(o2, []models.MemoryOp{{Op: models.OpAddPerson, Name: "John", Distinct: true, Evidence: "my plumber John"}})
	s.db.Exec(`INSERT INTO conversations (id, user_id, name, created_at, updated_at) VALUES ('c3', 'u1', 'n', 1, 1)`)
	m, _ := s.SnapshotFor("u1", "c3", []string{"John called"})
	if len(m.People) != 2 || !m.People[0].KnownFromEarlier || !m.People[1].KnownFromEarlier {
		t.Fatalf("both Johns are offered: %+v", m.People)
	}
	// c2 has its own John (the plumber): the colleague is not offered again there
	m2, _ := s.SnapshotFor("u1", "c2", []string{"John called again"})
	if len(m2.People) != 1 || m2.People[0].KnownFromEarlier {
		t.Fatalf("only the John of this conversation: %+v", m2.People)
	}
}

func TestLinkPersonJoinsTheEarlierPersonOnlyWhenTheUserNamesHer(t *testing.T) {
	s, o := johnColleague(t)
	o2 := earlierOpts(o)
	o2.Sources = []string{"I have to call someone"}
	if r, _ := s.Apply(o2, []models.MemoryOp{{Op: models.OpLinkPerson, Person: "p1", Evidence: "call someone"}}); r[0].Applied {
		t.Fatalf("not named, not linked: %+v", r[0])
	}
	o2.Sources = []string{"John called me about the invoices"}
	if r, _ := s.Apply(o2, []models.MemoryOp{{Op: models.OpLinkPerson, Person: "p1", Evidence: "John called me"}}); !r[0].Applied {
		t.Fatalf("named, linked: %+v", r[0])
	}
	if m, _ := s.Snapshot("u1", "c2"); len(m.People) != 1 || m.People[0].Name != "John" {
		t.Fatalf("c2 now mentions John: %+v", m.People)
	}
}

func TestNamingAnUnnamedPersonWithDistinctDoesNotMergeHerIntoTheJohnKnown(t *testing.T) {
	s, o := johnColleague(t)
	o2 := earlierOpts(o)
	o2.Sources = []string{"my plumber is late. His name is John."}
	r, _ := s.Apply(o2, []models.MemoryOp{
		{Op: models.OpAddPerson, Label: "plumber", Evidence: "my plumber"},
		{Op: models.OpNamePerson, Person: "new1", Name: "John", Distinct: true, Evidence: "His name is John"},
	})
	if !r[0].Applied || !r[1].Applied || r[1].Person == "p1" {
		t.Fatalf("named, not merged: %+v", r)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM memory_people WHERE name = 'John' AND status = 'active'`); n != 2 {
		t.Fatalf("%d Johns, want 2", n)
	}
}

func TestAnEarlierJohnCanBeTheTargetOfAMergeWhenTheUserNamesHim(t *testing.T) {
	s, o := johnColleague(t)
	o2 := earlierOpts(o)
	o2.Sources = []string{"my colleague is slow. His name is John."}
	r, _ := s.Apply(o2, []models.MemoryOp{
		{Op: models.OpAddPerson, Label: "colleague", Evidence: "my colleague"},
		{Op: models.OpMergePerson, Person: "new1", Into: "p1", Evidence: "His name is John"},
	})
	if !r[1].Applied {
		t.Fatalf("merge into the earlier John: %+v", r)
	}
	m, _ := s.Snapshot("u1", "c2")
	if len(m.People) != 1 || m.People[0].Name != "John" || len(m.People[0].Roles) != 1 {
		t.Fatalf("c2 mentions the John known: %+v", m.People)
	}
}

func TestTheUpgradeFromVersion11AllowsTwoPeopleWithOneName(t *testing.T) {
	db, err := initWithKey(filepath.Join(t.TempDir(), "up.db"), testKey(t))
	if err != nil {
		t.Fatal(err)
	}
	c := db.GetConnection()
	if _, err := c.Exec(`DROP INDEX idx_memory_people_name; DROP INDEX idx_contacts_named;
		CREATE UNIQUE INDEX idx_memory_people_named ON memory_people(user_id, name COLLATE NOCASE) WHERE name != '' AND status = 'active';
		CREATE UNIQUE INDEX idx_contacts_named ON contacts(user_id, name) WHERE name_status = 'named';
		PRAGMA user_version = 11;`); err != nil {
		t.Fatal(err)
	}
	if err := db.applySchema(); err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	c.Exec(`INSERT INTO users (id, created_at, last_active) VALUES ('u1', 1, 1)`)
	c.Exec(`INSERT INTO conversations (id, user_id, name, created_at, updated_at) VALUES ('c1', 'u1', 'n', 1, 1)`)
	for i := 0; i < 2; i++ {
		if _, err := c.Exec(`INSERT INTO memory_people (user_id, conversation_id, name, name_status, created_at, updated_at) VALUES ('u1', 'c1', 'John', 'named', 1, 1)`); err != nil {
			t.Fatalf("a second John after the upgrade: %v", err)
		}
		if _, err := c.Exec(`INSERT INTO contacts (user_id, name, name_status, relationship, created_via, "status", created_at, updated_at, first_mentioned_at, last_mentioned_at) VALUES ('u1', 'John', 'named', 'other', 'conversation', 'active', 1, 1, 1, 1)`); err != nil {
			t.Fatalf("a second John contact after the upgrade: %v", err)
		}
	}
}

// The contacts (the reply side's people) follow the memory: two Johns are two contacts, and a conversation is told only about the John it is about.
func TestTwoJohnsAreTwoContactsAndTheReplyIsToldOnlyTheOneLinkedToTheConversation(t *testing.T) {
	db, s, o := peopleDB(t)
	repo := NewContactRepository(db)
	o.Sources = []string{"my colleague John is slow with invoices"}
	s.Apply(o, []models.MemoryOp{
		{Op: models.OpAddPerson, Name: "John", Evidence: "my colleague John"},
		{Op: models.OpSetRole, Person: "new1", Role: "colleague", Of: models.MemoryUser, Evidence: "my colleague John"},
	})
	if err := s.ProjectToContacts(repo.InConversation("c1"), "u1", "c1"); err != nil {
		t.Fatal(err)
	}
	o2 := o
	o2.ConversationID, o2.MessageID = "c2", "m2"
	o2.Sources = []string{"my plumber John is coming on Monday"}
	s.Apply(o2, []models.MemoryOp{
		{Op: models.OpAddPerson, Name: "John", Distinct: true, Evidence: "my plumber John"},
		{Op: models.OpSetRole, Person: "new1", Role: "plumber", Of: models.MemoryUser, Evidence: "my plumber John"},
	})
	if err := s.ProjectToContacts(repo.InConversation("c2"), "u1", "c2"); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, db, `SELECT COUNT(*) FROM contacts WHERE name = 'John' AND user_id = 'u1'`); n != 2 {
		t.Fatalf("%d John contacts, want 2", n)
	}
	var roles []string
	rows, _ := db.GetConnection().Query(`SELECT contact_role FROM contacts WHERE name = 'John' ORDER BY id`)
	for rows.Next() {
		var r string
		rows.Scan(&r)
		roles = append(roles, r)
	}
	rows.Close()
	if strings.Join(roles, ",") != "colleague,plumber" {
		t.Fatalf("each John keeps his own role: %v", roles)
	}
	b := &AnalysisContextBuilder{db: db}
	told := func(conv string) []string {
		var out []string
		for _, c := range b.extractRelevantContacts("u1", conv, []models.Message{{Role: "user", Content: "John called"}}) {
			out = append(out, c.ContactRole)
		}
		return out
	}
	if got := told("c2"); strings.Join(got, ",") != "plumber" {
		t.Fatalf("c2 is about the plumber: %v", got)
	}
	if got := told("c1"); strings.Join(got, ",") != "colleague" {
		t.Fatalf("c1 is about the colleague: %v", got)
	}
	// a conversation that has not decided which John: neither is told
	db.GetConnection().Exec(`INSERT INTO conversations (id, user_id, name, created_at, updated_at) VALUES ('c3', 'u1', 'n', 1, 1)`)
	if got := told("c3"); len(got) != 0 {
		t.Fatalf("c3 has not decided which John: %v", got)
	}
	// once it links the colleague, only he is told
	o3 := o
	o3.ConversationID, o3.MessageID, o3.Sources = "c3", "m3", []string{"John called about the invoices"}
	if r, _ := s.Apply(o3, []models.MemoryOp{{Op: models.OpLinkPerson, Person: "p1", Evidence: "John called"}}); !r[0].Applied {
		t.Fatalf("%+v", r)
	}
	if got := told("c3"); strings.Join(got, ",") != "colleague" {
		t.Fatalf("c3 now about the colleague: %v", got)
	}
}

// Found live: after a wrong answer ("the plumber") the other John must stay offered, or "no, I meant my colleague" can only make a third John.
func TestAfterLinkingOneJohnTheOtherJohnIsStillOfferedForACorrection(t *testing.T) {
	s, o := johnColleague(t)
	o2 := earlierOpts(o)
	o2.Sources = []string{"my plumber John"}
	s.Apply(o2, []models.MemoryOp{{Op: models.OpAddPerson, Name: "John", Distinct: true, Evidence: "my plumber John"}})
	s.db.Exec(`INSERT INTO conversations (id, user_id, name, created_at, updated_at) VALUES ('c3', 'u1', 'n', 1, 1)`)
	o3 := o
	o3.ConversationID, o3.MessageID, o3.Sources = "c3", "m3", []string{"The plumber John."}
	if r, _ := s.Apply(o3, []models.MemoryOp{{Op: models.OpLinkPerson, Person: "p2", Evidence: "The plumber John"}}); !r[0].Applied {
		t.Fatalf("%+v", r)
	}
	m, _ := s.SnapshotFor("u1", "c3", []string{"No, I meant my colleague John."})
	var linked, earlier int
	for _, p := range m.People {
		if p.KnownFromEarlier {
			earlier++
		} else {
			linked++
		}
	}
	if linked != 1 || earlier != 1 {
		t.Fatalf("the linked plumber and the colleague are both listed: %+v", m.People)
	}
}

func TestUnlinkPersonUndoesAWrongLinkAndTheReplyStopsBeingToldHim(t *testing.T) {
	db, s, o := peopleDB(t)
	repo := NewContactRepository(db)
	o.Sources = []string{"my colleague John is slow with invoices"}
	s.Apply(o, []models.MemoryOp{
		{Op: models.OpAddPerson, Name: "John", Evidence: "my colleague John"},
		{Op: models.OpSetRole, Person: "new1", Role: "colleague", Of: models.MemoryUser, Evidence: "my colleague John"},
	})
	s.ProjectToContacts(repo.InConversation("c1"), "u1", "c1")
	o2 := o
	o2.ConversationID, o2.MessageID, o2.Sources = "c2", "m2", []string{"John called about Friday"}
	if r, _ := s.Apply(o2, []models.MemoryOp{{Op: models.OpLinkPerson, Person: "p1", Evidence: "John called"}}); !r[0].Applied {
		t.Fatalf("%+v", r)
	}
	b := &AnalysisContextBuilder{db: db}
	told := func() int {
		return len(b.extractRelevantContacts("u1", "c2", []models.Message{{Role: "user", Content: "John called about Friday"}}))
	}
	if told() != 1 {
		t.Fatal("linked: the reply is told")
	}
	o2.Sources = []string{"No, not that John."}
	if r, _ := s.Apply(o2, []models.MemoryOp{{Op: models.OpUnlinkPerson, Person: "p1", Evidence: "not that John"}}); !r[0].Applied {
		t.Fatalf("unlinked: %+v", r[0])
	}
	if told() != 0 {
		t.Fatal("unlinked: the reply is not told")
	}
	if m, _ := s.Snapshot("u1", "c2"); len(m.People) != 0 {
		t.Fatalf("c2 no longer mentions him: %+v", m.People)
	}
	// a person who began in the conversation cannot be unlinked, and nor can one who was never linked
	if r, _ := s.Apply(o2, []models.MemoryOp{{Op: models.OpUnlinkPerson, Person: "p1", Evidence: "not that John"}}); r[0].Applied {
		t.Fatalf("nothing to unlink: %+v", r[0])
	}
	o.Sources = []string{"not that John"}
	if r, _ := s.Apply(o, []models.MemoryOp{{Op: models.OpUnlinkPerson, Person: "p1", Evidence: "not that John"}}); r[0].Applied {
		t.Fatalf("the person began here: %+v", r[0])
	}
	if m, _ := s.Snapshot("u1", "c1"); len(m.People) != 1 {
		t.Fatalf("c1 keeps his own person: %+v", m.People)
	}
}
