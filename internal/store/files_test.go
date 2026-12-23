package store

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFiles(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	os.MkdirAll(filepath.Join(s.files, "reports"), 0o755)
	os.MkdirAll(filepath.Join(s.files, ".claude"), 0o755)
	os.WriteFile(filepath.Join(s.files, "review-409.md"), []byte("# Review"), 0o644)
	os.WriteFile(filepath.Join(s.files, "reports", "may.md"), []byte("May"), 0o644)
	os.WriteFile(filepath.Join(s.files, ".claude", "settings.json"), []byte("{}"), 0o644)
	os.WriteFile(filepath.Join(s.dir, "outside.txt"), []byte("secret"), 0o644)
	os.Symlink(filepath.Join(s.dir, "outside.txt"), filepath.Join(s.files, "link.txt"))

	files, err := s.Files(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Path)
	}
	if len(files) != 3 || !files[0].Dir || files[0].Path != "reports" || files[2].Path != "review-409.md" || files[2].Size != 8 {
		t.Fatalf("files %v: want reports/ first, then the files, and no hidden ones", names)
	}
	if files, _ := s.Files(ctx, "reports"); len(files) != 1 || files[0].Path != "reports/may.md" {
		t.Fatalf("files in reports: %+v", files)
	}

	f, info, err := s.OpenFile(ctx, "/reports/./may.md")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(f)
	f.Close()
	if string(data) != "May" || info.Name() != "may.md" {
		t.Fatalf("file %q, %s", data, info.Name())
	}
	for _, name := range []string{"", "reports", "../outside.txt", "../swarble.db", "link.txt", ".claude/settings.json", "missing.md"} {
		if f, _, err := s.OpenFile(ctx, name); err == nil {
			f.Close()
			t.Errorf("opened %q", name)
		}
	}

	recent, err := s.RecentFiles(ctx)
	if err != nil || len(recent) != 2 {
		t.Fatalf("recent files %+v, %v: want the two files, not the hidden one or the link", recent, err)
	}
	if count, bytes := s.FilesSize(ctx); count != 3 || bytes != int64(len("# Review")+len("May")+len("{}")) {
		t.Fatalf("size %d files, %d bytes: want every file, hidden ones too", count, bytes)
	}
}

func TestCleanFilePath(t *testing.T) {
	s := open(t)
	real, _ := filepath.EvalSymlinks(s.files)
	for name, want := range map[string]string{
		"reports/may.md":                              "reports/may.md",
		"reports/../may.md":                           "may.md",
		"/reports/may.md":                             "",
		filepath.Join(s.files, "reports", "may.md"):   "reports/may.md",
		filepath.Join(real, "reports", "may.md"):      "reports/may.md",
		filepath.Join(s.dir, "swarble.db"):            "",
		filepath.Join(s.files, "..", "secret.key"):    "",
		".claude/settings.json":                       "",
		"":                                            "",
		filepath.Join(s.workspaces, "writer", "x.md"): "",
	} {
		got, ok := s.CleanFilePath(name)
		if got != want || ok != (want != "") {
			t.Errorf("CleanFilePath(%q) = %q, %v; want %q", name, got, ok, want)
		}
	}
}

func TestMadeFiles(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	old := time.Now().Add(-time.Hour)
	write := func(name string, at time.Time) {
		p := filepath.Join(s.files, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
		os.Chtimes(p, at, at)
	}
	write("before.md", old)
	since := time.Now().Add(-time.Minute)
	write("joke.svg", time.Now().Add(-time.Second))
	write("reports/may.md", time.Now())
	write("uploads/brief.pdf", time.Now())   // given by someone
	write(".claude/skills/x.md", time.Now()) // hidden

	made := s.MadeFiles(ctx, since.UnixMilli())
	if strings.Join(made, " ") != "reports/may.md joke.svg" {
		t.Fatalf("made %v: want the new files, the newest first, and nothing else", made)
	}
}

func TestSaveFile(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	f, err := s.SaveFile(ctx, "uploads/may", "../report.pdf", strings.NewReader("x"))
	if err != nil || f.Path != "uploads/may/report.pdf" {
		t.Fatalf("saved %+v, %v", f, err)
	}
	// The folders it made, as the files folder: the group writes in them too.
	for _, dir := range []string{".", "uploads", "uploads/may"} {
		info, err := os.Stat(filepath.Join(s.files, dir))
		if err != nil || info.Mode().Perm() != 0o770 {
			t.Errorf("%s: %v, %v", dir, info.Mode(), err)
		}
	}
	if again, _ := s.SaveFile(ctx, "uploads/may", "report.pdf", strings.NewReader("y")); again.Name != "report (2).pdf" {
		t.Fatalf("second file named %q", again.Name)
	}
	if !s.IsFile(ctx, "uploads/may/report.pdf") || s.IsFile(ctx, "uploads") {
		t.Fatal("IsFile is wrong")
	}
	if _, err := s.SaveFile(ctx, ".claude/skills", "x.md", strings.NewReader("y")); err == nil {
		t.Fatal("saved in a hidden folder")
	}
	if err := s.DeleteFile(ctx, ""); err == nil {
		t.Fatal("deleted the folder itself")
	}
	if err := s.DeleteFile(ctx, "uploads"); err != nil {
		t.Fatal(err)
	}
	if s.IsFile(ctx, "uploads/may/report.pdf") {
		t.Fatal("the deleted folder's file is still there")
	}
}

func TestFilesFolderElsewhere(t *testing.T) {
	dir, files := t.TempDir(), filepath.Join(t.TempDir(), "Company Files")
	s, err := Open(dir, files, templates)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.FilesFolder() != files {
		t.Fatalf("files folder %s, want %s", s.FilesFolder(), files)
	}
	if _, err := s.SaveFile(context.Background(), "", "a.txt", strings.NewReader("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(files, "a.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "files")); err == nil {
		t.Fatal("a files folder was made in the data folder too")
	}
}
