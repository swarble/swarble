package models

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Artifact is a page an agent made for people to open again and again: a
// report, a dashboard, the news of a feed, a small web app. Swarble keeps
// its files, and shows it in a frame of its own, sandboxed: the page reaches
// nothing but its own files and its data.
//
// Its data comes from its Sources, which Swarble fetches itself, without
// the agent and without AI, when someone opens the page and the data is
// older than RefreshMinutes: the page shows the same thing, up to date.
//
// An agent publishes one with a tool Swarble gives its runs. Publishing it
// again makes a new version; the earlier ones stay, to go back to.
// Everyone signed in sees every artifact, as they see the company's files.
type Artifact struct {
	ID             int64    `json:"id"`
	Title          string   `json:"title"`
	Description    string   `json:"description"` // what it shows, in a line or two
	Version        int      `json:"version"`     // its current version, from 1
	AgentID        string   `json:"agent_id"`    // the agent that published its current version; "" if a person went back to an earlier one
	RunID          int64    `json:"run_id"`      // the run that did; 0 if a person
	PostID         int64    `json:"post_id"`     // that run's conversation: its first run
	Sources        []Source `json:"sources"`     // where its current version's data comes from
	RefreshMinutes int      `json:"refresh_minutes"`
	RefreshedAt    int64    `json:"refreshed_at"` // when its data was fetched last; 0 if never
	CreatedAt      int64    `json:"created_at"`   // Unix milliseconds
	UpdatedAt      int64    `json:"updated_at"`   // when its current version was published

	// URL is where the web UI loads the page from, for a while: an address
	// that names the version and that Swarble signed, since the page itself
	// has no sign-in. Set by the server.
	URL string `json:"url,omitempty"`
	// Versions are all its versions, the newest first, where one artifact
	// is shown.
	Versions []ArtifactVersion `json:"versions,omitempty"`
}

// ArtifactVersion is a version of an artifact: its files, its sources, and
// who published it.
type ArtifactVersion struct {
	Version        int      `json:"version"`
	AgentID        string   `json:"agent_id"` // the agent that published it; "" if a person went back to an earlier version
	RunID          int64    `json:"run_id"`   // the run that did; 0 if a person
	PostID         int64    `json:"post_id"`  // that run's conversation: its first run; 0 if none
	UserID         int64    `json:"user_id"`  // who started that conversation, or went back to an earlier version
	UserName       string   `json:"user_name"`
	Note           string   `json:"note"` // what changed, as the agent said, or which version a person went back to
	Sources        []Source `json:"sources"`
	RefreshMinutes int      `json:"refresh_minutes"`
	CreatedAt      int64    `json:"created_at"`
}

// ArtifactRef names an artifact a run published, and the version it made.
type ArtifactRef struct {
	ID      int64  `json:"id"`
	Version int    `json:"version"`
	Title   string `json:"title"`
}

