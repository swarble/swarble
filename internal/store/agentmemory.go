package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/swarble/swarble/internal/models"
)

// An agent's memory is files of its workspace, which the agent changes as
// it works, and people correct here: models.AgentMemoryFile, its index,
// which it is told before every run, and its topic files, in
// models.AgentTopicsFolder, which it reads when a task needs them.

// AgentMemory returns agent agentID's memory: empty, and changed at 0, if it
// has none yet; with the names of its topic files.
func (s *Store) AgentMemory(ctx context.Context, agentID string) (models.AgentMemory, error) {
	m := models.AgentMemory{AgentID: agentID, Topics: []models.MemoryFile{}}
	if a, err := s.Agent(ctx, agentID); err == nil {
		m.Told = models.BudgetFor(a.Window()).Agent
	}
	if _, err := s.existingAgentFolder(agentID); err != nil {
		return m, err
	}
	root, err := os.OpenRoot(s.workspace(agentID))
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	defer root.Close()
	m.Topics = agentTopics(root)
	f, err := root.Open(models.AgentMemoryFile)
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return m, err
	}
	data, err := io.ReadAll(io.LimitReader(f, models.MaxAgentMemorySaved*4))
	if err != nil {
		return m, err
	}
	m.Content, m.Size, m.UpdatedAt = strings.ToValidUTF8(string(data), ""), info.Size(), info.ModTime().UnixMilli()
	return m, nil
}

// SaveAgentMemory saves content as agent agentID's memory. Empty content
// clears it: the agent starts again with nothing.
func (s *Store) SaveAgentMemory(ctx context.Context, agentID, content string) (models.AgentMemory, error) {
	if _, err := s.existingAgentFolder(agentID); err != nil {
		return models.AgentMemory{}, err
	}
	if err := s.makeWorkspace(agentID); err != nil {
		return models.AgentMemory{}, err
	}
	root, err := os.OpenRoot(s.workspace(agentID))
	if err != nil {
		return models.AgentMemory{}, err
	}
	defer root.Close()
	if err := writeMemoryFile(root, models.AgentMemoryFile, content); err != nil {
		return models.AgentMemory{}, err
	}
	return s.AgentMemory(ctx, agentID)
}

