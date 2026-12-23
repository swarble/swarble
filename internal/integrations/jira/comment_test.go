package jira

import (
	"encoding/json"
	"testing"
)

func TestMarkdownADF(t *testing.T) {
	doc := MarkdownADF("## Done\nFixed the **login** in `auth.go`, see [the PR](https://github.com/acme/web/pull/1)\nand [here](/relative).\n\n" +
		"- one\n- two\n\n```go\nx := 1\n```\n---\n1. first")
	got, _ := json.Marshal(doc)
	want := `{"content":[` +
		`{"attrs":{"level":2},"content":[{"text":"Done","type":"text"}],"type":"heading"},` +
		`{"content":[{"text":"Fixed the ","type":"text"},{"marks":[{"type":"strong"}],"text":"login","type":"text"},{"text":" in ","type":"text"},` +
		`{"marks":[{"type":"code"}],"text":"auth.go","type":"text"},{"text":", see ","type":"text"},` +
		`{"marks":[{"attrs":{"href":"https://github.com/acme/web/pull/1"},"type":"link"}],"text":"the PR","type":"text"},` +
		`{"type":"hardBreak"},{"text":"and ","type":"text"},{"text":"here","type":"text"},{"text":".","type":"text"}],"type":"paragraph"},` +
		`{"content":[{"content":[{"content":[{"text":"one","type":"text"}],"type":"paragraph"}],"type":"listItem"},` +
		`{"content":[{"content":[{"text":"two","type":"text"}],"type":"paragraph"}],"type":"listItem"}],"type":"bulletList"},` +
		`{"attrs":{"language":"go"},"content":[{"text":"x := 1","type":"text"}],"type":"codeBlock"},` +
		`{"type":"rule"},` +
		`{"content":[{"content":[{"content":[{"text":"first","type":"text"}],"type":"paragraph"}],"type":"listItem"}],"type":"orderedList"}` +
		`],"type":"doc","version":1}`
	if string(got) != want {
		t.Errorf("MarkdownADF =\n%s\nwant\n%s", got, want)
	}
	if empty, _ := json.Marshal(MarkdownADF("")); string(empty) != `{"content":[{"content":[],"type":"paragraph"}],"type":"doc","version":1}` {
		t.Errorf("empty = %s", empty)
	}
}

func TestFindKey(t *testing.T) {
	for in, want := range map[string]string{"/browse/OPS-12": "OPS-12", "/jira/software/projects/OPS/boards/1?selectedIssue=OPS-3": "OPS-3",
		"/issue/ENG-7/fix-it": "ENG-7", "/acme/web/issues/12": ""} {
		if got := FindKey(in); got != want {
			t.Errorf("FindKey(%q) = %q, want %q", in, got, want)
		}
	}
}
