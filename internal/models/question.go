package models

import (
	"encoding/json"
	"html"
	"regexp"
	"slices"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
)

// The statuses of a question: it waits for its answer as QuestionOpen, and
// ends as QuestionAnswered, or QuestionCancelled when someone cancels it
// instead, which stops the work it is about.
const (
	QuestionOpen      = "open"
	QuestionAnswered  = "answered"
	QuestionCancelled = "cancelled"
)

// Question is something an agent asks the people in its reply, and waits for
// the answer to: a form, with the choices it foresees, for everyone or for
// one person. Each is about one issue at most: an agent that needs answers
// about several asks each apart, a question each, each answered on its own.
//
// An agent asks one with a tag at the end of its reply (see TakeQuestions):
//
//	<question to="Ada" ref="PROJ-123">{"title": "Claim a free profile?",
//	"about": "…", "fields": [{"kind": "single", "options": [
//	{"label": "Yes, claim it", "detail": "I'll move PROJ-123 to Todo"},
//	{"label": "No, skip it", "recommended": true}]}]}</question>
//
// A question with no fields is answered in words, as is a reply that ends
// with AskMark, the way agents asked before forms.
type Question struct {
	ID         int64           `json:"id"`
	RunID      int64           `json:"run_id"`      // the run whose reply asks it
	RootID     int64           `json:"root_id"`     // its post: the first run of the conversation
	AgentID    string          `json:"agent_id"`    // the agent that asks
	To         int64           `json:"to"`          // the person it asks; 0 for everyone
	ToName     string          `json:"to_name"`     // their name; "" for everyone
	Ref        string          `json:"ref"`         // the issue it is about: a key (PROJ-123, acme/web#12) or a link; "" for none
	Title      string          `json:"title"`       // the question in a few words; "" when the reply is the question
	About      string          `json:"about"`       // what it is about and what the answer decides, in plain words
	Fields     []QuestionField `json:"fields"`      // what to fill in; none when it is answered in words
	Status     string          `json:"status"`      // one of the Question statuses
	Answer     string          `json:"answer"`      // the answer, as the agent was told it; "" while open or cancelled
	AnsweredBy int64           `json:"answered_by"` // who answered or cancelled it
	ByName     string          `json:"by_name"`     // their name
	AnsweredAt int64           `json:"answered_at"` // when; 0 while open
	CreatedAt  int64           `json:"created_at"`  // Unix milliseconds
}

// The kinds of a question's field: one choice, several, or words.
const (
	FieldSingle   = "single"
	FieldMultiple = "multiple"
	FieldText     = "text"
)

// QuestionField is one thing a question asks: a choice among its options,
// or words.
type QuestionField struct {
	Kind     string           `json:"kind"`               // FieldSingle, FieldMultiple or FieldText
	Label    string           `json:"label,omitempty"`    // what it asks, when the question has more than one field
	Options  []QuestionOption `json:"options,omitempty"`  // the choices, for FieldSingle and FieldMultiple
	Other    bool             `json:"other,omitempty"`    // another choice may be written in
	Optional bool             `json:"optional,omitempty"` // it may be left out
}

// QuestionOption is a choice of a field: the answer in people's words, what
// it leads to, and whether it is the one the agent would pick.
type QuestionOption struct {
	Label       string `json:"label"`
	Detail      string `json:"detail,omitempty"`
	Recommended bool   `json:"recommended,omitempty"`
}

// The most of a reply's questions, a question's fields and a field's
// options Swarble keeps; the rest are left out. The longest title, about,
// label and detail it keeps, in characters.
const (
	MaxQuestions    = 5
	MaxFields       = 5
	MaxOptions      = 8
	maxTitle        = 200
	maxAbout        = 2000
	maxLabel        = 120
	maxDetail       = 300
	MaxAnswerText   = 4000
	MaxQuestionNote = 2000
)

// questionTag finds a question in a reply: <question to="…" ref="…">…</question>,
// also as code.
var questionTag = regexp.MustCompile("(?is)`*<question\\b([^>]*)>(.*?)</question\\s*>`*")

// tagAttr finds an attribute of a tag: name="value" or name='value'.
var tagAttr = regexp.MustCompile(`(?i)\b(to|ref)\s*=\s*("([^"]*)"|'([^']*)')`)

// askMark finds AskMark in a reply, as an agent may write it: also with
// spaces in it, without its slash, or as code.
var askMark = regexp.MustCompile("(?i)`?<\\s*waiting-for-answer\\s*/?\\s*>`?")

// TakeQuestions returns what an agent said without its questions, and the
// questions, each with To left for its caller: ToName is the to attribute,
// "" for everyone. A reply that ends with AskMark asks one question, which
// is answered in words. A question whose tag holds no form is that question,
// in words.
func TakeQuestions(text string) (string, []Question) {
	var qs []Question
	text = questionTag.ReplaceAllStringFunc(text, func(tag string) string {
		m := questionTag.FindStringSubmatch(tag)
		q := Question{}
		for _, a := range tagAttr.FindAllStringSubmatch(m[1], -1) {
			value := strings.TrimSpace(html.UnescapeString(a[3] + a[4]))
			switch strings.ToLower(a[1]) {
			case "to":
				if !strings.EqualFold(value, "everyone") {
					q.ToName = clipText(value, MaxUserName)
				}
			case "ref":
				q.Ref = clipText(value, 300)
			}
		}
		if body := strings.TrimSpace(m[2]); !readForm(body, &q) {
			q.Title = clipText(body, maxTitle)
		}
		if len(qs) < MaxQuestions {
			qs = append(qs, q)
		}
		return ""
	})
	if askMark.MatchString(text) {
		text = askMark.ReplaceAllString(text, "")
		if len(qs) == 0 {
			qs = append(qs, Question{})
		}
	}
	return strings.TrimSpace(text), qs
}

