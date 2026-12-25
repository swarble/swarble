package models

import (
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MemoryFile is a file of the company memory: what every agent knows about
// the company. A note is one that people write in Swarble, a Markdown file
// with a name like about-us.md; agents are told the notes before they work,
// in full or by a line of the memory's index, as the budget allows (see
// MemoryBudget). The other files are ones people uploaded, like a price list
// or a brand guide: agents read them when a task needs them.
//
// The memory's format is a contract that only grows (see
// docs/memory-format.md): a note is Markdown, with front matter that may have
// these fields, and any other field Swarble doesn't know stays as it is.
//
//	---
//	description: Our prices, plan by plan   # a line for the index; the note's first line if none
//	always: true                            # true: always in full; false: only in the index; none: as it fits
//	---
type MemoryFile struct {
	Name    string `json:"name"`              // its file's name, e.g. "about-us.md" or "Price list 2027.pdf"
	Note    bool   `json:"note"`              // it is a note, which people edit in Swarble
	Content string `json:"content,omitempty"` // a note's text, after its front matter, when one note is asked for
	Preview string `json:"preview,omitempty"` // how a note starts, where the files are listed
	// Description is a line saying what it is, for the index agents are
	// told: a note's front matter's, an uploaded file's as people or the
	// librarian wrote it; "" if it has none.
	Description string `json:"description,omitempty"`
	// DescribedBy says who wrote an uploaded file's description:
	// DescribedByLibrarian, or "" for a person.
	DescribedBy string `json:"described_by,omitempty"`
	// Always is a note's "always": true to tell agents it in full in every
	// task, false to give them only its line of the index, nil for "as it
	// fits" (see MemoryBudget).
	Always    *bool `json:"always,omitempty"`
	Size      int64 `json:"size"`       // in bytes
	UpdatedAt int64 `json:"updated_at"` // Unix milliseconds
}

// DescribedByLibrarian marks what the librarian wrote (see Librarian).
const DescribedByLibrarian = "librarian"

// MaxDescription is the longest description of a memory file, in bytes.
const MaxDescription = 300

const (
	// MaxNote is the largest note Swarble saves, in bytes.
	MaxNote = 64 << 10

	// MaxUpload is the most one request uploads, in bytes, all its files
	// together.
	MaxUpload = 100 << 20

	// MaxFileName is the longest name of an uploaded file, in bytes.
	MaxFileName = 120

	// MemoryFolder is the folder of an agent's workspace where each of its
	// runs finds a copy of the company memory.
	MemoryFolder = ".memory"
)

// ValidNoteName reports whether name can name a note: a folder name (see
// ValidFolderName) and ".md", like "about-us.md".
func ValidNoteName(name string) bool {
	base, ok := strings.CutSuffix(name, ".md")
	return ok && ValidFolderName(base)
}

// ValidFileName reports whether name can name an uploaded file: one name,
// without folders, not hidden, and without characters file systems refuse.
func ValidFileName(name string) bool {
	if name == "" || len(name) > MaxFileName || !utf8.ValidString(name) ||
		strings.HasPrefix(name, ".") || strings.TrimSpace(name) != name {
		return false
	}
	return !strings.ContainsFunc(name, func(r rune) bool { return r == '/' || r == '\\' || unicode.IsControl(r) })
}

// CleanFileName turns the name of a file someone uploads into a name
// ValidFileName takes: without the folders a browser may send, leading dots
// or control characters, and cut to MaxFileName, keeping its extension.
func CleanFileName(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(name, ""))
	name = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(name), "."))
	if len(name) > MaxFileName {
		ext := path.Ext(name)
		if len(ext) > 16 {
			ext = ""
		}
		base := name[:MaxFileName-len(ext)]
		for !utf8.ValidString(base) {
			base = base[:len(base)-1] // a character cut in two
		}
		name = strings.TrimSpace(base) + ext
	}
	if name == "" {
		return "file"
	}
	return name
}

// AgentMemory is an agent's memory (see AgentMemoryFile): what it learned in
// its runs that helps it later, which it writes itself and people correct.
// MEMORY.md is its index, which it is told before every run, up to Told
// bytes; what more it keeps is in its topic files (AgentTopicsFolder),
// which it reads when a task needs them.
type AgentMemory struct {
	AgentID   string `json:"agent_id"`
	Content   string `json:"content"`
	Size      int64  `json:"size"`       // in bytes
	UpdatedAt int64  `json:"updated_at"` // Unix milliseconds; 0 if it has none yet
	// Told is how much of MEMORY.md the agent is told before a run, in
	// bytes (see MemoryBudget.Agent).
	Told   int          `json:"told"`
	Topics []MemoryFile `json:"topics"` // its topic files, by name, without their text
}

