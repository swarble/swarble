package companyfiles

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompanyFiles(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(outside, "secret.key"), []byte("secret"), 0o600)
	os.MkdirAll(filepath.Join(dir, "out"), 0o770)
	os.WriteFile(filepath.Join(dir, "out", "chart.png"), []byte("png"), 0o660)
	os.Symlink(filepath.Join(outside, "secret.key"), filepath.Join(dir, "key.txt"))
	os.Symlink(outside, filepath.Join(dir, "elsewhere"))

	if data, rel, err := ReadFile(dir, "out/chart.png", 10); err != nil || string(data) != "png" || rel != filepath.Join("out", "chart.png") {
		t.Errorf("read = %q %q, %v", data, rel, err)
	}
	if _, rel, err := ReadFile(dir, filepath.Join(dir, "out", "chart.png"), 10); err != nil || rel != filepath.Join("out", "chart.png") {
		t.Errorf("read by its full path = %q, %v", rel, err)
	}
	for path, want := range map[string]string{
		"../" + filepath.Base(outside) + "/secret.key": "isn't in the company's files folder",
		filepath.Join(outside, "secret.key"):           "isn't in the company's files folder",
		"key.txt":                                      "isn't a file of the company's files folder",
		"elsewhere/secret.key":                         "isn't a file of the company's files folder",
		"missing.txt":                                  "there is no file",
		"out":                                          "isn't a file",
		"":                                             "give the path",
	} {
		if _, _, err := ReadFile(dir, path, 100); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ReadFile(%q) = %v, want %q", path, err, want)
		}
	}
	if _, _, err := ReadFile(dir, "out/chart.png", 2); err == nil || !strings.Contains(err.Error(), "can't be sent") {
		t.Errorf("a file too large: %v", err)
	}

	// Saving makes the folders, and never writes out of the workspace.
	if n, err := Save(dir, "attachments/PROJ-1/a.txt", strings.NewReader("hello"), 10); err != nil || n != 5 {
		t.Fatalf("save = %d, %v", n, err)
	}
	if info, err := os.Stat(filepath.Join(dir, "attachments", "PROJ-1", "a.txt")); err != nil || info.Mode().Perm() != 0o660 {
		t.Errorf("saved %v, %v", info, err)
	}
	for _, path := range []string{"../x.txt", "elsewhere/x.txt", filepath.Join(outside, "x.txt")} {
		if _, err := Save(dir, path, strings.NewReader("x"), 10); err == nil {
			t.Errorf("saved %q", path)
		}
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 1 {
		t.Errorf("outside the workspace: %v", entries)
	}
	// A download over the limit leaves nothing behind.
	if _, err := Save(dir, "big/x.bin", strings.NewReader("12345"), 4); err == nil {
		t.Error("saved a file over the limit")
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "big")); len(entries) != 0 {
		t.Errorf("left %v", entries)
	}
}
