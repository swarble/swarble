package runner

// This file is how agents publish artifacts (models.Artifact), pages people
// open again and again, whose data Swarble keeps up to date: the tools of
// Swarble's own MCP server (see officeTools) that look at sources the way a
// page gets them, publish a page, list the office's artifacts, and open one
// to change it.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/swarble/swarble/internal/integrations/mcp"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// sourcesArg describes an artifact's sources, as the tools take them.
var sourcesArg = map[string]any{
	"type":     "array",
	"maxItems": models.MaxSources,
	"description": "Where the page's data comes from, each under a name the page gets it by (data.<name>). " +
		"Swarble fetches them itself, without you, when the page is opened and its data is older than refresh_minutes.",
	"items": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"name": map[string]any{"type": "string", "description": "What the page calls it: letters, digits and _, like posts or visits_by_day."},
			"type": map[string]any{"type": "string", "enum": []string{models.SourceWeb, models.SourceTool, models.SourceFile},
				"description": "web: an address on the web, fetched with GET (an RSS feed, a JSON API, a CSV). " +
					"tool: a tool of one of your integrations, one that only reads. file: one of the company's files."},
			"url": map[string]any{"type": "string", "description": "For web: the address, from https://. It may use a secret of yours as ${NAME}, as in ?key=${WEATHER_KEY}."},
			"headers": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"},
				"description": `For web: headers to send, which may use your secrets, like {"Authorization": "Bearer ${API_TOKEN}"}.`},
			"integration": map[string]any{"type": "string", "description": "For tool: the integration's ID, which is the name of its MCP server."},
			"tool":        map[string]any{"type": "string", "description": "For tool: the tool's name, without mcp__<server>__ before it."},
			"arguments":   map[string]any{"type": "object", "description": "For tool: its arguments, as you would give them."},
			"path":        map[string]any{"type": "string", "description": "For file: its path in the company's files."},
		},
		"required":             []string{"name", "type"},
		"additionalProperties": false,
	},
}

// artifactArg names an artifact.
var artifactArg = map[string]any{"type": "integer", "description": "The artifact's ID, as list_artifacts gives it."}

// previewSourcesTool fetches sources once, the way a page gets them.
var previewSourcesTool = mcp.Tool{
	Name:  "preview_sources",
	Title: "Preview an artifact's sources",
	Description: "Fetch sources the way an artifact's page gets their data, and see the start of what each gives, " +
		"to write the page for what comes: JSON as it is, or else text (XML, CSV, HTML) as a string.",
	InputSchema: map[string]any{
		"type":                 "object",
		"properties":           map[string]any{"sources": sourcesArg},
		"required":             []string{"sources"},
		"additionalProperties": false,
	},
	Annotations: map[string]any{"readOnlyHint": true},
}

// publishArtifactTool publishes a page.
var publishArtifactTool = mcp.Tool{
	Name:  "publish_artifact",
	Title: "Publish an artifact",
	Description: "Publish a page as an artifact, which the people of the office open from Swarble's Artifacts page and your post, " +
		"again and again: Swarble keeps a copy of its files, and fetches its sources again itself when someone opens it and its data is " +
		"older than refresh_minutes. Give the folder of the page (its index.html opens first) or its HTML file, in your workspace or the " +
		"company's files. Its sources are fetched once now: if one fails, nothing is published. With artifact, publish a new version of " +
		"that artifact; the earlier ones stay.",
	InputSchema: map[string]any{
		"type": "object",
		"properties": map[string]any{
			"title":       map[string]any{"type": "string", "description": "What people see it as, like \"Blog traffic\" or \"Industry news\"."},
			"description": map[string]any{"type": "string", "description": "What it shows, in a sentence or two."},
			"path":        map[string]any{"type": "string", "description": "The page's folder, with its index.html, or its HTML file: a full path, or one in your workspace."},
			"sources":     sourcesArg,
			"refresh_minutes": map[string]any{"type": "integer", "minimum": 1, "maximum": models.MaxRefreshMinutes,
				"description": fmt.Sprintf("How old its data may get, in minutes, before opening it fetches it again (default %d). "+
					"Fit it to how often the data changes: 1 for what goes on now, 60 or more for a day's numbers.", models.DefaultRefreshMinutes)},
			"artifact": artifactArg,
			"note":     map[string]any{"type": "string", "description": "For a new version: what changed, in a sentence."},
		},
		"required":             []string{"title", "path"},
		"additionalProperties": false,
	},
}

