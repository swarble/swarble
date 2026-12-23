package jira

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/swarble/swarble/internal/integrations/companyfiles"
)

// Limits of attachments: the largest file DownloadAttachment saves and
// AddAttachment sends, and the largest text file whose content
// DownloadAttachment returns as well.
const (
	maxDownload = 50 << 20
	maxUpload   = 25 << 20
	maxInline   = 100 << 10
)

// Attachment is a file attached to an issue.
type Attachment struct {
	ID       string `json:"id"`
	Filename string `json:"filename"`
	MimeType string `json:"mime_type,omitempty"`
	Size     int64  `json:"size"`
	Created  string `json:"created,omitempty"`
	Author   string `json:"author,omitempty"`
}

// rawAttachment is an attachment as Jira sends it.
type rawAttachment struct {
	ID       anyID   `json:"id"`
	Filename string  `json:"filename"`
	MimeType string  `json:"mimeType"`
	Size     int64   `json:"size"`
	Created  string  `json:"created"`
	Author   *person `json:"author"`
}

func (a rawAttachment) attachment() Attachment {
	return Attachment{ID: string(a.ID), Filename: a.Filename, MimeType: a.MimeType, Size: a.Size, Created: day(a.Created), Author: a.Author.name()}
}

// anyID is an ID that Jira sends as a string or as a number.
type anyID string

func (id *anyID) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*id = anyID(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*id = anyID(n.String())
	return nil
}

// Downloaded is an attachment saved to a file.
type Downloaded struct {
	Issue    string `json:"issue"`
	ID       string `json:"id"`
	Filename string `json:"filename"`
	// Path is the file's, relative to the folder it was saved in.
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	MimeType string `json:"mime_type,omitempty"`
	// Content is the text of a small text file.
	Content string `json:"content,omitempty"`
}

// DownloadAttachment saves an attachment of an issue, like PROJ-123, given
// by its ID or its filename (of several of that name, the latest), in
// folder dir as attachments/<KEY>/<filename>. Files over 50 MB aren't
// saved. The content of a text file of up to 100 KB is returned too.
func (c *Client) DownloadAttachment(ctx context.Context, key, attachment, dir string) (Downloaded, error) {
	key = strings.ToUpper(strings.TrimSpace(key))
	if !keyPattern.MatchString(key) {
		return Downloaded{}, fmt.Errorf("%q is not an issue key like PROJ-123", key)
	}
	if strings.TrimSpace(attachment) == "" {
		return Downloaded{}, errors.New("give the attachment's id or filename, as get_issue lists them")
	}
	var r rawIssue
	if err := c.get(ctx, "/rest/api/3/issue/"+url.PathEscape(key), url.Values{"fields": {"attachment"}}, &r); err != nil {
		return Downloaded{}, err
	}
	all := r.Fields.Attachments
	a, err := findAttachment(key, all, attachment)
	if err != nil {
		return Downloaded{}, err
	}
	if a.Size > maxDownload {
		return Downloaded{}, fmt.Errorf("%s is %d MB; files over %d MB aren't downloaded", a.Filename, a.Size>>20, maxDownload>>20)
	}
	name := fileName(a.Filename)
	for _, o := range all {
		if o.ID != a.ID && strings.EqualFold(fileName(o.Filename), name) {
			name = string(a.ID) + "-" + name // each of the same name has a file of its own
			break
		}
	}
	// Without redirect=false, Jira redirects to where the file is kept.
	req, err := c.request(ctx, http.MethodGet, "/rest/api/3/attachment/content/"+url.PathEscape(string(a.ID)), url.Values{"redirect": {"false"}}, nil)
	if err != nil {
		return Downloaded{}, err
	}
	req.Header.Set("Accept", "*/*")
	res, err := c.send(req, c.transfers())
	if err != nil {
		return Downloaded{}, err
	}
	defer res.Body.Close()
	if res.ContentLength > maxDownload {
		return Downloaded{}, fmt.Errorf("%s is %d MB; files over %d MB aren't downloaded", a.Filename, res.ContentLength>>20, maxDownload>>20)
	}
	rel := filepath.Join("attachments", key, name)
	size, err := companyfiles.Save(dir, rel, res.Body, maxDownload)
	if err != nil {
		return Downloaded{}, fmt.Errorf("could not save %s: %w", a.Filename, err)
	}
	sent, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	out := Downloaded{Issue: key, ID: string(a.ID), Filename: a.Filename, Path: filepath.ToSlash(rel), Size: size, MimeType: cmp.Or(a.MimeType, sent)}
	if size <= maxInline && isText(out.MimeType, name) {
		if b, _, err := companyfiles.ReadFile(dir, rel, maxInline); err == nil && utf8.Valid(b) {
			out.Content = string(b)
		}
	}
	return out, nil
}

