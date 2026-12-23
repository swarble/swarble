package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestFiles(t *testing.T) {
	o := newOffice(t, testUI)
	dir := o.st.FilesFolder()
	os.WriteFile(filepath.Join(dir, "post.md"), []byte("# Launch\n\nIt’s here."), 0o644)
	os.WriteFile(filepath.Join(dir, "page.html"), []byte("<script>fetch('/api/users')</script>"), 0o644)
	os.WriteFile(filepath.Join(dir, "chart.png"), []byte("\x89PNG\r\n\x1a\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "data.bin"), []byte{0, 1, 2, 3}, 0o644)
	os.WriteFile(filepath.Join(dir, "joke.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), 0o644)
	os.MkdirAll(filepath.Join(dir, "reports"), 0o755)
	os.WriteFile(filepath.Join(dir, "reports", "may.md"), []byte("May"), 0o644)

	var files []models.File
	if w := o.do(o.member, "GET", "/api/files", "", &files); w.Code != http.StatusOK || len(files) != 6 || files[0].Path != "reports" {
		t.Fatalf("files: status %d: %s", w.Code, w.Body)
	}
	if w := o.do(o.member, "GET", "/api/files?path=reports", "", &files); w.Code != http.StatusOK || len(files) != 1 || files[0].Path != "reports/may.md" {
		t.Fatalf("files in reports: status %d: %s", w.Code, w.Body)
	}
	if w := o.do(o.member, "GET", "/api/files/recent", "", &files); w.Code != http.StatusOK || len(files) != 6 {
		t.Fatalf("recent files: status %d: %s", w.Code, w.Body)
	}

	for _, tc := range []struct{ path, ctype, disposition string }{
		{"post.md", "text/plain; charset=utf-8", ""},
		// A web page an agent made never runs as one of Swarble's.
		{"page.html", "text/plain; charset=utf-8", ""},
		{"chart.png", "image/png", ""},
		// An SVG shows as a picture; the sandbox keeps its scripts from running.
		{"joke.svg", "image/svg+xml", ""},
		{"data.bin", "application/octet-stream", "attachment"},
		{"post.md&download=1", "text/plain; charset=utf-8", "attachment"},
		{"reports/may.md", "text/plain; charset=utf-8", ""},
	} {
		w := o.do(o.member, "GET", "/api/files/raw?path="+tc.path, "", nil)
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != tc.ctype ||
			!strings.HasPrefix(w.Header().Get("Content-Disposition"), tc.disposition) ||
			!strings.HasPrefix(w.Header().Get("Content-Security-Policy"), "sandbox") {
			t.Errorf("%s: status %d, headers %v", tc.path, w.Code, w.Header())
		}
	}
	for _, path := range []string{"../swarble.db", "../secret.key", "missing.md", ""} {
		if w := o.do(o.member, "GET", "/api/files/raw?path="+path, "", nil); w.Code != http.StatusNotFound {
			t.Errorf("raw %q: status %d, want 404", path, w.Code)
		}
	}
	if w := o.do("", "GET", "/api/files/raw?path=post.md", "", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("file for someone signed out: status %d", w.Code)
	}
}

func TestUploadsAndTasksWithFiles(t *testing.T) {
	o := newOffice(t, testUI)
	dir := o.st.FilesFolder()
	o.do(o.member, "POST", "/api/agents", `{"name":"Writer"}`, nil)

	w := o.upload(o.member, "/api/files?path=uploads", map[string]string{"may.csv": "a,b"})
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"path":"uploads/may.csv"`) {
		t.Fatalf("upload: status %d: %s", w.Code, w.Body)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "uploads", "may.csv")); string(data) != "a,b" {
		t.Fatalf("uploaded file holds %q", data)
	}
	// A path can't leave the folder: "../memory" is its memory folder.
	o.upload(o.member, "/api/files?path=../memory", map[string]string{"x.md": "x"})
	if _, err := os.Stat(filepath.Join(dir, "memory", "x.md")); err != nil {
		t.Fatalf("upload to ../memory: %v", err)
	}
	if w := o.upload(o.member, "/api/files?path=.claude", map[string]string{"x.md": "x"}); w.Code != http.StatusNotFound {
		t.Fatalf("upload to a hidden folder: status %d", w.Code)
	}

	// A task takes the company's files, and only those: by their path in the
	// folder, or their full path.
	var run models.Run
	if w := o.do(o.member, "POST", "/api/agents/writer/runs", `{"prompt":"sum it up","files":["/uploads/may.csv"]}`, &run); w.Code != http.StatusBadRequest {
		t.Fatalf("task with a full path outside the folder: status %d", w.Code)
	}
	full := strconv.Quote(filepath.Join(dir, "uploads", "may.csv"))
	if w := o.do(o.member, "POST", "/api/agents/writer/runs", `{"prompt":"sum it up","files":["uploads/may.csv",`+full+`]}`, &run); w.Code != http.StatusCreated ||
		len(run.Files) != 1 || run.Files[0] != "uploads/may.csv" {
		t.Fatalf("task with a file: status %d: %s", w.Code, w.Body)
	}
	if w := o.do(o.member, "POST", "/api/agents/writer/runs", `{"prompt":"sum it up","files":["../secret.key"]}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("task with a file outside the folder: status %d", w.Code)
	}
	if w := o.do(o.member, "POST", "/api/runs/"+strconv.FormatInt(run.ID, 10)+"/replies", `{"prompt":"and June?","files":["uploads/june.csv"]}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("reply with a file that isn't there: status %d", w.Code)
	}

	if w := o.do(o.member, "DELETE", "/api/files?path=uploads", "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("delete a folder: status %d", w.Code)
	}
	if _, err := os.Stat(filepath.Join(dir, "uploads")); !os.IsNotExist(err) {
		t.Fatalf("the folder is still there: %v", err)
	}
	if w := o.do(o.member, "DELETE", "/api/files?path=", "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("delete the folder itself: status %d", w.Code)
	}
}
