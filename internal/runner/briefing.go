package runner

// This file decides what an agent is told of the memory before a run, in
// its memory budget (see models.MemoryBudget): of the company memory, the
// notes in full and an index of the rest; of its own memory, its MEMORY.md
// and the names of its topic files; and what Swarble found in the memory
// for the task. systemPrompt writes it.
//
// Nothing here depends on a provider: the budget is in bytes, from the
// model's context window, and what the agent is told of the company memory
// stays the same from run to run while the memory doesn't change, so that
// any provider's cache of the start of a prompt reuses it.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// memoryBriefing is what an agent is told of the memory before a run.
type memoryBriefing struct {
	budget models.MemoryBudget

	// The company memory: the notes told in full, and the lines of the
	// index of the rest, with how many lines were left out for room.
	full  []models.MemoryFile
	index []string
	more  int

	// The agent's own memory: its MEMORY.md, cut to its budget, whether it
	// was cut, and its topic files.
	agent    string
	agentCut bool
	topics   []string

	// What Swarble found in the memory for the task.
	found []models.MemoryHit
}

// fullNoteSize is the room note n takes told in full: its heading and its
// text.
func fullNoteSize(n models.MemoryFile) int {
	return len("## "+n.Name+"\n\n") + len(strings.TrimSpace(n.Content)) + 2
}

// indexLine is the line of the company memory's index for f: its name, and
// what it is.
func indexLine(f models.MemoryFile) string {
	about := f.Description
	if about == "" && f.Note {
		about = firstLine(f.Content)
	}
	if about == "" {
		return "- " + f.Name
	}
	return "- " + f.Name + ": " + cutLine(about, 160)
}

// firstLine returns the first line of text with words in it, without the
// marks of a Markdown heading or list.
func firstLine(text string) string {
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#->*"))
		if line != "" {
			return line
		}
	}
	return ""
}

// cutLine shortens s to at most n bytes, where a character ends, with "…".
func cutLine(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return strings.TrimSpace(s[:n]) + "…"
}

// planCompany decides what of the company memory an agent is told in room
// bytes: the notes whose "always" is true in full, by name, as long as they
// fit; then of the others ("as it fits"), as many as fit in full by name,
// while the index of the rest still fits too; and an index of what isn't
// told in full: the notes, then the files. Of an index that doesn't fit,
// the lines that do are kept, and more says how many were left out.
func planCompany(notes, files []models.MemoryFile, room int) (full []models.MemoryFile, index []string, more int) {
	byName := func(a, b models.MemoryFile) int { return strings.Compare(a.Name, b.Name) }
	notes = slices.SortedFunc(slices.Values(notes), byName)
	files = slices.SortedFunc(slices.Values(files), byName)

	used := 0
	inFull := map[string]bool{}
	for _, n := range notes {
		if n.Always != nil && *n.Always && used+fullNoteSize(n) <= room {
			inFull[n.Name] = true
			used += fullNoteSize(n)
		}
	}
	// The index of all that isn't in full yet.
	indexSize := 0
	for _, n := range notes {
		if !inFull[n.Name] {
			indexSize += len(indexLine(n)) + 1
		}
	}
	for _, f := range files {
		indexSize += len(indexLine(f)) + 1
	}
	// A note in full takes its room, and gives its index line back.
	for _, n := range notes {
		if n.Always != nil || inFull[n.Name] {
			continue
		}
		line := len(indexLine(n)) + 1
		if used+fullNoteSize(n)+indexSize-line <= room {
			inFull[n.Name] = true
			used += fullNoteSize(n)
			indexSize -= line
		}
	}
	for _, n := range notes {
		if inFull[n.Name] {
			full = append(full, n)
		}
	}
	var lines []string
	for _, n := range notes {
		if !inFull[n.Name] {
			lines = append(lines, indexLine(n))
		}
	}
	for _, f := range files {
		lines = append(lines, indexLine(f))
	}
	if used+indexSize <= room {
		return full, lines, 0
	}
	// The lines that fit, in order; a long one that doesn't is left out,
	// and the agent told how many were.
	left := room - used - len("- and 9999 more, in .memory/\n")
	for _, l := range lines {
		if len(l)+1 <= left {
			index = append(index, l)
			left -= len(l) + 1
		} else {
			more++
		}
	}
	return full, index, more
}