// findAttachment finds an attachment of an issue by its ID or, failing
// that, by its filename in any case; of several of that name, the latest.
func findAttachment(key string, all []rawAttachment, want string) (rawAttachment, error) {
	want = strings.TrimSpace(want)
	var found *rawAttachment
	for i, a := range all {
		switch {
		case string(a.ID) == want:
			return a, nil
		case strings.EqualFold(a.Filename, want) && (found == nil || parseTime(a.Created).After(parseTime(found.Created))):
			found = &all[i]
		}
	}
	if found != nil {
		return *found, nil
	}
	if len(all) == 0 {
		return rawAttachment{}, fmt.Errorf("%s has no attachments", key)
	}
	var has []string
	for _, a := range all {
		has = append(has, fmt.Sprintf("%s (%s)", a.Filename, a.ID))
	}
	return rawAttachment{}, fmt.Errorf("%s has no attachment %q; it has %s", key, want, strings.Join(has, ", "))
}

// fileName is an attachment's name made safe for a file: no folders, no
// "..", not hidden and not too long.
func fileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' || unicode.IsControl(r) {
			return '_'
		}
		return r
	}, name)
	for strings.Contains(name, "..") {
		name = strings.ReplaceAll(name, "..", ".")
	}
	name = strings.TrimLeft(strings.TrimSpace(name), ".")
	if name == "" {
		return "attachment"
	}
	if len(name) > 200 {
		ext := filepath.Ext(name)
		if len(ext) > 20 {
			ext = ""
		}
		base := name[:200-len(ext)]
		for !utf8.ValidString(base) {
			base = base[:len(base)-1]
		}
		name = base + ext
	}
	return name
}

// isText reports whether a file of media type t, named name, is text that
// can be returned as it is.
func isText(t, name string) bool {
	t, _, _ = mime.ParseMediaType(t)
	if strings.HasPrefix(t, "text/") || t == "application/json" {
		return true
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".txt", ".csv", ".log", ".yaml", ".yml", ".json":
		return true
	}
	return false
}

// Attached is a file attached to an issue.
type Attached struct {
	Issue    string `json:"issue"`
	ID       string `json:"id,omitempty"`
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
	MimeType string `json:"mime_type,omitempty"`
	// Wiki is how a comment in Jira wiki markup shows it, and Hint says so.
	Wiki string `json:"wiki_markup"`
	Hint string `json:"hint"`
}

var quoteEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`)

// AddAttachment attaches f, one of the company's files of at most 25
// MB, to an issue, like PROJ-123, as the user the client is authenticated
// as.
func (c *Client) AddAttachment(ctx context.Context, key string, f *companyfiles.File) (Attached, error) {
	key = strings.ToUpper(strings.TrimSpace(key))
	if !keyPattern.MatchString(key) {
		return Attached{}, fmt.Errorf("%q is not an issue key like PROJ-123", key)
	}
	if f.Size == 0 {
		return Attached{}, fmt.Errorf("%s is empty", f.Rel)
	}
	name := filepath.Base(f.Rel)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, quoteEscaper.Replace(name)))
	h.Set("Content-Type", fileType(name))
	part, err := mw.CreatePart(h)
	if err == nil {
		_, err = io.Copy(part, io.LimitReader(f, maxUpload))
	}
	if err == nil {
		err = mw.Close()
	}
	if err != nil {
		return Attached{}, fmt.Errorf("can't read %s: %w", f.Rel, err)
	}
	req, err := c.request(ctx, http.MethodPost, "/rest/api/3/issue/"+url.PathEscape(key)+"/attachments", nil, &body)
	if err != nil {
		return Attached{}, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	// Jira takes uploads only with this header, which forms posted from
	// other sites can't have.
	req.Header.Set("X-Atlassian-Token", "no-check")
	res, err := c.send(req, c.transfers())
	if err != nil {
		return Attached{}, err
	}
	defer res.Body.Close()
	out := Attached{Issue: key, Filename: name, Size: f.Size, MimeType: fileType(name)}
	var added []rawAttachment
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&added) == nil && len(added) > 0 {
		a := added[0]
		out.ID, out.Filename, out.Size, out.MimeType = string(a.ID), cmp.Or(a.Filename, name), cmp.Or(a.Size, out.Size), cmp.Or(a.MimeType, out.MimeType)
	}
	out.Wiki = "[^" + out.Filename + "]"
	if strings.HasPrefix(out.MimeType, "image/") || strings.HasPrefix(fileType(out.Filename), "image/") {
		out.Wiki = "!" + out.Filename + "|width=600!"
	}
	out.Hint = fmt.Sprintf(`To show it in a comment, write the comment in wiki markup (comment_on_issue with format "wiki") and put %s where it goes.`, out.Wiki)
	return out, nil
}

// fileType is the media type of a file named name, by its extension.
func fileType(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	switch ext {
	case ".md", ".markdown":
		return "text/markdown"
	case ".yaml", ".yml":
		return "application/yaml"
	case ".log":
		return "text/plain"
	}
	return "application/octet-stream"
}