// listArtifactsTool lists the office's artifacts.
var listArtifactsTool = mcp.Tool{
	Name:        "list_artifacts",
	Title:       "List the artifacts",
	Description: "List the office's artifacts, the latest first: each one's ID, title, what it shows, its version, who published it, and its sources.",
	InputSchema: map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
	Annotations: map[string]any{"readOnlyHint": true},
}

// openArtifactTool copies an artifact's files into the workspace.
var openArtifactTool = mcp.Tool{
	Name:  "open_artifact",
	Title: "Open an artifact to change it",
	Description: "Copy the files of an artifact's current version into a folder of your workspace, to change them, " +
		"and get its sources and settings. Then publish the folder with publish_artifact and its ID, which makes a new version.",
	InputSchema: map[string]any{
		"type":                 "object",
		"properties":           map[string]any{"artifact": artifactArg},
		"required":             []string{"artifact"},
		"additionalProperties": false,
	},
}

// artifactTools are the tools of Swarble's own MCP server for artifacts.
var artifactTools = []mcp.Tool{previewSourcesTool, publishArtifactTool, listArtifactsTool, openArtifactTool}

// publishing is what publish_artifact took.
type publishing struct {
	Title          string          `json:"title"`
	Description    string          `json:"description"`
	Path           string          `json:"path"`
	Sources        []models.Source `json:"sources"`
	RefreshMinutes int             `json:"refresh_minutes"`
	Artifact       int64           `json:"artifact"`
	Note           string          `json:"note"`
}

// artifactCall runs artifact tool name with args, for run, in job j. Its
// errors are written for the agent.
func (q *Queue) artifactCall(ctx context.Context, j Job, run models.Run, name string, args json.RawMessage) (any, error) {
	var in publishing
	if err := mcp.DecodeArgs(args, &in); err != nil {
		return nil, errors.New("the arguments aren't what " + name + " takes: " + err.Error())
	}
	switch name {
	case previewSourcesTool.Name:
		return q.previewSources(ctx, j.Agent, in.Sources)
	case publishArtifactTool.Name:
		return q.publishArtifact(ctx, j, run, in)
	case listArtifactsTool.Name:
		return q.listArtifacts(ctx)
	case openArtifactTool.Name:
		return q.openArtifact(ctx, j, in.Artifact)
	}
	return nil, fmt.Errorf("there is no tool %q", name)
}

// fetchSources checks sources, as agent gave them, and fetches each once,
// as its page would get it: what each gave, or why it didn't, by name.
func (q *Queue) fetchSources(ctx context.Context, agent models.Agent, sources []models.Source) ([]models.Source, map[string]json.RawMessage, map[string]error, error) {
	sources, err := models.CleanSources(sources)
	if err != nil {
		return nil, nil, nil, errors.New(upper(err.Error()))
	}
	got := map[string]json.RawMessage{}
	failed := map[string]error{}
	for _, src := range sources {
		if src.Type == models.SourceTool && !slices.Contains(agent.Integrations, src.Integration) {
			failed[src.Name] = fmt.Errorf("the integration %s isn't one of yours: yours, by ID, are %s", src.Integration, list(agent.Integrations))
			continue
		}
		data, err := q.sources.Fetch(ctx, src, agent)
		if err != nil {
			failed[src.Name] = err
			continue
		}
		got[src.Name] = data
	}
	return sources, got, failed, nil
}