// Source is where a piece of an artifact's data comes from, under a name
// the page gets it by. Type says which of its fields count:
//
//   - SourceWeb: an address on the web (an RSS feed, a JSON API, a CSV),
//     fetched with GET, under the web rules agents have here (see Access);
//     the address and the headers may use a secret as ${NAME}, whose value
//     Swarble puts in, out of the page's sight;
//   - SourceTool: a tool of one of the company's integrations, one that
//     only reads, with its arguments;
//   - SourceFile: one of the company's files, by its path there.
type Source struct {
	Name string `json:"name"`
	Type string `json:"type"`

	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`

	Integration string          `json:"integration,omitempty"` // the integration's ID
	Tool        string          `json:"tool,omitempty"`
	Arguments   json.RawMessage `json:"arguments,omitempty"`

	Path string `json:"path,omitempty"`
}

// The types of sources.
const (
	SourceWeb  = "web"
	SourceTool = "tool"
	SourceFile = "file"
)

// ArtifactData is what an artifact's sources gave when they were fetched
// last, which its page gets: by source name, the data, or why there is
// none new.
type ArtifactData struct {
	Version     int                   `json:"version"`      // the version whose sources these are
	RefreshedAt int64                 `json:"refreshed_at"` // when they were fetched; 0 if never
	Sources     map[string]SourceData `json:"sources"`
}

// SourceData is what a source gave: JSON as it came (an integration's
// tools' answers, a JSON API's), or else the text it came as, as a JSON
// string (an RSS feed's XML, a CSV). If it couldn't be fetched the last
// time, Error says why, and Data is what it gave before, from FetchedAt.
type SourceData struct {
	Data      json.RawMessage `json:"data"`
	Error     string          `json:"error,omitempty"`
	FetchedAt int64           `json:"fetched_at"` // when Data was fetched; 0 if never
}

// The limits of artifacts.
const (
	MaxArtifactFiles      = 200      // files in a version
	MaxArtifactBytes      = 20 << 20 // the files of a version together
	MaxSources            = 20
	MaxSourceBytes        = 5 << 20 // what one source gives
	MaxArtifactTitle      = 120
	MaxArtifactText       = 1000 // a description, or a version's note
	DefaultRefreshMinutes = 15
	MaxRefreshMinutes     = 7 * 24 * 60
)

// ArtifactIndex is the page of an artifact's files that opens first.
const ArtifactIndex = "index.html"

// sourceName is what a source's name looks like: what the page's script
// writes after data., like data.posts.
var sourceName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

// SecretRef is how a web source uses a secret: ${NAME}.
var SecretRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// CleanArtifactText returns title and description as Swarble keeps them, or
// what is wrong with them, for the agent that wrote them.
func CleanArtifactText(title, description string) (string, string, error) {
	title = strings.Join(strings.Fields(title), " ")
	description = strings.TrimSpace(description)
	switch {
	case title == "":
		return "", "", errors.New("give the artifact a title")
	case utf8.RuneCountInString(title) > MaxArtifactTitle:
		return "", "", fmt.Errorf("the title is too long: at most %d characters", MaxArtifactTitle)
	case utf8.RuneCountInString(description) > MaxArtifactText:
		return "", "", fmt.Errorf("the description is too long: at most %d characters", MaxArtifactText)
	}
	return title, description, nil
}

// CleanRefresh returns how many minutes an artifact's data lasts: minutes,
// within the limits, or the default if it is 0.
func CleanRefresh(minutes int) int {
	if minutes <= 0 {
		return DefaultRefreshMinutes
	}
	return min(minutes, MaxRefreshMinutes)
}

// CleanSources returns sources as Swarble keeps them, or what is wrong with
// them, written for the agent that wrote them.
func CleanSources(sources []Source) ([]Source, error) {
	if len(sources) > MaxSources {
		return nil, fmt.Errorf("give at most %d sources", MaxSources)
	}
	seen := map[string]bool{}
	clean := make([]Source, 0, len(sources))
	for i, s := range sources {
		s.Name = strings.TrimSpace(s.Name)
		s.Type = strings.ToLower(strings.TrimSpace(s.Type))
		which := fmt.Sprintf("source %d", i+1)
		if s.Name != "" {
			which = "source " + s.Name
		}
		switch {
		case !sourceName.MatchString(s.Name):
			return nil, fmt.Errorf("%s: name it with letters, digits and _, starting with a letter, like posts or traffic_by_day: the page gets its data as data.<name>", which)
		case seen[s.Name]:
			return nil, fmt.Errorf("two sources are named %s: give each a name of its own", s.Name)
		}
		seen[s.Name] = true
		kept := Source{Name: s.Name, Type: s.Type}
		switch s.Type {
		case SourceWeb:
			u, err := url.Parse(SecretRef.ReplaceAllString(strings.TrimSpace(s.URL), "x"))
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return nil, fmt.Errorf("%s: give the whole address of a page on the web, from http:// or https://", which)
			}
			if SecretRef.MatchString(u.Host) {
				return nil, fmt.Errorf("%s: a secret can't be in the address's host name", which)
			}
			kept.URL = strings.TrimSpace(s.URL)
			for k, v := range s.Headers {
				k = http.CanonicalHeaderKey(strings.TrimSpace(k))
				if k == "" || strings.ContainsAny(k, " :\r\n") || strings.ContainsAny(v, "\r\n") {
					return nil, fmt.Errorf("%s: the header %q isn't one that can be sent", which, k)
				}
				if kept.Headers == nil {
					kept.Headers = map[string]string{}
				}
				kept.Headers[k] = v
			}
		case SourceTool:
			kept.Integration, kept.Tool = strings.TrimSpace(s.Integration), strings.TrimSpace(s.Tool)
			if kept.Integration == "" || kept.Tool == "" {
				return nil, fmt.Errorf("%s: name the integration, by its ID, and the tool, by its name", which)
			}
			args := strings.TrimSpace(string(s.Arguments))
			if args == "" || args == "null" {
				args = "{}"
			}
			var obj map[string]any
			if json.Unmarshal([]byte(args), &obj) != nil {
				return nil, fmt.Errorf("%s: give the tool's arguments as a JSON object", which)
			}
			kept.Arguments = json.RawMessage(args)
		case SourceFile:
			kept.Path = strings.TrimSpace(s.Path)
			if kept.Path == "" {
				return nil, fmt.Errorf("%s: give the file's path in the company's files", which)
			}
		default:
			return nil, fmt.Errorf("%s: its type is web, tool or file", which)
		}
		clean = append(clean, kept)
	}
	return clean, nil
}