// PlanMemory returns what of the company memory in st an agent with a
// context window of window tokens is told before a run, as people see it in
// the settings.
func PlanMemory(ctx context.Context, st *store.Store, window int) (models.MemoryPlan, error) {
	notes, files, err := st.MemoryForAgents(ctx)
	if err != nil {
		return models.MemoryPlan{}, err
	}
	budget := models.BudgetFor(window)
	full, index, more := planCompany(notes, files, budget.Company)
	plan := models.MemoryPlan{Budget: budget, Used: companySize(full, index), Full: []string{}, Index: []string{}, More: more}
	for _, n := range full {
		plan.Full = append(plan.Full, n.Name)
	}
	names := map[string]string{} // by their line of the index
	for _, f := range append(notes, files...) {
		names[indexLine(f)] = f.Name
	}
	for _, line := range index {
		plan.Index = append(plan.Index, names[line])
	}
	return plan, nil
}

// companySize is the room what planCompany planned takes.
func companySize(full []models.MemoryFile, index []string) int {
	n := 0
	for _, f := range full {
		n += fullNoteSize(f)
	}
	for _, l := range index {
		n += len(l) + 1
	}
	return n
}

// planAgent cuts an agent's MEMORY.md to room bytes, where a line ends if
// it can, and reports whether it was cut.
func planAgent(memory string, room int) (string, bool) {
	memory = strings.TrimSpace(memory)
	if len(memory) <= room {
		return memory, false
	}
	cut := memory[:room]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	if nl := strings.LastIndexByte(cut, '\n'); nl > room/2 {
		cut = cut[:nl]
	}
	return strings.TrimSpace(cut), true
}

// planFound keeps of what was found for the task what fits in room bytes,
// the best first, but for what the agent is told anyway: the notes it is
// told in full, and its MEMORY.md, unless it is cut.
func planFound(hits []models.MemoryHit, full []models.MemoryFile, agentCut bool, room int) []models.MemoryHit {
	var keep []models.MemoryHit
	for _, h := range hits {
		if slices.ContainsFunc(full, func(f models.MemoryFile) bool { return h.Ref == models.ScopeCompany+":"+f.Name }) ||
			(h.Ref == models.ScopeOwn+":"+models.AgentMemoryFile && !agentCut) {
			continue
		}
		size := len(h.Title) + len(h.Ref) + len(h.Text) + 16
		if size > room {
			if room < 400 {
				break
			}
			h.Text = cutLine(h.Text, room-len(h.Title)-len(h.Ref)-16)
			size = room
		}
		keep = append(keep, h)
		room -= size
	}
	return keep
}

// planMemory decides what an agent with memory budget budget is told of
// the memory: of the company's notes and files, of its own MEMORY.md and
// topic files, and of what was found for its task.
func planMemory(budget models.MemoryBudget, notes, files []models.MemoryFile, own models.AgentMemory, found []models.MemoryHit) memoryBriefing {
	m := memoryBriefing{budget: budget}
	m.full, m.index, m.more = planCompany(notes, files, budget.Company)
	m.agent, m.agentCut = planAgent(own.Content, budget.Agent)
	for _, t := range own.Topics {
		m.topics = append(m.topics, models.AgentTopicsFolder+"/"+t.Name)
	}
	// What was found gets its own room, and what the company memory left.
	room := budget.Found + max(0, budget.Company-companySize(m.full, m.index))
	m.found = planFound(found, m.full, m.agentCut, room)
	return m
}