// previewSources fetches sources once, for agent, and says what each gave.
func (q *Queue) previewSources(ctx context.Context, agent models.Agent, sources []models.Source) (string, error) {
	if len(sources) == 0 {
		return "", errors.New("Give the sources to fetch.")
	}
	sources, got, failed, err := q.fetchSources(ctx, agent, sources)
	if err != nil {
		return "", err
	}
	var w strings.Builder
	for _, src := range sources {
		if err := failed[src.Name]; err != nil {
			fmt.Fprintf(&w, "## %s: couldn't be fetched\n\n%s\n\n", src.Name, upper(err.Error()))
			continue
		}
		kind, size, text := preview(got[src.Name], 3000)
		fmt.Fprintf(&w, "## %s: %s, %s\n\n%s\n\n", src.Name, kind, size, text)
	}
	return strings.TrimSpace(w.String()), nil
}

// preview says what a source gave: JSON or text, how much, and its start,
// up to n characters.
func preview(data json.RawMessage, n int) (kind, size, start string) {
	size = byteSize(len(data))
	var text string
	if json.Unmarshal(data, &text) == nil {
		return "text", byteSize(len(text)), cutText(text, n)
	}
	var b bytes.Buffer
	if json.Indent(&b, data, "", "  ") == nil {
		data = b.Bytes()
	}
	return "JSON", size, cutText(string(data), n)
}

// publishArtifact publishes the page in, for run of job j.
func (q *Queue) publishArtifact(ctx context.Context, j Job, run models.Run, in publishing) (string, error) {
	title, description, err := models.CleanArtifactText(in.Title, in.Description)
	if err != nil {
		return "", errors.New(upper(err.Error()))
	}
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > models.MaxArtifactText {
		return "", fmt.Errorf("The note is too long: at most %d characters.", models.MaxArtifactText)
	}
	a := models.Artifact{ID: in.Artifact}
	if in.Artifact != 0 {
		if a, err = q.store.Artifact(ctx, in.Artifact); errors.Is(err, store.ErrNotFound) {
			return "", fmt.Errorf("There is no artifact %d: list_artifacts lists them. Leave artifact out to publish a new one.", in.Artifact)
		} else if err != nil {
			return "", err
		}
	}
	a.Title, a.Description = title, description
	root, rel, err := agentPath(j, in.Path)
	if err != nil {
		return "", err
	}
	defer root.Close()

	sources, got, failed, err := q.fetchSources(ctx, j.Agent, in.Sources)
	if err != nil {
		return "", err
	}
	if len(failed) > 0 {
		var w strings.Builder
		w.WriteString("Nothing was published: these sources couldn't be fetched. Fix them, or leave them out, and publish it again.\n")
		for _, src := range sources {
			if err := failed[src.Name]; err != nil {
				w.WriteString("- " + src.Name + ": " + upper(err.Error()) + "\n")
			}
		}
		return "", errors.New(strings.TrimSpace(w.String()))
	}
	refresh := models.CleanRefresh(in.RefreshMinutes)
	published, err := q.store.PublishArtifact(ctx, a, models.ArtifactVersion{
		AgentID: j.Agent.ID, RunID: run.ID, UserID: run.UserID, Note: note, Sources: sources, RefreshMinutes: refresh,
	}, root, rel)
	if errors.Is(err, store.ErrNotFound) {
		return "", fmt.Errorf("There is no artifact %d anymore: someone deleted it. Leave artifact out to publish a new one.", in.Artifact)
	}
	if err != nil {
		return "", errors.New(upper(err.Error()))
	}
	// Its first data is what was just fetched: opening it needs no wait.
	at := time.Now().UnixMilli()
	data := models.ArtifactData{Version: published.Version, RefreshedAt: at, Sources: map[string]models.SourceData{}}
	for name, d := range got {
		data.Sources[name] = models.SourceData{Data: d, FetchedAt: at}
	}
	if err := q.store.SaveArtifactData(ctx, published.ID, data); err != nil {
		return "", err
	}

	var w strings.Builder
	fmt.Fprintf(&w, "Published %q as artifact %d, version %d. People open it from your post and from Swarble's Artifacts page: "+
		"link it in your reply as [%s](#/artifacts/%d).", published.Title, published.ID, published.Version, published.Title, published.ID)
	if len(sources) > 0 {
		var parts []string
		for _, src := range sources {
			kind, size, _ := preview(got[src.Name], 0)
			parts = append(parts, fmt.Sprintf("%s (%s, %s)", src.Name, kind, size))
		}
		fmt.Fprintf(&w, " Its data now: %s. Swarble fetches it again when someone opens the page and it is older than %d minutes.",
			strings.Join(parts, ", "), refresh)
	} else {
		w.WriteString(" It has no sources: it shows what its files hold, as they are.")
	}
	return w.String(), nil
}

