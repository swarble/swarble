package models

import (
	"strings"
	"testing"
)

func TestTakeQuestions(t *testing.T) {
	// The mark of before forms: a question answered in words.
	for in, want := range map[string]string{
		"Which topic?\n\n<waiting-for-answer/>":  "Which topic?",
		"Which topic? `<waiting-for-answer/>`":   "Which topic?",
		"Which topic?\n< Waiting-For-Answer >\n": "Which topic?",
	} {
		text, qs := TakeQuestions(in)
		if text != want || len(qs) != 1 || qs[0].Title != "" || len(qs[0].Fields) != 0 {
			t.Errorf("TakeQuestions(%q) = %q, %+v", in, text, qs)
		}
	}
	if text, qs := TakeQuestions("Which topic?"); text != "Which topic?" || qs != nil {
		t.Errorf("a reply that asks nothing: %q, %+v", text, qs)
	}

	// A form, for a person, about an issue; and one in words, as code.
	reply := "I checked the board.\n\n" +
		`<question to="Ada" ref="PROJ-123">{"title": "Claim the free profile?", "about": "It decides the plan.", "fields": [` +
		`{"kind": "single", "options": [{"label": "Yes, claim it", "detail": "I'll move it to Todo"}, {"label": "No, skip it", "recommended": true}, {"label": ""}]},` +
		`{"kind": "bogus", "label": "When?"}]}</question>` + "\n`<question>Which board next?</question>`"
	text, qs := TakeQuestions(reply)
	if text != "I checked the board." || len(qs) != 2 {
		t.Fatalf("TakeQuestions = %q, %+v", text, qs)
	}
	q := qs[0]
	if q.ToName != "Ada" || q.Ref != "PROJ-123" || q.Title != "Claim the free profile?" || q.About != "It decides the plan." || len(q.Fields) != 2 {
		t.Fatalf("form %+v", q)
	}
	if f := q.Fields[0]; f.Kind != FieldSingle || len(f.Options) != 2 || !f.Options[1].Recommended || f.Options[0].Detail != "I'll move it to Todo" {
		t.Fatalf("first field %+v", f)
	}
	if f := q.Fields[1]; f.Kind != FieldText || f.Label != "When?" {
		t.Fatalf("a field of no kind it knows, without choices, is words: %+v", f)
	}
	if qs[1].Title != "Which board next?" || qs[1].ToName != "" || len(qs[1].Fields) != 0 {
		t.Fatalf("a question in words %+v", qs[1])
	}
	if _, qs := TakeQuestions(`<question to="everyone">{"title": "Go?"}</question>`); len(qs) != 1 || qs[0].ToName != "" {
		t.Fatalf("a question for everyone %+v", qs)
	}
	if _, qs := TakeQuestions(strings.Repeat("<question>Why?</question>", 9)); len(qs) != MaxQuestions {
		t.Fatalf("%d questions kept, want %d", len(qs), MaxQuestions)
	}
}

func TestAnswerText(t *testing.T) {
	q := Question{Title: "Which plan?", Ref: "PROJ-1", Fields: []QuestionField{
		{Kind: FieldSingle, Label: "Plan", Options: []QuestionOption{{Label: "Pro"}, {Label: "Team"}}, Other: true},
		{Kind: FieldMultiple, Label: "Extras", Options: []QuestionOption{{Label: "SSO"}, {Label: "Audit log"}}, Optional: true},
		{Kind: FieldText, Label: "Why"},
	}}
	got, err := q.AnswerText([]FieldAnswer{{Choices: []string{"Team"}}, {}, {Text: " Budget "}}, "Ask finance first.", "Ada")
	want := "Ada answered your question “Which plan?” (PROJ-1):\n\n- Plan: Team\n- Extras: (no answer)\n- Why: Budget\n\nNote: Ask finance first."
	if err != nil || got != want {
		t.Fatalf("answer %q, %v; want %q", got, err, want)
	}
	for _, bad := range [][]FieldAnswer{
		{{Choices: []string{"Gold"}}, {}, {Text: "x"}},        // not a choice
		{{Choices: []string{"Pro", "Team"}}, {}, {Text: "x"}}, // one only
		{{Choices: []string{"Pro"}}, {}, {}},                  // words missing
		{{Choices: []string{"Pro"}}, {}},                      // a field missing
	} {
		if _, err := q.AnswerText(bad, "", "Ada"); err == nil {
			t.Errorf("answers %+v taken", bad)
		}
	}
	if got, err := q.AnswerText([]FieldAnswer{{Other: "Enterprise"}, {Choices: []string{"SSO", "Audit log"}}, {Text: "Scale"}}, "", "Ada"); err != nil ||
		!strings.Contains(got, "- Plan: Enterprise\n- Extras: SSO; Audit log") {
		t.Fatalf("written in, and several: %q, %v", got, err)
	}
}

func TestMentions(t *testing.T) {
	people := []User{{ID: 1, Name: "Ada Lovelace"}, {ID: 2, Name: "Al Smith"}, {ID: 3, Name: "Bob"}}
	for text, want := range map[string][]int64{
		"@Ada can you look?":             {1},
		"thanks @ada lovelace and @BOB.": {1, 3},
		"@Alan isn't Al":                 nil,
		"mail ada@example.com":           nil,
		"@Al, @al":                       {2},
	} {
		got := Mentions(text, people)
		if len(got) != len(want) || (len(want) > 0 && !equal(got, want)) {
			t.Errorf("Mentions(%q) = %v, want %v", text, got, want)
		}
	}
}

func equal(a, b []int64) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return len(a) == len(b)
}