// writeCompanyMemory tells an agent of the company memory, as m says:
// the notes it is told in full, and the index of the rest. tools says
// whether it can search the memory.
func writeCompanyMemory(w *strings.Builder, m memoryBriefing, tools bool) {
	if len(m.full) == 0 && len(m.index) == 0 && m.more == 0 {
		return
	}
	w.WriteString("\n\n# Company memory\n\nWhat the people of the company keep for every agent to know. " +
		"A copy of all of it is in the " + models.MemoryFolder + " folder of your workspace; changing the copy changes nothing.")
	for _, n := range m.full {
		w.WriteString("\n\n## " + n.Name + "\n\n" + strings.TrimSpace(n.Content))
	}
	if len(m.index) == 0 && m.more == 0 {
		return
	}
	if len(m.full) > 0 {
		w.WriteString("\n\nIts other notes and files, which you aren't told here")
	} else {
		w.WriteString("\n\nIts notes and files")
	}
	w.WriteString(", a line each: read one in " + models.MemoryFolder + "/ when your task needs it")
	if tools {
		w.WriteString(", or find what you need in them with search_memory")
	}
	w.WriteString(".\n" + strings.Join(m.index, "\n"))
	if m.more > 0 {
		fmt.Fprintf(w, "\n- and %d more, in %s/", m.more, models.MemoryFolder)
	}
}

// writeOwnMemory tells agent a of its own memory, as m says, and how to
// keep it: with the remember tool if tools, or else by writing its files,
// if it can write files. An agent that can do neither keeps none.
func writeOwnMemory(w *strings.Builder, a models.Agent, m memoryBriefing, tools bool) {
	write := slices.Contains(a.Tools, "write")
	if !tools && !write {
		return
	}
	kb := max(1, m.budget.Agent/1024)
	w.WriteString("\n\n# Your memory\n\nYou keep a memory of your own, which only you see: " + models.AgentMemoryFile +
		" in your workspace, a short index of what you learned that helps you in later work, and topic files in " +
		models.AgentTopicsFolder + "/ with the details, which " + models.AgentMemoryFile + " points to. " +
		"What is worth keeping: what someone prefers or asked you to always do, a fact about the company, its people or its tools, " +
		"a decision that was made, where to find something, or a mistake not to make again; above all when someone corrected you, " +
		"or said how they want something done. Leave out what only this task needs, and secrets. ")
	if tools {
		w.WriteString("Save each with remember as soon as you learn it: a short line, under a topic when it is one of many on one subject. " +
			"When it makes a line you remembered no longer true, say which with replaces.")
	} else {
		fmt.Fprintf(w, "Before your last message, look back on this task: if it taught you something worth keeping, "+
			"write it there, a short line each under headings of your own, and change or remove what is no longer true. "+
			"Keep %s under %d KB: put the details in topic files.", models.AgentMemoryFile, kb)
	}
	if m.agent == "" {
		w.WriteString(" It is empty so far.")
	} else {
		w.WriteString(" " + models.AgentMemoryFile + " says now:\n\n" + m.agent)
		if m.agentCut {
			fmt.Fprintf(w, "\n\n(It goes on: it is longer than the %d KB you are told of it.", kb)
			if write {
				w.WriteString(" Before your last message, tidy it: move the details into topic files in " + models.AgentTopicsFolder +
					"/, and keep " + models.AgentMemoryFile + " a short index of them.")
			}
			w.WriteString(")")
		}
	}
	if len(m.topics) > 0 {
		w.WriteString("\n\nYour topic files, to read when a task needs them: " + strings.Join(m.topics, ", ") + ".")
	}
}

// writeFound tells an agent what Swarble found in the memory for its task,
// as m says. tools says whether it can read the rest with read_memory.
func writeFound(w *strings.Builder, m memoryBriefing, tools bool) {
	if len(m.found) == 0 {
		return
	}
	w.WriteString("\n\n# Found for this task\n\nBefore you started, Swarble searched the memory for what this task may need. " +
		"It found this, which may or may not help")
	if tools {
		w.WriteString("; read_memory reads all of one, by the name in brackets")
	}
	w.WriteString(":")
	for _, h := range m.found {
		w.WriteString("\n\n## " + h.Title + " (" + h.Ref + ")\n\n" + strings.TrimSpace(h.Text))
	}
}