// listArtifacts lists the office's artifacts, for an agent.
func (q *Queue) listArtifacts(ctx context.Context) (any, error) {
	list, err := q.store.Artifacts(ctx)
	if err != nil {
		return nil, err
	}
	type source struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	type listed struct {
		ID          int64    `json:"id"`
		Title       string   `json:"title"`
		Description string   `json:"description,omitempty"`
		Version     int      `json:"version"`
		By          string   `json:"published_by,omitempty"`
		Updated     string   `json:"updated"`
		Sources     []source `json:"sources"`
	}
	out := []listed{}
	for _, a := range list {
		l := listed{ID: a.ID, Title: a.Title, Description: a.Description, Version: a.Version, Sources: []source{},
			Updated: time.UnixMilli(a.UpdatedAt).Format(time.RFC3339)}
		if a.AgentID != "" {
			l.By = q.agentName(ctx, a.AgentID)
		}
		for _, s := range a.Sources {
			l.Sources = append(l.Sources, source{s.Name, s.Type})
		}
		out = append(out, l)
	}
	return out, nil
}

// openArtifact copies the files of artifact id into j's workspace, and says
// what the agent needs to publish it again.
func (q *Queue) openArtifact(ctx context.Context, j Job, id int64) (any, error) {
	a, err := q.store.Artifact(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("There is no artifact %d: list_artifacts lists them.", id)
	}
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(j.Dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dir := path.Join("artifacts", strconv.FormatInt(a.ID, 10))
	if err := q.store.CopyArtifact(ctx, a.ID, a.Version, root, dir); err != nil {
		return nil, fmt.Errorf("Its files couldn't be copied into %s of your workspace: %v", dir, err)
	}
	folder := filepath.Join(j.Dir, filepath.FromSlash(dir))
	return map[string]any{
		"folder":          folder,
		"artifact":        a.ID,
		"title":           a.Title,
		"description":     a.Description,
		"version":         a.Version,
		"sources":         a.Sources,
		"refresh_minutes": a.RefreshMinutes,
		"next": fmt.Sprintf("Change the files in %s, then publish_artifact with path %q, artifact %d, its sources (changed or not) and a note, "+
			"to make version %d.", folder, folder, a.ID, a.Version+1),
	}, nil
}

// agentPath finds p, a path an agent gave (a full path, or one in its
// workspace), in its workspace or in the company's files: the root of the
// one it is in, and its path there. Swarble's other folders stay out of
// reach, even through a link.
func agentPath(j Job, p string) (*os.Root, string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return nil, "", errors.New("Give the path of the page's folder, or of its HTML file.")
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(j.Dir, p)
	}
	p = filepath.Clean(p)
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	for _, base := range []string{j.Dir, j.Files} {
		if base == "" {
			continue
		}
		if real, err := filepath.EvalSymlinks(base); err == nil {
			base = real
		}
		rel, err := filepath.Rel(base, p)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		root, err := os.OpenRoot(base)
		if err != nil {
			return nil, "", err
		}
		return root, filepath.ToSlash(rel), nil
	}
	return nil, "", fmt.Errorf("Publish a page from your workspace or the company's files (%s): %s is in neither.", j.Files, p)
}

// upper returns an error's text as a sentence: from a capital letter, with
// a full stop.
func upper(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	r, n := utf8.DecodeRuneInString(s)
	s = string(unicode.ToUpper(r)) + s[n:]
	if !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, ":") {
		s += "."
	}
	return s
}

// byteSize says how large n bytes are.
func byteSize(n int) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d bytes", n)
	case n < 1<<20:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

// cutText returns s, cut to n characters at most, saying so if it was.
func cutText(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "\n… (cut here)"
}
