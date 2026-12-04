package database

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Finding a person's name in a text, in any language. Names change with the sentence in many languages (Greek Νίκος / Νίκο / Νίκου, Russian Иван /
// Ивана, Polish Anna / Annę, Turkish Ahmet'e), and no table of endings covers them all. So the match is only a cheap, language-neutral
// pre-selection of likely candidates: it ignores case and accents and takes a word of the text for the name when they share their beginning
// (see likelyName). The decision whether it is the same person is the model's (the update call reads the candidates and the message). A name that
// is not found at all is never offered, so the match leans to finding too many, never too few.

// foldName lowercases a text, takes the accents off its letters and writes the Greek final sigma as a sigma.
func foldName(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r):
			continue
		case r == 'ς':
			r = 'σ'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// words splits a folded text into its words (runs of letters and digits).
func words(s string) [][]rune {
	var out [][]rune
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
		out = append(out, []rune(w))
	}
	return out
}

// likelyName reports whether a word of a text may be the name: the same word, or one that begins like it and differs only in its ending (at most two
// letters of the name and three of the word beyond the shared beginning, and at least three letters shared).
func likelyName(name, word []rune) bool {
	p := 0
	for p < len(name) && p < len(word) && name[p] == word[p] {
		p++
	}
	if p == len(name) && p == len(word) {
		return true
	}
	return p >= 3 && p >= len(name)-2 && p >= len(word)-3
}

// NameInText reports whether the text may name the person: every word of the name has a likely word in the text.
func NameInText(text, name string) bool {
	nameWords := words(foldName(name))
	if len(nameWords) == 0 {
		return false
	}
	textWords := words(foldName(text))
	for _, nw := range nameWords {
		found := false
		for _, tw := range textWords {
			if likelyName(nw, tw) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// exactNameInText reports whether the name stands in the text as a word (or words) of its own, ignoring case. It is for what must not guess: the
// old contacts that no memory person stands behind.
func exactNameInText(text, name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	re, err := regexp.Compile(`(?i)(^|[^\p{L}\p{N}])` + regexp.QuoteMeta(name) + `([^\p{L}\p{N}]|$)`)
	return err == nil && re.MatchString(text)
}