// MaxAgentMemorySaved is the largest memory people save, in bytes: twice
// what an agent used to be told, so that it has room to tidy it.
const MaxAgentMemorySaved = 2 * MaxAgentMemory

// AgentTopicsFolder is the folder of an agent's workspace where it keeps
// its topic files: Markdown files with names like customers.md, which its
// MEMORY.md points to. ArchiveTopic is the one where the lines it no longer
// holds true go, with the day they went (see the remember tool).
const (
	AgentTopicsFolder = "memory-topics"
	ArchiveTopic      = "archive.md"
)

// MemoryBudget is how much of the memory an agent is told before a run, in
// bytes, besides the company's rules, which it is always told in full:
//
//   - Company: the company memory's notes in full ("always" ones first, then
//     those that fit, in name order), and an index of the rest, a line each;
//   - Agent: its own MEMORY.md;
//   - Found: what Swarble found in the memory for the task, before the run.
//
// The parts don't lend each other room, but for Found, which gets what
// Company leaves: what an agent is told of the company memory stays the
// same from run to run while the memory doesn't change, which keeps the
// start of its prompt the same, as the AI providers' caches reuse it.
type MemoryBudget struct {
	Window  int `json:"window"`  // the model's context window, in tokens, it is for
	Total   int `json:"total"`   // all of it
	Company int `json:"company"` // the company memory's notes and index
	Agent   int `json:"agent"`   // the agent's MEMORY.md
	Found   int `json:"found"`   // what was found for the task, at least
}

// The memory budget: at most MaxMemoryBudget bytes, and at most
// MemoryBudgetShare percent of the model's context window, a token counted
// as BytesPerToken bytes (fewer than English takes, so that Turkish and
// other languages fit too).
const (
	MaxMemoryBudget   = 12 << 10
	MemoryBudgetShare = 5
	BytesPerToken     = 3
)

// BudgetFor returns the memory budget of a model with a context window of
// window tokens: half of it for the company memory, a quarter for the
// agent's own memory, and a quarter for what was found for the task.
func BudgetFor(window int) MemoryBudget {
	total := min(MaxMemoryBudget, window*MemoryBudgetShare/100*BytesPerToken)
	total = max(total, 1<<10) // a tiny window still gets a line or two
	return MemoryBudget{Window: window, Total: total, Company: total / 2, Agent: total / 4, Found: total - total/2 - total/4}
}

// MemoryPlan is what of the company memory an agent with a context window
// of Budget.Window tokens is told before a run, as its budget allows: the
// notes told in full, the notes and files told by a line of the index, and
// how many were left out of the index for room.
type MemoryPlan struct {
	Budget MemoryBudget `json:"budget"`
	Used   int          `json:"used"`  // the bytes it takes of Budget.Company
	Full   []string     `json:"full"`  // the notes told in full, by name
	Index  []string     `json:"index"` // the notes and files told by a line of the index, by name
	More   int          `json:"more"`  // the notes and files left out of the index for room
}

// MemoryHit is what a search of the memory found: a piece of a note, of an
// uploaded file, of an agent's own memory, or of a post.
type MemoryHit struct {
	// Ref names where it is found, for read_memory: "company:<file>",
	// "own:<path in the workspace>" or "post:<first run's ID>".
	Ref   string `json:"ref"`
	Scope string `json:"scope"` // one of the Scope constants
	Title string `json:"title"` // the note, file or post, and the heading it is under
	Text  string `json:"text"`  // the piece, as it is written
}

// The scopes of the memory a search looks in: the company memory, the
// agent's own memory, and the office's posts. A ref starts with the scope it
// is in ("company:about-us.md", "own:MEMORY.md"), but for a post's, which
// starts with RefPost ("post:12").
const (
	ScopeCompany = "company"
	ScopeOwn     = "own"
	ScopePosts   = "posts"
	RefPost      = "post"
)

// NoteVersion is a version of a note of the company memory, as it was
// saved: its whole file, front matter and all. Swarble keeps the last
// MaxNoteVersions of each.
type NoteVersion struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Content   string `json:"content,omitempty"` // the whole file, when one version is asked for
	Size      int    `json:"size"`
	SavedBy   string `json:"saved_by"`   // who saved it: a person's name, or the librarian with whoever accepted its suggestion, in the company's language
	CreatedAt int64  `json:"created_at"` // Unix milliseconds
}

// MaxNoteVersions is how many versions of each note Swarble keeps.
const MaxNoteVersions = 50
