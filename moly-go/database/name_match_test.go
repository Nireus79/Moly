package database

import (
	"testing"

	"moly/models"
)

// The match is a pre-selection for the model, in any language: it finds the name's other forms and names that begin alike (the model decides
// whether it is the same person), and not names that have nothing in common.
func TestANameIsFoundInItsOtherFormsInAnyLanguage(t *testing.T) {
	cases := []struct {
		text, name string
		want       bool
	}{
		{"talk to Dana today", "Dana", true},
		{"talk to dana, please", "Dana", true},
		{"my friend Anna Maria", "Anna Maria", true},
		{"my friend Anna", "Anna Maria", false}, // every word of the name
		// Greek
		{"Ο Νίκος αργεί πάντα", "Νίκος", true},
		{"Πρέπει να τηλεφωνήσω στον Νίκο για την Παρασκευή", "Νίκος", true},
		{"το τηλέφωνο του Νίκου", "Νίκος", true},
		{"Νίκε, έλα εδώ", "Νίκος", true},
		{"ΝΊΚΟΣ", "Νίκος", true},
		{"η αναφορά της Δανάης", "Δανάη", true},
		{"είδα τον Άρη", "Άρης", true},
		// Russian, Polish, Turkish, Czech
		{"Я позвонил Ивану вчера", "Иван", true},
		{"Мне нужно написать Анне", "Анна", true},
		{"Zadzwoniłem do Anny", "Anna", true},
		{"Zapytam Annę o termin", "Anna", true},
		{"Ahmet'e yazmam gerek", "Ahmet", true},
		{"Musím zavolat Petrovi", "Petr", true},
		// not near
		{"talk to Bob today", "Dana", false},
		{"ο συνάδελφός μου", "Νίκος", false},
		{"Мне нужно написать Анне", "Иван", false},
		{"", "Νίκος", false},
		{"Νίκος", "", false},
		{"Bo called", "Boris", false}, // too little in common to be a guess
	}
	for _, c := range cases {
		if got := NameInText(c.text, c.name); got != c.want {
			t.Errorf("NameInText(%q, %q) = %v, want %v", c.text, c.name, got, c.want)
		}
	}
}

// What must not guess: the old contacts with no memory person behind them are found by the exact name.
func TestAnOldContactIsFoundByTheExactNameOnly(t *testing.T) {
	for _, c := range []struct {
		text, name string
		want       bool
	}{{"talk to Dana today", "Dana", true}, {"Danae is coming", "Dana", false}, {"Dana called", "Dan", false}, {"η Δανάη ήρθε", "Δανάη", true}} {
		if got := exactNameInText(c.text, c.name); got != c.want {
			t.Errorf("exactNameInText(%q, %q) = %v, want %v", c.text, c.name, got, c.want)
		}
	}
}

// Found live: a person saved as Νίκος was not offered to the update when the next message said "τον Νίκο".
func TestAGreekPersonOfAnEarlierConversationIsOfferedWhenTheNameIsInAnotherCase(t *testing.T) {
	s, o := memoryTestStore(t)
	o.Sources = []string{"Ο συνάδελφός μου ο Νίκος αργεί με τα τιμολόγια"}
	r, _ := s.Apply(o, []models.MemoryOp{
		{Op: models.OpAddPerson, Name: "Νίκος", Evidence: "ο Νίκος"},
		{Op: models.OpAddTrait, Person: "new1", Trait: "αργεί με τα τιμολόγια", Evidence: "αργεί με τα τιμολόγια"},
	})
	if !r[0].Applied || !r[1].Applied {
		t.Fatalf("%+v", r)
	}
	m, _ := s.SnapshotFor("u1", "c2", []string{"Πρέπει να τηλεφωνήσω στον Νίκο για την Παρασκευή."})
	if len(m.People) != 1 || m.People[0].Name != "Νίκος" || !m.People[0].KnownFromEarlier {
		t.Fatalf("Νίκος is offered: %+v", m.People)
	}
	o2 := earlierOpts(o)
	o2.Sources = []string{"Πρέπει να τηλεφωνήσω στον Νίκο για την Παρασκευή."}
	if r, _ := s.Apply(o2, []models.MemoryOp{{Op: models.OpLinkPerson, Person: "p1", Evidence: "στον Νίκο"}}); !r[0].Applied {
		t.Fatalf("linked: %+v", r[0])
	}
	if m, _ := s.Snapshot("u1", "c2"); len(m.People) != 1 {
		t.Fatalf("c2 mentions him: %+v", m.People)
	}
}

// Found live 2026-12-05: a new person could not be saved when the user's words carried the name in another form ("στον Νίκο" for Νίκος): the name
// had to appear letter for letter, so no inflected name could ever be saved.
func TestAPersonIsSavedWhenTheUsersWordsCarryTheNameInAnotherForm(t *testing.T) {
	s, o := memoryTestStore(t)
	o.Sources = []string{"Πρέπει να τηλεφωνήσω στον Νίκο", "Είναι φίλος και με χρειάζεται. Τον απέλυσαν από τη δουλειά του."}
	r, err := s.Apply(o, []models.MemoryOp{
		{Op: models.OpAddPerson, Name: "Νίκος", Label: "Νίκος", Evidence: "στον Νίκο"},
		{Op: models.OpSetRole, Person: "new1", Role: "φίλος", Of: models.MemoryUser, Evidence: "Είναι φίλος και με χρειάζεται."},
		{Op: models.OpAddFact, Person: "new1", Fact: "Τον απέλυσαν από τη δουλειά του", Evidence: "Τον απέλυσαν από τη δουλειά του."},
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, x := range r {
		if !x.Applied {
			t.Fatalf("op %d: %+v", i, x)
		}
	}
	m, _ := s.Snapshot("u1", "c1")
	if p, ok := hasPerson(m, "Νίκος"); !ok || len(p.Roles) != 1 {
		t.Fatalf("saved with his role: %+v", m.People)
	}
}

func TestAPersonIsNotSavedWhenTheUsersWordsHoldAnotherName(t *testing.T) {
	s, o := memoryTestStore(t)
	for _, c := range []struct{ said, name string }{
		{"τηλεφώνησα στον Αλέξανδρο", "Νίκος"},
		{"Я позвонил Ивану", "Борис"},
		{"I called Bob", "Boris"},
	} {
		o.Sources = []string{c.said}
		r, _ := s.Apply(o, []models.MemoryOp{{Op: models.OpAddPerson, Name: c.name, Evidence: c.said}})
		if r[0].Applied {
			t.Fatalf("%q does not hold %q: %+v", c.said, c.name, r[0])
		}
	}
}