// writeMemoryFile writes content as file p of an agent's workspace, root;
// empty content deletes it. It is written beside it, then put in its place:
// a run reading it never reads it half written. The agents' group may
// change it, as the agent does.
func writeMemoryFile(root *os.Root, p, content string) error {
	content = strings.TrimSpace(content)
	if content == "" {
		if err := root.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if dir := path.Dir(p); dir != "." {
		if err := root.Mkdir(dir, 0o770); err == nil {
			root.Chmod(dir, 0o770|os.ModeSetgid)
		} else if !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	tmp := path.Join(path.Dir(p), ".swarble-memory.tmp")
	root.Remove(tmp)
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o660)
	if err != nil {
		return err
	}
	_, err = f.WriteString(content + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = root.Chmod(tmp, 0o660)
	}
	if err == nil {
		err = root.Rename(tmp, p)
	}
	if err != nil {
		root.Remove(tmp)
	}
	return err
}

// agentTopics returns the topic files of an agent's workspace, root, by
// name, without their text.
func agentTopics(root *os.Root) []models.MemoryFile {
	topics := []models.MemoryFile{}
	d, err := root.Open(models.AgentTopicsFolder)
	if err != nil {
		return topics
	}
	entries, _ := d.ReadDir(-1)
	d.Close()
	for _, e := range entries {
		if !e.Type().IsRegular() || !models.ValidNoteName(e.Name()) {
			continue
		}
		if info, err := e.Info(); err == nil {
			topics = append(topics, models.MemoryFile{Name: e.Name(), Note: true, Size: info.Size(), UpdatedAt: info.ModTime().UnixMilli()})
		}
	}
	slices.SortFunc(topics, func(a, b models.MemoryFile) int { return strings.Compare(a.Name, b.Name) })
	return topics
}

// openAgentWorkspace opens the workspace of agent agentID, making it if it
// is new. The caller closes it.
func (s *Store) openAgentWorkspace(agentID string) (*os.Root, error) {
	if _, err := s.existingAgentFolder(agentID); err != nil {
		return nil, err
	}
	if err := s.makeWorkspace(agentID); err != nil {
		return nil, err
	}
	return os.OpenRoot(s.workspace(agentID))
}

// AgentTopic returns topic file name of agent agentID's memory, with its
// text.
func (s *Store) AgentTopic(ctx context.Context, agentID, name string) (models.MemoryFile, error) {
	if !models.ValidNoteName(name) {
		return models.MemoryFile{}, ErrNotFound
	}
	root, err := s.openAgentWorkspace(agentID)
	if err != nil {
		return models.MemoryFile{}, err
	}
	defer root.Close()
	p := path.Join(models.AgentTopicsFolder, name)
	data, err := readRootFile(root, p, models.MaxNote)
	if err != nil {
		return models.MemoryFile{}, err
	}
	info, err := root.Stat(p)
	if err != nil {
		return models.MemoryFile{}, notExist(err)
	}
	return models.MemoryFile{Name: name, Note: true, Content: string(data), Size: info.Size(), UpdatedAt: info.ModTime().UnixMilli()}, nil
}

// SaveAgentTopic saves content as topic file name of agent agentID's
// memory; empty content deletes it.
func (s *Store) SaveAgentTopic(ctx context.Context, agentID, name, content string) (models.MemoryFile, error) {
	if !models.ValidNoteName(name) {
		return models.MemoryFile{}, ErrNotFound
	}
	root, err := s.openAgentWorkspace(agentID)
	if err != nil {
		return models.MemoryFile{}, err
	}
	defer root.Close()
	if err := writeMemoryFile(root, path.Join(models.AgentTopicsFolder, name), content); err != nil {
		return models.MemoryFile{}, err
	}
	if strings.TrimSpace(content) == "" {
		return models.MemoryFile{Name: name, Note: true}, nil
	}
	return s.AgentTopic(ctx, agentID, name)
}

// Remembering is what an agent asks to remember (see Remember).
type Remembering struct {
	Fact  string // what to remember, in a line
	Topic string // the topic file it goes in, by name, like customers.md; "" for MEMORY.md
	// Replaces is a line, or a part of one, of the same file that the fact
	// makes no longer true: it goes to the archive topic.
	Replaces string
	Source   string // where it comes from, in Markdown, like a link to its post
	Day      string // the day, as 2026-12-23
}

// Remember writes what agent agentID asks to remember in its memory: a
// line in MEMORY.md, or in a topic file, which MEMORY.md then points to;
// what it replaces goes to the archive topic, with the day it went. It
// returns where the fact went, for the agent. Its errors are written for
// the agent.
func (s *Store) Remember(ctx context.Context, agentID string, r Remembering) (string, error) {
	fact := strings.Join(strings.Fields(r.Fact), " ")
	switch {
	case fact == "":
		return "", errors.New("Write what to remember.")
	case len(fact) > maxFact:
		return "", fmt.Errorf("That is too long for a line of memory: keep it under %d characters, or write the details in a topic file.", maxFact)
	}
	topic := strings.TrimSpace(r.Topic)
	if topic != "" {
		topic = topicName(topic)
		if topic == "" || topic == models.ArchiveTopic {
			return "", errors.New("A topic is a short name, like customers or tools.")
		}
	}
	root, err := s.openAgentWorkspace(agentID)
	if err != nil {
		return "", err
	}
	defer root.Close()
	file := models.AgentMemoryFile
	if topic != "" {
		file = path.Join(models.AgentTopicsFolder, topic)
	}
	old, err := readRootFile(root, file, models.MaxNote*2)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return "", err
	}
	text := strings.TrimSpace(string(old))
	if text == "" && topic != "" {
		text = "# " + strings.TrimSuffix(topic, ".md")
	}
	line := "- " + fact
	if src := strings.TrimSpace(strings.Join([]string{r.Day, r.Source}, ", ")); strings.Trim(src, ", ") != "" {
		line += " (" + strings.Trim(src, ", ") + ")"
	}
	if gone := strings.TrimSpace(r.Replaces); gone != "" {
		lines := strings.Split(text, "\n")
		i := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, gone) })
		if i < 0 {
			return "", fmt.Errorf("No line of %s has %q: say a part of the line it replaces as it is written, or leave replaces out.", file, gone)
		}
		archived := strings.TrimSpace(lines[i]) + " (no longer true from " + r.Day + ")"
		lines = append(lines[:i], lines[i+1:]...)
		text = strings.TrimSpace(strings.Join(lines, "\n"))
		archive := path.Join(models.AgentTopicsFolder, models.ArchiveTopic)
		had, err := readRootFile(root, archive, models.MaxNote*2)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return "", err
		}
		at := strings.TrimSpace(string(had))
		if at == "" {
			at = "# Archive\n\nWhat I remembered that is no longer true."
		}
		if err := writeMemoryFile(root, archive, at+"\n"+archived); err != nil {
			return "", err
		}
	}
	if text == "" {
		text = line
	} else {
		text += "\n" + line
	}
	if err := writeMemoryFile(root, file, text); err != nil {
		return "", err
	}
	if topic == "" {
		return "Remembered, in " + models.AgentMemoryFile + ".", nil
	}
	// MEMORY.md points to the topic file, for the agent to read it.
	index, err := readRootFile(root, models.AgentMemoryFile, models.MaxNote*2)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return "", err
	}
	if !strings.Contains(string(index), file) {
		it := strings.TrimSpace(string(index))
		pointer := "- " + file + ": " + cutText(fact, 80)
		if it == "" {
			it = pointer
		} else {
			it += "\n" + pointer
		}
		if err := writeMemoryFile(root, models.AgentMemoryFile, it); err != nil {
			return "", err
		}
		return "Remembered, in " + file + ", which " + models.AgentMemoryFile + " now points to.", nil
	}
	return "Remembered, in " + file + ".", nil
}

// maxFact is the longest line an agent remembers at once, in bytes.
const maxFact = 1000

// topicName turns what an agent calls a topic into a topic file's name:
// "Customers" into customers.md; "" if nothing is left of it.
func topicName(s string) string {
	s = strings.TrimSuffix(strings.ToLower(normalize(strings.TrimSpace(s))), ".md")
	var b strings.Builder
	dash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	name := strings.Trim(b.String(), "-")
	if len(name) > models.MaxFolderName {
		name = strings.Trim(name[:models.MaxFolderName], "-")
	}
	if name == "" {
		return ""
	}
	return name + ".md"
}
