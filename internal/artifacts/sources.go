package artifacts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"os"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/htmlindex"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/integrations"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// Fetch fetches source src once, for agent, which published it or is about
// to: what the page gets as its data, JSON. Its errors are written for the
// agent, in English, and for the people who see them on the page, in their
// language with i18n.Text, and never hold a secret's value.
func (f *Fetcher) Fetch(ctx context.Context, src models.Source, agent models.Agent) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, sourceTime)
	defer cancel()
	switch src.Type {
	case models.SourceWeb:
		return f.web(ctx, src, agent)
	case models.SourceTool:
		return f.tool(ctx, src, agent)
	case models.SourceFile:
		return f.file(ctx, src)
	}
	return nil, i18n.Errorf("a source is of type web, tool or file, not %q", src.Type)
}

// tool runs the tool of an integration that src names, for agent.
func (f *Fetcher) tool(ctx context.Context, src models.Source, agent models.Agent) (json.RawMessage, error) {
	in, err := f.store.Integration(ctx, src.Integration)
	if errors.Is(err, store.ErrNotFound) {
		return nil, i18n.Errorf("there is no integration %q: name it by its ID", src.Integration)
	}
	if err != nil {
		return nil, err
	}
	// What a tool saves goes nowhere: the page gets only its answer.
	dir, err := os.MkdirTemp("", "swarble-source-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	got, err := integrations.ReadTool(ctx, in, integrations.Run{Agent: agent, Dir: dir, Store: f.store}, src.Tool, src.Arguments)
	if err != nil {
		return nil, i18n.Errorf("%s of %s: %w", src.Tool, in.Name, err)
	}
	b, err := json.Marshal(got)
	if err != nil {
		return nil, err
	}
	if len(b) > models.MaxSourceBytes {
		return nil, i18n.Errorf("%s of %s gave more than %d MB: ask it for less", src.Tool, in.Name, models.MaxSourceBytes>>20)
	}
	return b, nil
}

// file reads the file of the company's files that src names.
func (f *Fetcher) file(ctx context.Context, src models.Source) (json.RawMessage, error) {
	name, ok := f.store.CleanFilePath(src.Path)
	if !ok {
		return nil, i18n.Errorf("there is no file %s in the company's files: give its path there", src.Path)
	}
	file, info, err := f.store.OpenFile(ctx, name)
	if err != nil {
		return nil, i18n.Errorf("there is no file %s in the company's files: give its path there", name)
	}
	defer file.Close()
	if info.IsDir() {
		return nil, i18n.Errorf("there is no file %s in the company's files: it is a folder", name)
	}
	b, err := readAll(file)
	if err != nil {
		return nil, i18n.Errorf("%s: %w", name, err)
	}
	return decode(b, "", name)
}

// readAll reads r, up to what a source may give.
func readAll(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, models.MaxSourceBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > models.MaxSourceBytes {
		return nil, i18n.Errorf("it is larger than %d MB, more than a page may get", models.MaxSourceBytes>>20)
	}
	return b, nil
}

// decode returns b, what a source gave, as JSON for the page: JSON as it
// is, or else its text, as a string. ctype is its Content-Type, if it came
// with one, and name the name of its file or address.
func decode(b []byte, ctype, name string) (json.RawMessage, error) {
	media, params, _ := mime.ParseMediaType(ctype)
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte("\uFEFF")))
	looksJSON := media == "application/json" || strings.HasSuffix(media, "+json") || strings.EqualFold(path.Ext(name), ".json") ||
		len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[')
	if looksJSON && json.Valid(trimmed) {
		return bytes.Clone(trimmed), nil
	}
	text, err := asText(b, params["charset"])
	if err != nil {
		return nil, err
	}
	return json.Marshal(text)
}

// xmlEncoding finds the encoding an XML document says it is in.
var xmlEncoding = regexp.MustCompile(`^\s*<\?xml[^>]*\sencoding=["']([A-Za-z0-9._-]+)["']`)

// asText returns b as UTF-8 text: in charset, or the encoding its XML
// declaration names, or UTF-8.
func asText(b []byte, charset string) (string, error) {
	if charset == "" {
		if m := xmlEncoding.FindSubmatch(b[:min(len(b), 200)]); m != nil {
			charset = string(m[1])
		}
	}
	if charset != "" && !strings.EqualFold(charset, "utf-8") && !strings.EqualFold(charset, "utf8") {
		if enc, err := htmlindex.Get(charset); err == nil {
			if out, err := enc.NewDecoder().Bytes(b); err == nil {
				b = out
			}
		}
	}
	b = bytes.TrimPrefix(b, []byte("\uFEFF"))
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return "", i18n.Errorf("it isn't text or JSON: a page gets text, such as JSON, XML, CSV or HTML")
	}
	return string(b), nil
}