// readForm reads the form of a question, as JSON, into q. It reports false
// if body isn't one.
func readForm(body string, q *Question) bool {
	body = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(body, "```json"), "```"), "```"))
	var form struct {
		Title  string          `json:"title"`
		About  string          `json:"about"`
		Fields []QuestionField `json:"fields"`
	}
	if !strings.HasPrefix(body, "{") || json.Unmarshal([]byte(body), &form) != nil {
		return false
	}
	q.Title, q.About = clipText(form.Title, maxTitle), clipText(form.About, maxAbout)
	for _, f := range form.Fields {
		if len(q.Fields) == MaxFields {
			break
		}
		f.Kind = strings.ToLower(strings.TrimSpace(f.Kind))
		f.Label = clipText(f.Label, maxLabel)
		var options []QuestionOption
		for _, o := range f.Options {
			o.Label, o.Detail = clipText(o.Label, maxLabel), clipText(o.Detail, maxDetail)
			if o.Label != "" && len(options) < MaxOptions && !slices.ContainsFunc(options, func(x QuestionOption) bool { return x.Label == o.Label }) {
				options = append(options, o)
			}
		}
		f.Options = options
		switch {
		case f.Kind != FieldSingle && f.Kind != FieldMultiple && f.Kind != FieldText:
			if len(options) > 0 {
				f.Kind = FieldSingle
			} else {
				f.Kind = FieldText
			}
		case f.Kind != FieldText && len(options) == 0:
			f.Kind = FieldText
		}
		if f.Kind == FieldText {
			f.Options, f.Other = nil, false
		}
		q.Fields = append(q.Fields, f)
	}
	return q.Title != "" || len(q.Fields) > 0
}

// clipText trims s, and cuts it to at most n characters.
func clipText(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n-1])) + "…"
	}
	return s
}

// FieldAnswer is the answer to one field of a question: the choices picked,
// one written in, or words.
type FieldAnswer struct {
	Choices []string `json:"choices"`
	Other   string   `json:"other"`
	Text    string   `json:"text"`
}

// AnswerText checks the answers to q's fields, with a note, and returns the
// answer as the agent is told it, by the person who gives it (by). Its error
// is written for that person.
func (q Question) AnswerText(answers []FieldAnswer, note, by string) (string, error) {
	note = strings.TrimSpace(note)
	if len(q.Fields) == 0 {
		return "", i18n.Errorf("This question is answered in words: write the answer as a reply.")
	}
	if len(answers) != len(q.Fields) {
		return "", i18n.Errorf("Answer each part of the question.")
	}
	if len(note) > MaxQuestionNote {
		return "", i18n.Errorf("The note is too long.")
	}
	var lines []string
	for i, f := range q.Fields {
		a := answers[i]
		var got []string
		for _, c := range a.Choices {
			if !slices.ContainsFunc(f.Options, func(o QuestionOption) bool { return o.Label == c }) {
				return "", i18n.Errorf("“%s” isn't one of the choices.", c)
			}
			if !slices.Contains(got, c) {
				got = append(got, c)
			}
		}
		if other := strings.TrimSpace(a.Other); other != "" && f.Other {
			got = append(got, other)
		}
		if text := strings.TrimSpace(a.Text); f.Kind == FieldText && text != "" {
			got = append(got, text)
		}
		switch {
		case len(got) == 0 && !f.Optional:
			return "", i18n.Errorf("Answer “%s” first.", fieldName(q, i))
		case f.Kind == FieldSingle && len(got) > 1:
			return "", i18n.Errorf("Pick one answer to “%s”.", fieldName(q, i))
		case len(strings.Join(got, "")) > MaxAnswerText:
			return "", i18n.Errorf("The answer is too long.")
		}
		answer := strings.Join(got, "; ")
		if answer == "" {
			answer = "(no answer)"
		}
		if len(q.Fields) == 1 {
			lines = append(lines, answer)
		} else {
			lines = append(lines, "- "+fieldName(q, i)+": "+answer)
		}
	}
	head := by + " answered your question"
	if q.Title != "" {
		head += " “" + q.Title + "”"
	}
	if q.Ref != "" {
		head += " (" + q.Ref + ")"
	}
	text := head + ":\n\n" + strings.Join(lines, "\n")
	if note != "" {
		text += "\n\nNote: " + note
	}
	return text, nil
}

// fieldName is what field i of q asks, as an answer names it.
func fieldName(q Question, i int) string {
	if l := q.Fields[i].Label; l != "" {
		return l
	}
	if q.Title != "" {
		return q.Title
	}
	return "the question"
}
