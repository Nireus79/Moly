package database

import (
	"strings"
	"testing"

	"moly/models"
)

// A person the user named in one conversation, with a role there.
func danaInC1(t *testing.T) (*MemoryStore, ApplyOptions) {
	t.Helper()
	s, o := memoryTestStore(t)
	s.db.Exec(`PRAGMA foreign_keys = ON`)
	o.Sources = []string{"I need to ask my manager Dana for Friday off"}
	res, err := s.Apply(o, []models.MemoryOp{
		{Op: models.OpAddPerson, Name: "Dana", Evidence: "my manager Dana"},
		{Op: models.OpSetRole, Person: "new1", Role: "manager", Of: models.MemoryUser, Evidence: "my manager Dana"},
	})
	if err != nil || !res[0].Applied || !res[1].Applied {
		t.Fatalf("setup: %+v %v", res, err)
	}
	return s, o
}

func earlierOpts(o ApplyOptions) ApplyOptions {
	o.ConversationID = "c2"
	o.MessageID = "m2"
	return o
}

func hasPerson(m models.Memory, name string) (models.MemoryPerson, bool) {
	for _, p := range m.People {
		if p.Name == name {
			return p, true
		}
	}
	return models.MemoryPerson{}, false
}

// The update call of a new conversation must see the person the user names, with her role, or it asks what the memory holds.
func TestTheUpdateSeesAPersonNamedInAnotherConversationWhenTheNewMessageNamesHer(t *testing.T) {
	s, _ := danaInC1(t)
	m, err := s.SnapshotFor("u1", "c2", []string{"I have to move my Thursday meeting with Dana."})
	if err != nil {
		t.Fatal(err)
	}
	p, ok := hasPerson(m, "Dana")
	if !ok || !p.KnownFromEarlier {
		t.Fatalf("Dana is shown and marked as known from earlier: %+v", m.People)
	}
	if len(p.Roles) != 1 || p.Roles[0].Role != "manager" || p.Roles[0].Of != models.MemoryUser {
		t.Fatalf("her role comes with her: %+v", p.Roles)
	}
}

func TestAPersonFromAnotherConversationIsNotShownWhenTheMessageDoesNotNameHer(t *testing.T) {
	s, _ := danaInC1(t)
	for _, text := range []string{"I have to move my Thursday meeting.", "Dani is late again.", "Danas is not her name."} {
		m, _ := s.SnapshotFor("u1", "c2", []string{text})
		if _, ok := hasPerson(m, "Dana"); ok {
			t.Fatalf("%q does not name Dana, but she is shown", text)
		}
	}
	// a name is found as a word only: "Dan" is not found inside "Dana"
	s2, o := memoryTestStore(t)
	o.Sources = []string{"my colleague Dan"}
	s2.Apply(o, []models.MemoryOp{{Op: models.OpAddPerson, Name: "Dan", Evidence: "Dan"}})
	if m, _ := s2.SnapshotFor("u1", "c2", []string{"Dana called"}); len(m.People) != 0 {
		t.Fatalf("Dan is not Dana: %+v", m.People)
	}
}

// The plain snapshot (the memory screen, the contacts projection, the reply's people) is unchanged: it never adds people of other conversations.
func TestThePlainSnapshotStaysTheMemoryOfOneConversation(t *testing.T) {
	s, _ := danaInC1(t)
	if m, _ := s.Snapshot("u1", "c2"); len(m.People) != 0 {
		t.Fatalf("the plain snapshot of c2 holds nobody: %+v", m.People)
	}
}

func TestAnotherUsersPeopleAreNeverShown(t *testing.T) {
	s, _ := danaInC1(t)
	s.db.Exec(`INSERT INTO users (id, created_at, last_active) VALUES ('u2', 1, 1)`)
	s.db.Exec(`INSERT INTO conversations (id, user_id, name, created_at, updated_at) VALUES ('c9', 'u2', 'n', 1, 1)`)
	if m, _ := s.SnapshotFor("u2", "c9", []string{"Dana"}); len(m.People) != 0 {
		t.Fatalf("u2 has no Dana: %+v", m.People)
	}
}

func TestAPersonOfADeletedConversationIsNotShown(t *testing.T) {
	s, _ := danaInC1(t)
	if err := DeleteConversationData(s.db, "u1", "c1"); err != nil {
		t.Fatal(err)
	}
	if m, _ := s.SnapshotFor("u1", "c2", []string{"Dana"}); len(m.People) != 0 {
		t.Fatalf("Dana went with her only conversation: %+v", m.People)
	}
}

func TestAtMostFiveEarlierPeopleAreShown(t *testing.T) {
	s, o := memoryTestStore(t)
	names := []string{"Anna", "Boris", "Clara", "Dimitri", "Elena", "Fotis", "Georgia"}
	var ops []models.MemoryOp
	for _, n := range names {
		ops = append(ops, models.MemoryOp{Op: models.OpAddPerson, Name: n, Evidence: n})
	}
	o.Sources = []string{"Anna Boris Clara Dimitri Elena Fotis Georgia"}
	s.Apply(o, ops)
	m, _ := s.SnapshotFor("u1", "c2", []string{"Anna Boris Clara Dimitri Elena Fotis Georgia"})
	if len(m.People) != maxEarlierPeople {
		t.Fatalf("%d shown, want %d", len(m.People), maxEarlierPeople)
	}
}

