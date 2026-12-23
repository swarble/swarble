package store

import "testing"

func TestSplitFrontMatter(t *testing.T) {
	for _, tc := range []struct {
		file, head, body string
		ok               bool
	}{
		{"---\nname: W\n---\nBody.\n", "\nname: W", "Body.", true},
		{"---\r\nname: W\r\n---\r\n\r\nBody.", "\nname: W", "Body.", true},
		{"---\n---\nBody.", "", "Body.", true},
		{"---\nname: W\n---", "\nname: W", "", true},
		{"Just text.\n", "", "Just text.", false},
		{"---\nname: W\nno end", "", "---\nname: W\nno end", false},
	} {
		head, body, ok := splitFrontMatter(tc.file)
		if head != tc.head || body != tc.body || ok != tc.ok {
			t.Errorf("splitFrontMatter(%q) = %q, %q, %v; want %q, %q, %v", tc.file, head, body, ok, tc.head, tc.body, tc.ok)
		}
	}
}
