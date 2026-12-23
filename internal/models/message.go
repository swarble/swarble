package models

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Message is what a person says to the other people of the office, on Home:
// no agent answers it. It may name some of them with @, as @Ada or @Ada
// Lovelace, and come with files.
type Message struct {
	ID        int64    `json:"id"`
	UserID    int64    `json:"user_id"`   // who said it
	UserName  string   `json:"user_name"` // their name; "" if they are gone
	Text      string   `json:"text"`      // Markdown
	Files     []string `json:"files"`     // its files: paths in the company's files folder
	Mentions  []int64  `json:"mentions"`  // the people it names, by ID
	CreatedAt int64    `json:"created_at"`
}

// MaxMessage is the longest message Swarble takes, in bytes, and
// MaxMessageFiles the most files it comes with.
const (
	MaxMessage      = 20 << 10
	MaxMessageFiles = 20
)

// Mentions returns the people of people that text names with @: by their
// name, or their first name, in any case, once each, in the order of
// people.
func Mentions(text string, people []User) []int64 {
	lower := strings.ToLower(text)
	var ids []int64
	for _, p := range people {
		first, _, _ := strings.Cut(p.Name, " ")
		for _, name := range []string{p.Name, first} {
			if name != "" && mentioned(lower, "@"+strings.ToLower(name)) && !slices.Contains(ids, p.ID) {
				ids = append(ids, p.ID)
			}
		}
	}
	return ids
}

// mentioned reports whether text has mention, followed by something that
// isn't a letter or a digit, or by nothing.
func mentioned(text, mention string) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], mention)
		if j < 0 {
			return false
		}
		end := i + j + len(mention)
		if r, _ := utf8.DecodeRuneInString(text[end:]); end == len(text) || !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return true
		}
		i = end
	}
}
