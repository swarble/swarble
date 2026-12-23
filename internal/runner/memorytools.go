package runner

// This file is the tools of the memory that Swarble serves every run, on
// the MCP server of its own tools (officeServer): search_memory and
// read_memory, which find and read what the office keeps, and remember,
// which saves a line in the agent's own memory. Their names and arguments
// are a contract that only grows (see the README's "Memory format"): what
// they find may change, how they are called doesn't.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/swarble/swarble/internal/integrations/mcp"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// searchMemoryTool searches the memory.
var searchMemoryTool = mcp.Tool{
	Name:  "search_memory",
	Title: "Search the memory",
	Description: "Search what the office keeps: the company memory (the notes people write and the files they uploaded), your own memory, " +
		"and the office's posts (past tasks and their answers). It finds words inside others, without case or accents, so a word's stem finds it with any ending. " +
		"It gives the best pieces it found, each with a ref in brackets: read_memory reads all of one.",
	InputSchema: map[string]any{
		"type": "object",
		"properties": map[string]any{
			"query": map[string]any{"type": "string", "description": "What to find, in a few telling words, as they would be written there."},
			"scope": map[string]any{"type": "string", "enum": []string{models.ScopeCompany, models.ScopeOwn, models.ScopePosts},
				"description": "Where to search: the company memory, your own memory, or the posts. Leave it out to search everywhere."},
		},
		"required":             []string{"query"},
		"additionalProperties": false,
	},
}

// readMemoryTool reads a note, a file, a memory file or a post.
var readMemoryTool = mcp.Tool{
	Name:  "read_memory",
	Title: "Read from the memory",
	Description: "Read all of a note or file of the company memory, a file of your own memory, or a post with its replies: " +
		"by the ref that search_memory or your instructions give it in brackets.",
	InputSchema: map[string]any{
		"type": "object",
		"properties": map[string]any{
			"ref": map[string]any{"type": "string", "description": "Like company:pricing.md, own:memory-topics/customers.md or post:12."},
		},
		"required":             []string{"ref"},
		"additionalProperties": false,
	},
}

// rememberTool saves a line in the agent's own memory.
var rememberTool = mcp.Tool{
	Name:  "remember",
	Title: "Remember",
	Description: "Save something you learned that helps you in later work, in your own memory, which only you see: a line in " + models.AgentMemoryFile +
		", which you are told before every task, or in a topic file it points to, which you read when a task needs it. " +
		"Swarble adds the day and the post it comes from.",
	InputSchema: map[string]any{
		"type": "object",
		"properties": map[string]any{
			"fact": map[string]any{"type": "string", "description": "What to remember, in a short line that makes sense on its own later."},
			"topic": map[string]any{"type": "string", "description": "A topic to keep it under, like customers or tools, when it is one of many on one subject. " +
				"Leave it out for a line of " + models.AgentMemoryFile + " itself, which you see before every task."},
			"replaces": map[string]any{"type": "string", "description": "A line you remembered that this makes no longer true, or a part of it as it is written: " +
				"it goes to your archive. Leave it out if none."},
		},
		"required":             []string{"fact"},
		"additionalProperties": false,
	},
}

// memoryTools are the tools of the memory, which every run has.
var memoryTools = []mcp.Tool{searchMemoryTool, readMemoryTool, rememberTool}

// maxRead is how much read_memory gives at once, in bytes.
const maxRead = 40 << 10

// memoryCall runs tool name of the memory for run, of agent j.Agent, with
// its JSON arguments. Its errors are written for the agent.
func (q *Queue) memoryCall(ctx context.Context, j Job, run models.Run, name string, args json.RawMessage) (any, error) {
	var in struct {
		Query    string `json:"query"`
		Scope    string `json:"scope"`
		Ref      string `json:"ref"`
		Fact     string `json:"fact"`
		Topic    string `json:"topic"`
		Replaces string `json:"replaces"`
	}
	if err := mcp.DecodeArgs(args, &in); err != nil {
		return nil, errors.New("the arguments aren't what " + name + " takes: " + err.Error())
	}
	agentID := j.Agent.ID
	switch name {
	case searchMemoryTool.Name:
		var scopes []string
		switch in.Scope {
		case "":
		case models.ScopeCompany, models.ScopeOwn, models.ScopePosts:
			scopes = []string{in.Scope}
		default:
			return nil, fmt.Errorf("%q isn't a scope: say %s, %s or %s, or leave it out.", in.Scope, models.ScopeCompany, models.ScopeOwn, models.ScopePosts)
		}
		if strings.TrimSpace(in.Query) == "" {
			return nil, errors.New("Say what to find.")
		}
		hits, err := q.store.Search(ctx, store.SearchQuery{Text: in.Query, AgentID: agentID, Scopes: scopes, Limit: 8})
		if err != nil {
			return nil, err
		}
		if len(hits) == 0 {
			return "Nothing found. Try other words, fewer of them, or a word's stem.", nil
		}
		var b strings.Builder
		for _, h := range hits {
			fmt.Fprintf(&b, "[%s] %s\n%s\n\n", h.Ref, h.Title, cut(strings.TrimSpace(h.Text), 700))
		}
		return strings.TrimSpace(b.String()), nil

	case readMemoryTool.Name:
		title, text, err := q.store.ReadMemory(ctx, agentID, strings.TrimSpace(strings.Trim(in.Ref, "[]")), maxRead)
		if errors.Is(err, store.ErrNotFound) {
			return nil, fmt.Errorf("There is nothing at %q: give a ref as search_memory gives it, like company:pricing.md, own:%s or %s:12.", in.Ref, models.AgentMemoryFile, models.RefPost)
		}
		if err != nil {
			return nil, err
		}
		return title + "\n\n" + text, nil

	case rememberTool.Name:
		root := run.ID
		if run.ParentID != 0 {
			root = run.ParentID
		}
		return q.store.Remember(ctx, agentID, store.Remembering{
			Fact:     in.Fact,
			Topic:    in.Topic,
			Replaces: in.Replaces,
			Day:      time.Now().Format(time.DateOnly),
			Source:   fmt.Sprintf("[post %d](#/posts/%d)", root, root),
		})
	}
	return nil, fmt.Errorf("there is no tool %q", name)
}
