package runner

// This file is the librarian (see models.Librarian): an agent of the
// office that, once a week, reviews the company memory in a run with
// models.PurposeLibrarian, with tools only that run has. Swarble queues its
// runs (queueLibrarian), tells it what to do (librarianTask), and keeps
// what it suggests for people to accept or decline (librarianCall).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/integrations/mcp"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// librarianTask is what the librarian is asked in run.
func librarianTask(run models.Run) string {
	return "Review the company memory now, as the office's librarian: once a week, Swarble asks you to keep it useful for every agent. " +
		"The memory is in the " + models.MemoryFolder + " folder of your workspace: notes, Markdown files people write, and files people uploaded. " +
		"Agents are told some notes in full and the rest by a line of an index: a note's description, or else its first line, and a file's description. " +
		"Do these, in order:\n\n" +
		"1. Files: give each uploaded file that has no description one, with describe_memory_file: what it is and when an agent should read it, in a line. " +
		"Read the file first, if you can.\n" +
		"2. Notes: read them all. Where two say different things, one is out of date, or they repeat each other, suggest a change with suggest_note " +
		"(the note's whole new text) or suggest_delete. Give a note that has no description one in your suggestion. " +
		"Keep the people's words where you can: change what is wrong, not how they write it.\n" +
		"3. What the agents learned: read_agent_memories gives what each agent keeps in its own memory. What the whole company should know, " +
		"such as a fact about the company, its customers or its tools, a decision, or how people want something done, and the notes don't say yet, " +
		"suggest adding to a note with suggest_note, saying which agent learned it.\n\n" +
		"Suggest only what helps: no suggestion at all is fine. You change no note yourself: the people of the office accept or decline what you suggest. " +
		"Your reply is your report to them: what you described, and what you suggest and why, in short. " +
		"End it with a link to your suggestions: [the suggestions](#/settings/memory/suggestions)."
}

// The librarian's tools.
var (
	describeFileTool = mcp.Tool{
		Name:  "describe_memory_file",
		Title: "Describe a file of the memory",
		Description: "Say what an uploaded file of the company memory is, in a line, for the index agents are told: what it holds and when to read it. " +
			"A file without a description gets it at once; one whose description someone wrote gets yours as a suggestion.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name":        map[string]any{"type": "string", "description": "The file's name, as it is in " + models.MemoryFolder + "/."},
				"description": map[string]any{"type": "string", "description": "What it is, in a line."},
			},
			"required":             []string{"name", "description"},
			"additionalProperties": false,
		},
	}
	suggestNoteTool = mcp.Tool{
		Name:  "suggest_note",
		Title: "Suggest a note",
		Description: "Suggest a note of the company memory as it should be, a new one or one changed: for a person to accept or decline. " +
			"A new suggestion for the same note takes the place of the last one.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name":        map[string]any{"type": "string", "description": "The note's name: lowercase letters, digits and hyphens, then .md, like pricing.md."},
				"content":     map[string]any{"type": "string", "description": "The note's whole text as it should be, in Markdown, without front matter."},
				"description": map[string]any{"type": "string", "description": "What the note is, in a line, for the index. Leave it out to keep its own."},
				"reason":      map[string]any{"type": "string", "description": "Why, for the person deciding: what was wrong or missing, and where you found it."},
			},
			"required":             []string{"name", "content", "reason"},
			"additionalProperties": false,
		},
	}
	suggestDeleteTool = mcp.Tool{
		Name:        "suggest_delete",
		Title:       "Suggest deleting a note",
		Description: "Suggest deleting a note of the company memory that is no longer true, or that another says all of: for a person to accept or decline.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name":   map[string]any{"type": "string", "description": "The note's name, like old-prices.md."},
				"reason": map[string]any{"type": "string", "description": "Why, for the person deciding."},
			},
			"required":             []string{"name", "reason"},
			"additionalProperties": false,
		},
	}
	readAgentMemoriesTool = mcp.Tool{
		Name:        "read_agent_memories",
		Title:       "Read the agents' memories",
		Description: "Read what each agent of the office keeps in its own memory: its " + models.AgentMemoryFile + " and its topic files.",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
	}
	librarianTools = []mcp.Tool{describeFileTool, suggestNoteTool, suggestDeleteTool, readAgentMemoriesTool}
)

// maxAgentMemoriesRead is how much of each agent's memory, and of all of
// them, read_agent_memories gives, in bytes.
const (
	maxAgentMemoryRead    = 8 << 10
	maxAgentMemoriesTotal = 64 << 10
)

