// Package i18n has the words Swarble's server writes for people in the
// company's language (see models.Language): the messages of its API, which
// the web UI shows as they come.
//
// A message is written in the code in English, as a format of fmt's, and
// that English is its key in the catalogs of the other languages:
// locales/<code>.json, such as locales/tr.json, maps each message to the
// same message in that language, with the same verbs (%s, %d), which may
// change places with explicit indexes (%[2]s). English needs no catalog. A
// message the catalog lacks is said in English.
//
// The test lists every message the code writes, from the calls of Sprintf,
// Errorf and the functions that pass a message on (writeError, say), and
// fails if a catalog lacks one, or keeps one the code no longer writes. It
// also starts or updates a catalog: see locales/README.md.
package i18n

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
)

//go:embed locales
var files embed.FS

// catalogs are the messages of each language but English, by language code:
// the English message, then the same in that language.
var catalogs = load()

// load reads the catalogs, locales/<code>.json.
func load() map[string]map[string]string {
	all := map[string]map[string]string{}
	entries, _ := files.ReadDir("locales")
	for _, e := range entries {
		code, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok {
			continue
		}
		data, err := files.ReadFile(path.Join("locales", e.Name()))
		if err != nil {
			panic(err)
		}
		messages := map[string]string{}
		if err := json.Unmarshal(data, &messages); err != nil {
			panic("i18n: locales/" + e.Name() + ": " + err.Error())
		}
		all[code] = messages
	}
	return all
}

// Sprintf writes message format in language lang (a code of
// models.Languages), with args as fmt.Sprintf does; %w says an error, as %v
// does. A Phrase or a Message among args is said in lang too. Without args,
// it is the message as it is: a % in it is a %.
func Sprintf(lang, format string, args ...any) string {
	if s := catalogs[lang][format]; s != "" {
		format = s
	}
	if len(args) == 0 {
		return format
	}
	said := make([]any, len(args))
	for i, a := range args {
		switch a := a.(type) {
		case Phrase:
			said[i] = Say(lang, string(a))
		case *Message:
			said[i] = a.In(lang)
		default:
			said[i] = a
		}
	}
	return fmt.Sprintf(strings.ReplaceAll(format, "%w", "%v"), said...)
}

// Phrase is a word or a few of Swarble's, written out as i18n.Phrase("…")
// for the catalogs, that a message takes as an argument: the message says
// it in its own language. A month's name, say.
type Phrase string

// Mark marks text, a message written out in the code, as one the catalogs
// have, where the code keeps it as data and says it later with Say, in the
// language of whoever reads it: the label of an integration's setting, say.
// It returns text as it is.
func Mark(text string) string { return text }

// Say returns text in language lang: in the catalog's words if Mark marked
// it, and as it is if it is anything else, such as a name.
func Say(lang, text string) string {
	if s := catalogs[lang][text]; s != "" {
		return s
	}
	return text
}

// Message is an error whose text people read: Error says it in English, and
// In in another language.
type Message struct {
	format string
	args   []any
}

// Errorf returns the message format, with args as fmt.Errorf does, as an
// error: its text is said in the language of whoever reads it with Text. As
// with fmt.Errorf, the errors of its %w verbs are what it wraps (see
// errors.Is); a Phrase or a Message among its args is said in the same
// language.
func Errorf(format string, args ...any) error {
	return &Message{format: format, args: args}
}

// Error is the message in English.
func (m *Message) Error() string { return m.In("en") }

// In is the message in language lang.
func (m *Message) In(lang string) string { return Sprintf(lang, m.format, m.args...) }

// Unwrap returns the errors the message wraps: those of its %w verbs.
func (m *Message) Unwrap() []error {
	var wrapped []error
	n := 0
	for _, v := range verb.FindAllString(m.format, -1) {
		if v == "%%" {
			continue
		}
		if strings.HasSuffix(v, "w") && n < len(m.args) {
			if err, ok := m.args[n].(error); ok {
				wrapped = append(wrapped, err)
			}
		}
		n++
	}
	return wrapped
}

// verb is a verb of fmt's, in a format.
var verb = regexp.MustCompile(`%(\[\d+\])?[-+# 0]*(\d+|\*)?(\.(\d+|\*))?[a-zA-Z%]`)

// Text is the text of err in language lang: that of a Message in lang,
// and that of another error as it is.
func Text(lang string, err error) string {
	var m *Message
	if errors.As(err, &m) && error(m) == err {
		return m.In(lang)
	}
	return err.Error()
}

// languageKey is the key of a request's context under which it keeps how
// to know its language.
type languageKey struct{}

// WithLanguage returns ctx, for a request whose language lang says: a
// function, which looks it up only when a message is written.
func WithLanguage(ctx context.Context, lang func() string) context.Context {
	return context.WithValue(ctx, languageKey{}, lang)
}

// Language returns the language of the request of ctx (see WithLanguage):
// English if it has none.
func Language(ctx context.Context) string {
	if lang, ok := ctx.Value(languageKey{}).(func() string); ok {
		if code := lang(); code != "" {
			return code
		}
	}
	return "en"
}
