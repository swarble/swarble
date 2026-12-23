package jira

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/integrations/companyfiles"
)

// attachmentJira answers the endpoints of attachments, checking basic auth.
func attachmentJira(t *testing.T, uploaded func(r *http.Request)) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != "me@acme.com" || p != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /rest/api/3/issue/PROJ-1":
			io.WriteString(w, `{"key":"PROJ-1","fields":{"attachment":[
				{"id":"10001","filename":"screenshot.png","mimeType":"image/png","size":4,"created":"2026-10-01T10:00:00.000+0000"},
				{"id":10002,"filename":"notes.md","mimeType":"application/octet-stream","size":13},
				{"id":"10003","filename":"image.png","mimeType":"image/png","size":3,"created":"2026-10-01T10:00:00.000+0000"},
				{"id":"10004","filename":"image.png","mimeType":"image/png","size":3,"created":"2026-10-02T10:00:00.000+0000"},
				{"id":"10005","filename":"../../etc/passwd","mimeType":"text/plain","size":5},
				{"id":"10006","filename":"huge.mov","mimeType":"video/quicktime","size":62914560}]}}`)
		case "GET /rest/api/3/attachment/content/10001":
			// Jira can still send it elsewhere on the site.
			http.Redirect(w, r, "/files/10001", http.StatusSeeOther)
		case "GET /files/10001":
			io.WriteString(w, "\x89PNG")
		case "GET /rest/api/3/attachment/content/10002", "GET /rest/api/3/attachment/content/10004", "GET /rest/api/3/attachment/content/10005":
			if r.URL.Query().Get("redirect") != "false" {
				w.WriteHeader(http.StatusSeeOther)
				return
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			io.WriteString(w, map[string]string{"10002": "# Spec\nSave.\n", "10004": "new", "10005": "root!"}[strings.TrimPrefix(r.URL.Path, "/rest/api/3/attachment/content/")])
		case "POST /rest/api/3/issue/PROJ-1/attachments":
			if r.Header.Get("X-Atlassian-Token") != "no-check" {
				w.WriteHeader(http.StatusForbidden)
				io.WriteString(w, `{"errorMessages":["XSRF check failed"]}`)
				return
			}
			uploaded(r)
			f, h, err := r.FormFile("file")
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			b, _ := io.ReadAll(f)
			typ := h.Header.Get("Content-Type")
			out, _ := json.Marshal([]map[string]any{{"id": "10010", "filename": h.Filename, "mimeType": typ, "size": len(b)}})
			w.Write(out)
		default:
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"errorMessages":["Issue does not exist or you do not have permission to see it."]}`)
		}
	}))
	t.Cleanup(srv.Close)
	c := NewClient("acme.atlassian.net", "me@acme.com", "tok")
	c.BaseURL = srv.URL
	return c
}

func TestDownloadAttachment(t *testing.T) {
	ctx := context.Background()
	c := attachmentJira(t, nil)
	dir := t.TempDir()
	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			t.Error(err)
		}
		return string(b)
	}

	d, err := c.DownloadAttachment(ctx, "proj-1", "10001", dir)
	if err != nil || d != (Downloaded{Issue: "PROJ-1", ID: "10001", Filename: "screenshot.png", Path: "attachments/PROJ-1/screenshot.png", Size: 4, MimeType: "image/png"}) {
		t.Errorf("by id = %+v, %v", d, err)
	}
	if got := read(d.Path); got != "\x89PNG" {
		t.Errorf("saved %q", got)
	}
	// By filename, in any case; a small text file comes back as well.
	d, err = c.DownloadAttachment(ctx, "PROJ-1", "NOTES.md", dir)
	if err != nil || d.ID != "10002" || d.Content != "# Spec\nSave.\n" || d.Size != 13 || read(d.Path) != d.Content {
		t.Errorf("by filename = %+v, %v", d, err)
	}
	// Of two of the same name, the latest, in a file of its own.
	d, err = c.DownloadAttachment(ctx, "PROJ-1", "image.png", dir)
	if err != nil || d.ID != "10004" || d.Path != "attachments/PROJ-1/10004-image.png" || d.Content != "" {
		t.Errorf("the latest of two = %+v, %v", d, err)
	}
	// A name can't lead out of the folder.
	d, err = c.DownloadAttachment(ctx, "PROJ-1", "10005", dir)
	if err != nil || d.Path != "attachments/PROJ-1/_._etc_passwd" || read(d.Path) != "root!" {
		t.Errorf("a name with a path = %+v, %v", d, err)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "attachments", "PROJ-1"))
	if len(entries) != 4 {
		t.Errorf("%d files saved, want 4: %v", len(entries), entries)
	}

	for _, tc := range []struct{ key, attachment, want string }{
		{"PROJ-1", "huge.mov", "huge.mov is 60 MB; files over 50 MB aren't downloaded"},
		{"PROJ-1", "nope.png", `PROJ-1 has no attachment "nope.png"; it has screenshot.png (10001), notes.md (10002), image.png (10003)`},
		{"PROJ-1", " ", "give the attachment's id or filename"},
		{"../x", "10001", "not an issue key"},
		{"PROJ-2", "10001", "Issue does not exist"},
	} {
		if _, err := c.DownloadAttachment(ctx, tc.key, tc.attachment, dir); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("DownloadAttachment(%q, %q): err = %v, want %q", tc.key, tc.attachment, err, tc.want)
		}
	}

	// A download larger than it should be leaves nothing behind.
	if _, err := companyfiles.Save(dir, filepath.Join("big", "x.bin"), strings.NewReader("12345"), 4); err == nil {
		t.Error("a file over the limit was saved")
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "big")); len(entries) != 0 {
		t.Errorf("left %v", entries)
	}

	// The tool saves in the company's files.
	cfg := ServerConfig{Client: c, Site: "acme.atlassian.net", Dir: dir}
	out, err := cfg.call(ctx, "download_attachment", json.RawMessage(`{"key":"PROJ-1","attachment":"screenshot.png"}`))
	if d, ok := out.(Downloaded); err != nil || !ok || d.Path != "attachments/PROJ-1/screenshot.png" {
		t.Errorf("download_attachment = %+v, %v", out, err)
	}
}

func TestFileName(t *testing.T) {
	for in, want := range map[string]string{
		"shot.png": "shot.png", "../../x": "_._x", "..": "attachment", ".env": "env", `a\b:c.txt`: "a_b_c.txt",
		"report..final.pdf": "report.final.pdf", "line\nbreak.txt": "line_break.txt", " ": "attachment",
		strings.Repeat("é", 150) + ".png": strings.Repeat("é", 98) + ".png",
	} {
		if got := fileName(in); got != want {
			t.Errorf("fileName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAddAttachment(t *testing.T) {
	ctx := context.Background()
	var got []*http.Request
	c := attachmentJira(t, func(r *http.Request) { got = append(got, r) })
	work, outside := t.TempDir(), t.TempDir()
	cfg := ServerConfig{Client: c, Site: "acme.atlassian.net", Dir: work}
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(work, "browser", "shot 1.png"), "\x89PNG\r\n")
	write(filepath.Join(work, "empty.txt"), "")
	write(filepath.Join(outside, "secret.txt"), "secret")
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(work, "link.txt")); err != nil {
		t.Fatal(err)
	}
	big, err := os.Create(filepath.Join(work, "big.mov"))
	if err != nil {
		t.Fatal(err)
	}
	big.Truncate(maxUpload + 1)
	big.Close()

	out, err := cfg.call(ctx, "add_attachment", json.RawMessage(`{"key":"proj-1","path":"browser/shot 1.png"}`))
	a, ok := out.(Attached)
	if err != nil || !ok || a.ID != "10010" || a.Filename != "shot 1.png" || a.Size != 6 || a.MimeType != "image/png" || a.Wiki != "!shot 1.png|width=600!" ||
		!strings.Contains(a.Hint, `format "wiki"`) {
		t.Fatalf("add_attachment = %+v, %v", out, err)
	}
	if len(got) != 1 || !strings.HasPrefix(got[0].Header.Get("Content-Type"), "multipart/form-data; boundary=") {
		t.Errorf("uploads = %v", got)
	}
	// A file of the workspace by its full path.
	args, _ := json.Marshal(map[string]string{"key": "PROJ-1", "path": filepath.Join(work, "browser", "shot 1.png")})
	if _, err := cfg.call(ctx, "add_attachment", args); err != nil {
		t.Errorf("an absolute path: %v", err)
	}

	before := len(got)
	for _, tc := range []struct{ key, path, want string }{
		{"PROJ-1", "../" + filepath.Base(outside) + "/secret.txt", "isn't in the company's files folder"},
		{"PROJ-1", filepath.Join(outside, "secret.txt"), "isn't in the company's files folder"},
		{"PROJ-1", "link.txt", "isn't a file of the company's files folder"},
		{"PROJ-1", "missing.png", "there is no file missing.png"},
		{"PROJ-1", "browser", "isn't a file"},
		{"PROJ-1", "empty.txt", "is empty"},
		{"PROJ-1", "big.mov", "files over 25 MB can't be sent"},
		{"PROJ-1", " ", "give the path"},
		{"nope", "browser/shot 1.png", "not an issue key"},
	} {
		args, _ := json.Marshal(map[string]string{"key": tc.key, "path": tc.path})
		if _, err := cfg.call(ctx, "add_attachment", args); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("add_attachment(%q, %q): err = %v, want %q", tc.key, tc.path, err, tc.want)
		}
	}
	if len(got) != before {
		t.Errorf("%d refused files were uploaded", len(got)-before)
	}

	// The upload went with the header Jira asks for (the fake refuses
	// others); Jira's own errors come back as they are.
	if _, err := cfg.call(ctx, "add_attachment", json.RawMessage(`{"key":"PROJ-2","path":"browser/shot 1.png"}`)); err == nil || !strings.Contains(err.Error(), "Issue does not exist") {
		t.Errorf("a missing issue: err = %v", err)
	}
}