// An operation that uses the earlier person joins her to this conversation, but only when the user's own words name her now.
func TestAnOperationOnAnEarlierPersonJoinsHerToTheConversationWhenTheUserNamesHer(t *testing.T) {
	s, o := danaInC1(t)
	o2 := earlierOpts(o)
	o2.Sources = []string{"I have to move my Thursday meeting with Dana. She is fair but strict about deadlines."}
	r, err := s.Apply(o2, []models.MemoryOp{{Op: models.OpAddTrait, Person: "p1", Trait: "fair but strict about deadlines", Evidence: "fair but strict about deadlines"}})
	if err != nil || !r[0].Applied {
		t.Fatalf("the trait is applied: %+v %v", r, err)
	}
	m, _ := s.Snapshot("u1", "c2")
	p, ok := hasPerson(m, "Dana")
	if !ok || p.KnownFromEarlier || len(p.Roles) != 1 || p.Roles[0].Role != "manager" {
		t.Fatalf("Dana now belongs to c2 with her role: %+v", m.People)
	}
}

func TestAnOperationOnAnEarlierPersonIsRefusedWhenTheUserDoesNotNameHer(t *testing.T) {
	s, o := danaInC1(t)
	o2 := earlierOpts(o)
	o2.Sources = []string{"She is fair but strict about deadlines."}
	r, _ := s.Apply(o2, []models.MemoryOp{{Op: models.OpAddTrait, Person: "p1", Trait: "strict", Evidence: "strict about deadlines"}})
	if r[0].Applied {
		t.Fatalf("an unnamed 'she' does not reach a person of another conversation: %+v", r[0])
	}
	if m, _ := s.Snapshot("u1", "c2"); len(m.People) != 0 {
		t.Fatalf("nothing was linked: %+v", m.People)
	}
}

func TestAnUnnamedPersonOfAnotherConversationCannotBeReached(t *testing.T) {
	s, o := memoryTestStore(t)
	o.Sources = []string{"my boss is unfair"}
	s.Apply(o, []models.MemoryOp{{Op: models.OpAddPerson, Label: "boss", Evidence: "my boss"}})
	o2 := earlierOpts(o)
	o2.Sources = []string{"my boss is unfair"}
	r, _ := s.Apply(o2, []models.MemoryOp{{Op: models.OpAddTrait, Person: "p1", Trait: "unfair", Evidence: "unfair"}})
	if r[0].Applied {
		t.Fatalf("an unnamed person belongs to her own conversation: %+v", r[0])
	}
}

// What Moly holds about a person from other conversations comes with her: her facts and the matters worked on with her.
func TestAnEarlierPersonComesWithHerFactsAndEarlierMatters(t *testing.T) {
	s, o := danaInC1(t)
	o.Sources = []string{"Dana is strict about deadlines"}
	s.Apply(o, []models.MemoryOp{{Op: models.OpAddFact, Person: "p1", Fact: "wants reports on Mondays", Evidence: "strict about deadlines"}})
	m, _ := s.SnapshotFor("u1", "c2", []string{"Dana"})
	p, ok := hasPerson(m, "Dana")
	if !ok || len(p.EarlierMatters) != 2 || !strings.HasSuffix(p.EarlierMatters[0], `you said "strict about deadlines"`) {
		t.Fatalf("earlier matter: %+v", p.EarlierMatters)
	}
	found := false
	for _, f := range m.Facts {
		if f.KnownFromEarlier && f.Fact == "wants reports on Mondays" && f.Person == p.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("her earlier fact is shown, marked: %+v", m.Facts)
	}
}

func TestNotesOfThisConversationAreNotEarlierNotes(t *testing.T) {
	s, o := danaInC1(t)
	o.Sources = []string{"Dana is strict"}
	s.Apply(o, []models.MemoryOp{{Op: models.OpAddFact, Person: "p1", Fact: "x", Evidence: "Dana is strict"}})
	m, _ := s.SnapshotFor("u1", "c1", []string{"Dana"})
	p, _ := hasPerson(m, "Dana")
	if len(p.EarlierMatters) != 0 {
		t.Fatalf("own goal is not an earlier matter: %+v", p.EarlierMatters)
	}
	for _, f := range m.Facts {
		if f.KnownFromEarlier {
			t.Fatalf("own fact marked earlier: %+v", f)
		}
	}
}

func TestEarlierFactsAreCappedAndPlainSnapshotHasNone(t *testing.T) {
	s, o := danaInC1(t)
	for i := 0; i < 8; i++ {
		o.Sources = []string{"Dana is strict"}
		s.Apply(o, []models.MemoryOp{{Op: models.OpAddFact, Person: "p1", Fact: "f" + string(rune('a'+i)), Evidence: "Dana is strict"}})
	}
	m, _ := s.SnapshotFor("u1", "c2", []string{"Dana"})
	n := 0
	for _, f := range m.Facts {
		if f.KnownFromEarlier {
			n++
		}
	}
	if n != maxEarlierFacts {
		t.Fatalf("%d earlier facts, want %d", n, maxEarlierFacts)
	}
	plain, _ := s.Snapshot("u1", "c2")
	if len(plain.Facts) != 0 {
		t.Fatalf("plain snapshot: %+v", plain.Facts)
	}
}
