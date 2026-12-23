package models

import (
	"strings"
	"testing"
)

func TestFileNames(t *testing.T) {
	for name, want := range map[string]string{
		"Price list.csv":                  "Price list.csv",
		`C:\Users\ada\plan.pdf`:           "plan.pdf",
		"../../secret.key":                "secret.key",
		"..":                              "file",
		".env":                            "env",
		" notes\x00.md ":                  "notes.md",
		"":                                "file",
		strings.Repeat("ş", 100) + ".pdf": strings.Repeat("ş", 58) + ".pdf",
	} {
		got := CleanFileName(name)
		if got != want || !ValidFileName(got) {
			t.Errorf("CleanFileName(%q) = %q, want %q", name, got, want)
		}
	}
	for _, name := range []string{"", ".hidden", "a/b", `a\b`, " padded", "tab\there"} {
		if ValidFileName(name) {
			t.Errorf("ValidFileName(%q) = true", name)
		}
	}
}
