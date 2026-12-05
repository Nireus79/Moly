package database

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

// The people screen: what Moly remembers of each named person, to see, correct and delete. Everything is scoped by the user; a person or an
// entry of another user is "not found". The contacts rows are a projection of the memory, so every change here is written to them as well.

var ErrNotFound = errors.New("not found")
var ErrInvalid = errors.New("invalid")

const maxPeopleText = 300

type PersonRole struct {
	ID     int64  `json:"id"`
	Role   string `json:"role"`
	Of     string `json:"of"` // "you" or a name
	Former bool   `json:"former"`
}
type PersonEntry struct {
	ID       int64  `json:"id"`
	Text     string `json:"text"`
	Evidence string `json:"evidence,omitempty"`
}
type PersonMatter struct {
	ConversationID string `json:"conversationId"`
	Date           string `json:"date"`
	Said           string `json:"said"` // the user's own words, quoted from what justified a note about the person
}
type PersonView struct {
	ID      int64          `json:"id"`
	Name    string         `json:"name"`
	Roles   []PersonRole   `json:"roles"`
	Traits  []PersonEntry  `json:"traits"`
	Facts   []PersonEntry  `json:"facts"`
	Matters []PersonMatter `json:"matters"`
}

func (s *MemoryStore) ListPeople(userID string) ([]PersonView, error) {
	rows, err := s.db.Query(`SELECT id, name FROM memory_people WHERE user_id = ? AND status = 'active' AND name_status = 'named' AND name != '' ORDER BY updated_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	people := []PersonView{}
	for rows.Next() {
		p := PersonView{Roles: []PersonRole{}, Traits: []PersonEntry{}, Facts: []PersonEntry{}, Matters: []PersonMatter{}}
		if rows.Scan(&p.ID, &p.Name) == nil {
			people = append(people, p)
		}
	}
	rows.Close()
	for i := range people {
		p := &people[i]
		if r, err := s.db.Query(`SELECT r.id, r.role, r.former, COALESCE(o.name, o.label, '') FROM memory_roles r LEFT JOIN memory_people o ON o.id = r.of_person_id WHERE r.user_id = ? AND r.person_id = ? AND r.ended_op_id IS NULL ORDER BY r.id`, userID, p.ID); err == nil {
			for r.Next() {
				var pr PersonRole
				var former int
				var of string
				if r.Scan(&pr.ID, &pr.Role, &former, &of) == nil {
					pr.Former, pr.Of = former == 1, "you"
					if of != "" {
						pr.Of = of
					}
					p.Roles = append(p.Roles, pr)
				}
			}
			r.Close()
		}
		if r, err := s.db.Query(`SELECT id, trait FROM memory_traits WHERE user_id = ? AND person_id = ? ORDER BY id`, userID, p.ID); err == nil {
			for r.Next() {
				var e PersonEntry
				if r.Scan(&e.ID, &e.Text) == nil {
					p.Traits = append(p.Traits, e)
				}
			}
			r.Close()
		}
		if r, err := s.db.Query(`SELECT id, fact, evidence FROM memory_facts WHERE user_id = ? AND person_id = ? ORDER BY id`, userID, p.ID); err == nil {
			for r.Next() {
				var e PersonEntry
				if r.Scan(&e.ID, &e.Text, &e.Evidence) == nil {
					p.Facts = append(p.Facts, e)
				}
			}
			r.Close()
		}
		for _, w := range s.earlierSaid(userID, p.ID, "", 10) {
			p.Matters = append(p.Matters, PersonMatter{ConversationID: w.ConversationID, Date: w.Date, Said: w.Said})
		}
	}
	return people, nil
}

func (s *MemoryStore) ownPerson(tx *sql.Tx, userID string, id int64) (contactID sql.NullInt64, err error) {
	err = tx.QueryRow(`SELECT contact_id FROM memory_people WHERE id = ? AND user_id = ? AND status = 'active'`, id, userID).Scan(&contactID)
	if err == sql.ErrNoRows {
		err = ErrNotFound
	}
	return
}

// DeletePerson makes Moly forget a person: the memory rows (roles, traits, facts, mentions go with them) and the contact written for her.
func (s *MemoryStore) DeletePerson(userID string, id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	cid, err := s.ownPerson(tx, userID, id)
	if err != nil {
		return err
	}
	if cid.Valid {
		if _, err := tx.Exec(`DELETE FROM contacts WHERE id = ? AND user_id = ?`, cid.Int64, userID); err != nil {
			return err
		}
	}
	// roles other people have towards her cascade; questions about her are closed with her
	for _, q := range []string{`DELETE FROM memory_questions WHERE about_person_id = ? AND user_id = ?`, `DELETE FROM memory_people WHERE id = ? AND user_id = ?`} {
		if _, err := tx.Exec(q, id, userID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func cleanText(t string) (string, error) {
	t = strings.TrimSpace(t)
	if t == "" || len([]rune(t)) > maxPeopleText {
		return "", ErrInvalid
	}
	return t, nil
}

// DeleteEntry removes one trait, fact or role of a person.
func (s *MemoryStore) DeleteEntry(userID string, personID int64, kind string, id int64) error {
	table, err := entryTable(kind)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := s.ownPerson(tx, userID, personID); err != nil {
		return err
	}
	res, err := tx.Exec(`DELETE FROM `+table+` WHERE id = ? AND person_id = ? AND user_id = ?`, id, personID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if kind == "role" {
		if err := s.syncRelations(tx, userID, personID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func entryTable(kind string) (string, error) {
	switch kind {
	case "trait":
		return "memory_traits", nil
	case "fact":
		return "memory_facts", nil
	case "role":
		return "memory_roles", nil
	}
	return "", ErrNotFound
}

// EditEntry changes the text of a trait or fact, or the word of a role.
func (s *MemoryStore) EditEntry(userID string, personID int64, kind string, id int64, text string) error {
	text, err := cleanText(text)
	if err != nil {
		return err
	}
	col := map[string]string{"trait": "memory_traits SET trait", "fact": "memory_facts SET fact", "role": "memory_roles SET role"}[kind]
	if col == "" {
		return ErrNotFound
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := s.ownPerson(tx, userID, personID); err != nil {
		return err
	}
	res, err := tx.Exec(`UPDATE `+col+` = ? WHERE id = ? AND person_id = ? AND user_id = ?`, text, id, personID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if kind == "role" {
		if err := s.syncRelations(tx, userID, personID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RenamePerson changes a person's name. A name another person of the user has is refused.
func (s *MemoryStore) RenamePerson(userID string, id int64, name string) error {
	name, err := cleanText(name)
	if err != nil || len([]rune(name)) > 80 {
		return ErrInvalid
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	cid, err := s.ownPerson(tx, userID, id)
	if err != nil {
		return err
	}
	var taken int
	tx.QueryRow(`SELECT COUNT(*) FROM memory_people WHERE user_id = ? AND id != ? AND status = 'active' AND name = ? COLLATE NOCASE`, userID, id, name).Scan(&taken)
	if taken > 0 {
		return ErrInvalid
	}
	if _, err := tx.Exec(`UPDATE memory_people SET name = ?, updated_at = ? WHERE id = ? AND user_id = ?`, name, time.Now().Unix(), id, userID); err != nil {
		return err
	}
	if cid.Valid {
		if _, err := tx.Exec(`UPDATE contacts SET name = ? WHERE id = ? AND user_id = ?`, name, cid.Int64, userID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// syncRelations rewrites the relations of a person's contact from her roles in the memory.
func (s *MemoryStore) syncRelations(tx *sql.Tx, userID string, personID int64) error {
	var cid sql.NullInt64
	if err := tx.QueryRow(`SELECT contact_id FROM memory_people WHERE id = ? AND user_id = ?`, personID, userID).Scan(&cid); err != nil || !cid.Valid {
		return nil
	}
	if _, err := tx.Exec(`DELETE FROM contact_relations WHERE user_id = ? AND contact_id = ?`, userID, cid.Int64); err != nil {
		return err
	}
	rows, err := tx.Query(`SELECT r.role, r.former, (SELECT contact_id FROM memory_people WHERE id = r.of_person_id) FROM memory_roles r WHERE r.user_id = ? AND r.person_id = ? AND r.ended_op_id IS NULL`, userID, personID)
	if err != nil {
		return err
	}
	type rel struct {
		role   string
		former int
		of     sql.NullInt64
	}
	var rels []rel
	for rows.Next() {
		var r rel
		if rows.Scan(&r.role, &r.former, &r.of) == nil {
			rels = append(rels, r)
		}
	}
	rows.Close()
	for _, r := range rels {
		var of interface{}
		if r.of.Valid {
			of = r.of.Int64
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO contact_relations (user_id, contact_id, relation, of_contact_id, former, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			userID, cid.Int64, r.role, of, r.former, time.Now().Unix()); err != nil {
			return err
		}
	}
	return nil
}