// librarianCall runs the librarian's tool name in run, with its JSON
// arguments. Its errors are written for the agent; what it keeps for
// people, in the language of ctx (see i18n.Language).
func (q *Queue) librarianCall(ctx context.Context, run models.Run, name string, args json.RawMessage) (any, error) {
	var in struct {
		Name        string `json:"name"`
		Content     string `json:"content"`
		Description string `json:"description"`
		Reason      string `json:"reason"`
	}
	if err := mcp.DecodeArgs(args, &in); err != nil {
		return nil, errors.New("the arguments aren't what " + name + " takes: " + err.Error())
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.Join(strings.Fields(in.Description), " ")
	switch name {
	case describeFileTool.Name:
		if in.Description == "" || len(in.Description) > models.MaxDescription {
			return nil, fmt.Errorf("Write the description in a line, of at most %d characters.", models.MaxDescription)
		}
		files, err := q.store.Memory(ctx)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if f.Name != in.Name || f.Note {
				continue
			}
			if f.Description == "" || f.DescribedBy == models.DescribedByLibrarian {
				if _, err := q.store.DescribeMemoryFile(ctx, f.Name, in.Description, models.DescribedByLibrarian); err != nil {
					return nil, err
				}
				return "Described " + f.Name + ".", nil
			}
			if _, err := q.store.AddSuggestion(ctx, models.Suggestion{RunID: run.ID, Name: f.Name, Kind: models.SuggestDescribe,
				Description: in.Description, Reason: i18n.Sprintf(i18n.Language(ctx), "Someone described it already: %s", f.Description)}); err != nil {
				return nil, err
			}
			return "Someone wrote " + f.Name + "'s description, so yours is a suggestion for them.", nil
		}
		return nil, fmt.Errorf("There is no uploaded file %q in the memory: name one as it is in %s/ (a note's description goes in suggest_note).", in.Name, models.MemoryFolder)

	case suggestNoteTool.Name, suggestDeleteTool.Name:
		if !models.ValidNoteName(in.Name) {
			return nil, errors.New("A note's name is lowercase letters, digits and hyphens, then .md, like pricing.md.")
		}
		if strings.TrimSpace(in.Reason) == "" {
			return nil, errors.New("Say why, for the person deciding.")
		}
		g := models.Suggestion{RunID: run.ID, Name: in.Name, Kind: models.SuggestNote, Content: strings.TrimSpace(in.Content),
			Description: in.Description, Reason: strings.TrimSpace(in.Reason)}
		if name == suggestDeleteTool.Name {
			if _, err := q.store.MemoryNote(ctx, in.Name); err != nil {
				return nil, fmt.Errorf("There is no note %q to delete.", in.Name)
			}
			g.Kind, g.Content, g.Description = models.SuggestDelete, "", ""
		} else if g.Content == "" || len(g.Content) > models.MaxNote {
			return nil, errors.New("Write the note's whole text, at most 64 KB.")
		}
		if old, err := q.store.MemoryNote(ctx, in.Name); err == nil {
			g.Current = old.Content
		}
		if _, err := q.store.AddSuggestion(ctx, g); err != nil {
			return nil, err
		}
		return "Suggested. A person of the office accepts or declines it.", nil

	case readAgentMemoriesTool.Name:
		agents, err := q.store.Agents(ctx)
		if err != nil {
			return nil, err
		}
		var b strings.Builder
		for _, a := range agents {
			m, err := q.store.AgentMemory(ctx, a.ID)
			if err != nil || (strings.TrimSpace(m.Content) == "" && len(m.Topics) == 0) {
				continue
			}
			var one strings.Builder
			fmt.Fprintf(&one, "# %s (%s)\n\n%s\n", a.Name, a.ID, strings.TrimSpace(m.Content))
			for _, t := range m.Topics {
				if topic, err := q.store.AgentTopic(ctx, a.ID, t.Name); err == nil {
					fmt.Fprintf(&one, "\n## %s/%s\n\n%s\n", models.AgentTopicsFolder, t.Name, strings.TrimSpace(topic.Content))
				}
			}
			b.WriteString(cut(one.String(), maxAgentMemoryRead) + "\n")
			if b.Len() > maxAgentMemoriesTotal {
				b.WriteString("(The other agents' memories don't fit here.)")
				break
			}
		}
		if b.Len() == 0 {
			return "No agent keeps a memory of its own yet.", nil
		}
		return b.String(), nil
	}
	return nil, fmt.Errorf("there is no tool %q", name)
}

// queueLibrarian queues the librarian's review if it is due, and sets when
// the next one is.
func (q *Queue) queueLibrarian(ctx context.Context) {
	l, err := q.store.Librarian(ctx)
	if err != nil || !l.On || l.AgentID == "" || l.NextAt == 0 || time.Now().UnixMilli() < l.NextAt {
		return
	}
	l.NextAt = time.Now().UnixMilli() + models.LibrarianEvery
	if _, err := q.store.SaveLibrarian(ctx, l); err != nil {
		slog.Error("save the librarian", "err", err)
		return
	}
	if _, err := q.ReviewMemory(ctx, l.UserID); err != nil {
		slog.Info("the librarian's review skipped", "why", err)
	}
}

// ReviewMemory queues a review of the memory by the librarian now, for
// user userID, and returns its run. A review that still goes isn't queued
// again. Its errors, and the post the run starts, are written for people,
// the post in the language of ctx (see i18n.Language).
func (q *Queue) ReviewMemory(ctx context.Context, userID int64) (models.Run, error) {
	l, err := q.store.Librarian(ctx)
	if err != nil {
		return models.Run{}, err
	}
	if l.AgentID == "" {
		return models.Run{}, i18n.Errorf("Pick the agent that does the librarian's work first.")
	}
	agent, err := q.store.Agent(ctx, l.AgentID)
	if errors.Is(err, store.ErrNotFound) {
		return models.Run{}, i18n.Errorf("The librarian's agent isn't there anymore: pick another.")
	}
	if err != nil {
		return models.Run{}, err
	}
	if l.LastRunID != 0 {
		if last, err := q.store.Run(ctx, l.LastRunID); err == nil && last.Active() {
			return models.Run{}, i18n.Errorf("The librarian's last review still goes.")
		}
	}
	if _, used, err := q.budgetLeft(ctx, agent); err != nil {
		return models.Run{}, err
	} else if used != nil {
		return models.Run{}, used
	}
	// The post's words are the people's: the librarian is told librarianTask.
	prompt := i18n.Sprintf(i18n.Language(ctx), "Review the company memory, as its librarian.")
	run, err := q.store.CreateRun(ctx, models.Run{AgentID: agent.ID, UserID: userID, Prompt: prompt, Purpose: models.PurposeLibrarian})
	if err != nil {
		return models.Run{}, err
	}
	l.LastRunID = run.ID
	if _, err := q.store.SaveLibrarian(ctx, l); err != nil {
		return models.Run{}, err
	}
	q.Wake()
	return run, nil
}
