package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/goccy/go-yaml"

	"github.com/swarble/swarble/internal/models"
)

// The company memory is the memory/ folder: notes, which people write in
// Swarble, and files people uploaded. Agents are told the notes before they
// work, in full or by a line of an index (see models.MemoryBudget), and each
// run finds a copy of the whole folder in its workspace (see CopyMemory), so
// agents read the files without reaching outside it.
//
// A note is Markdown, with front matter for what Swarble knows of it (see
// models.MemoryFile): a note without any is all text, as notes were before
// they had it. What an uploaded file is, people and the librarian write in
// the memory_files table; every version of a note saved here is kept in
// note_versions, the last models.MaxNoteVersions of each.

// noteFront is the front matter of a note that Swarble knows. A note may
// have more, which stays as it is.
type noteFront struct {
	Description string `yaml:"description"`
	Always      *bool  `yaml:"always"`
}

// Memory returns the files of the company memory, without their text but
// how each note starts, and what each is: the notes first, then the other
// files, each by name.
func (s *Store) Memory(ctx context.Context) ([]models.MemoryFile, error) {
	entries, err := os.ReadDir(s.memory)
	if err != nil {
		return nil, err
	}
	described, err := s.fileDescriptions(ctx)
	if err != nil {
		return nil, err
	}
	files := []models.MemoryFile{}
	for _, e := range entries {
		if !e.Type().IsRegular() || !models.ValidFileName(e.Name()) {
			continue // a folder, a link, or a half-written file (.swarble-*)
		}
		info, err := e.Info()
		if err != nil {
			continue // deleted since the listing
		}
		f := models.MemoryFile{Name: e.Name(), Note: models.ValidNoteName(e.Name()), Size: info.Size(), UpdatedAt: info.ModTime().UnixMilli()}
		if f.Note {
			var front noteFront
			f.Preview, front = notePreview(filepath.Join(s.memory, f.Name))
			f.Description, f.Always = front.Description, front.Always
		} else if d, ok := described[f.Name]; ok {
			f.Description, f.DescribedBy = d.Description, d.DescribedBy
		}
		files = append(files, f)
	}
	slices.SortStableFunc(files, func(a, b models.MemoryFile) int {
		if a.Note != b.Note {
			if a.Note {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return files, nil
}

// previewBytes is how much of a note its preview shows, at most.
const previewBytes = 300

// notePreview returns how the note at path starts, after its front matter:
// its first previewBytes, cut where a character ends; and its front matter.
func notePreview(path string) (string, noteFront) {
	var front noteFront
	f, err := os.Open(path)
	if err != nil {
		return "", front
	}
	defer f.Close()
	// Enough for front matter and a preview after it.
	buf := make([]byte, 8<<10)
	n, _ := io.ReadFull(f, buf)
	head, body, ok := splitFrontMatter(string(buf[:n]))
	if ok {
		yaml.Unmarshal([]byte(head), &front) // if it can't be read, the note has none
	}
	text := []byte(body)
	if len(text) > previewBytes {
		text = text[:previewBytes]
		for len(text) > 0 && !utf8.Valid(text) {
			text = text[:len(text)-1]
		}
	}
	return strings.TrimSpace(string(text)), front
}

// MemoryNote returns note name of the company memory, with its text after
// its front matter, and what its front matter says.
func (s *Store) MemoryNote(ctx context.Context, name string) (models.MemoryFile, error) {
	if !models.ValidNoteName(name) {
		return models.MemoryFile{}, ErrNotFound
	}
	p := filepath.Join(s.memory, name)
	data, err := os.ReadFile(p)
	if err != nil {
		return models.MemoryFile{}, notExist(err)
	}
	info, err := os.Stat(p)
	if err != nil {
		return models.MemoryFile{}, notExist(err)
	}
	var front noteFront
	body, err := readFrontMatter(data, &front)
	if err != nil {
		// Front matter Swarble can't read: the note is all text, as it is.
		body, front = strings.TrimSpace(string(data)), noteFront{}
	}
	if body != "" {
		body += "\n"
	}
	return models.MemoryFile{Name: name, Note: true, Content: body, Description: front.Description, Always: front.Always,
		Size: info.Size(), UpdatedAt: info.ModTime().UnixMilli()}, nil
}

// SaveNote saves content as the text of note name of the company memory,
// making it if it is new. Its front matter stays as it is.
func (s *Store) SaveNote(ctx context.Context, name, content string) (models.MemoryFile, error) {
	return s.UpdateNote(ctx, name, NoteChange{Content: &content}, "")
}

// NoteChange is what saving a note changes: each field that isn't nil.
type NoteChange struct {
	Content     *string // its text, after its front matter
	Description *string // "" takes it out
	// Always is its "always": SetAlways sets it, to nil for "as it fits".
	SetAlways bool
	Always    *bool
}

// UpdateNote changes note name of the company memory as change says,
// making it if it is new, and keeps the version it makes, saved by by (a
// person's name, or what the librarian's suggestion says). The note's
// other front matter stays as it is; a note without front matter gets some
// only once something is set in it.
func (s *Store) UpdateNote(ctx context.Context, name string, change NoteChange, by string) (models.MemoryFile, error) {
	if !models.ValidNoteName(name) {
		return models.MemoryFile{}, ErrNotFound
	}
	p := filepath.Join(s.memory, name)
	old, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return models.MemoryFile{}, err
	}
	var front yaml.MapSlice
	body := strings.TrimSpace(string(old))
	if head, rest, ok := splitFrontMatter(string(old)); ok && yaml.Unmarshal([]byte(head), &front) == nil {
		body = rest
	} else {
		front = nil
	}
	if change.Content != nil {
		body = strings.TrimSpace(*change.Content)
	}
	if change.Description != nil {
		front = setField(front, yaml.MapItem{Key: "description", Value: strings.TrimSpace(*change.Description)})
	}
	if change.SetAlways {
		var v any // nil takes it out
		if change.Always != nil {
			v = *change.Always
		}
		front = setAlways(front, v)
	}
	data := body + "\n"
	if len(front) > 0 {
		head, err := yaml.Marshal(front)
		if err != nil {
			return models.MemoryFile{}, err
		}
		data = "---\n" + string(head) + "---\n\n" + data
	}
	if len(old) > 0 && !s.hasVersions(ctx, name) {
		// The note as it was before Swarble kept versions of it.
		if err := s.addVersion(ctx, name, string(old), ""); err != nil {
			return models.MemoryFile{}, err
		}
	}
	if err := writeFile(p, []byte(data)); err != nil {
		return models.MemoryFile{}, err
	}
	if data != string(old) {
		if err := s.addVersion(ctx, name, data, by); err != nil {
			return models.MemoryFile{}, err
		}
	}
	return s.MemoryNote(ctx, name)
}

// setAlways sets a note's "always" in front to v, true or false; nil takes
// it out. (setField takes false for empty.)
func setAlways(front yaml.MapSlice, v any) yaml.MapSlice {
	for i, f := range front {
		if f.Key == "always" {
			if v == nil {
				return append(front[:i], front[i+1:]...)
			}
			front[i].Value = v
			return front
		}
	}
	if v == nil {
		return front
	}
	return append(front, yaml.MapItem{Key: "always", Value: v})
}

// hasVersions reports whether Swarble keeps a version of note name.
func (s *Store) hasVersions(ctx context.Context, name string) bool {
	var n int
	s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM note_versions WHERE name = ?", name).Scan(&n)
	return n > 0
}

// addVersion keeps content as a version of note name, saved by by, and
// drops the versions past the last models.MaxNoteVersions.
func (s *Store) addVersion(ctx context.Context, name, content, by string) error {
	if _, err := s.db.ExecContext(ctx, "INSERT INTO note_versions (name, content, saved_by, created_at) VALUES (?, ?, ?, ?)", name, content, by, now()); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM note_versions WHERE name = ? AND id NOT IN (
		SELECT id FROM note_versions WHERE name = ? ORDER BY id DESC LIMIT ?)`, name, name, models.MaxNoteVersions)
	return err
}

// NoteVersions returns the versions kept of note name, newest first,
// without their text.
func (s *Store) NoteVersions(ctx context.Context, name string) ([]models.NoteVersion, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, length(content), saved_by, created_at FROM note_versions WHERE name = ? ORDER BY id DESC", name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	versions := []models.NoteVersion{}
	for rows.Next() {
		var v models.NoteVersion
		if err := rows.Scan(&v.ID, &v.Name, &v.Size, &v.SavedBy, &v.CreatedAt); err != nil {
			return nil, err
		}
		versions = append(versions, v)
	}
	return versions, rows.Err()
}

// NoteVersion returns version id of note name, with its text.
func (s *Store) NoteVersion(ctx context.Context, name string, id int64) (models.NoteVersion, error) {
	var v models.NoteVersion
	err := s.db.QueryRowContext(ctx, "SELECT id, name, content, length(content), saved_by, created_at FROM note_versions WHERE id = ? AND name = ?", id, name).
		Scan(&v.ID, &v.Name, &v.Content, &v.Size, &v.SavedBy, &v.CreatedAt)
	return v, notFound(err)
}

// RestoreNote saves version id of note name as the note, by by: its text
// and front matter as they were then.
func (s *Store) RestoreNote(ctx context.Context, name string, id int64, by string) (models.MemoryFile, error) {
	v, err := s.NoteVersion(ctx, name, id)
	if err != nil {
		return models.MemoryFile{}, err
	}
	p := filepath.Join(s.memory, name)
	old, _ := os.ReadFile(p)
	if err := writeFile(p, []byte(v.Content)); err != nil {
		return models.MemoryFile{}, err
	}
	if v.Content != string(old) {
		if err := s.addVersion(ctx, name, v.Content, by); err != nil {
			return models.MemoryFile{}, err
		}
	}
	return s.MemoryNote(ctx, name)
}

// fileDescription is what an uploaded file of the memory is, as the
// memory_files table has it.
type fileDescription struct {
	Description string
	DescribedBy string
}

// fileDescriptions returns what the uploaded files of the memory are, by
// name.
func (s *Store) fileDescriptions(ctx context.Context) (map[string]fileDescription, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT name, description, by FROM memory_files")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]fileDescription{}
	for rows.Next() {
		var name string
		var d fileDescription
		if err := rows.Scan(&name, &d.Description, &d.DescribedBy); err != nil {
			return nil, err
		}
		out[name] = d
	}
	return out, rows.Err()
}

// DescribeMemoryFile saves what uploaded file name of the memory is, as
// by wrote it ("" for a person, or models.DescribedByLibrarian); "" takes
// it out. A note's description is in its front matter: see UpdateNote.
func (s *Store) DescribeMemoryFile(ctx context.Context, name, description, by string) (models.MemoryFile, error) {
	if !models.ValidFileName(name) || models.ValidNoteName(name) {
		return models.MemoryFile{}, ErrNotFound
	}
	info, err := os.Stat(filepath.Join(s.memory, name))
	if err != nil || !info.Mode().IsRegular() {
		return models.MemoryFile{}, ErrNotFound
	}
	description = strings.TrimSpace(description)
	if description == "" {
		_, err = s.db.ExecContext(ctx, "DELETE FROM memory_files WHERE name = ?", name)
	} else {
		_, err = s.db.ExecContext(ctx, "INSERT INTO memory_files (name, description, by, updated_at) VALUES (?, ?, ?, ?) "+
			"ON CONFLICT (name) DO UPDATE SET description = excluded.description, by = excluded.by, updated_at = excluded.updated_at",
			name, description, by, now())
	}
	if err != nil {
		return models.MemoryFile{}, err
	}
	f := models.MemoryFile{Name: name, Size: info.Size(), UpdatedAt: info.ModTime().UnixMilli(), Description: description}
	if description != "" {
		f.DescribedBy = by
	}
	return f, nil
}

// SaveMemoryFile saves what r holds as a file of the company memory, named
// name (see saveUpload), and returns it.
func (s *Store) SaveMemoryFile(ctx context.Context, name string, r io.Reader) (models.MemoryFile, error) {
	root, err := os.OpenRoot(s.memory)
	if err != nil {
		return models.MemoryFile{}, err
	}
	defer root.Close()
	saved, err := saveUpload(root, ".", name, r, 0o600)
	if err != nil {
		return models.MemoryFile{}, err
	}
	// A file of that name deleted outside Swarble may have left its
	// description: it isn't this one's.
	if _, err := s.db.ExecContext(ctx, "DELETE FROM memory_files WHERE name = ?", saved); err != nil {
		return models.MemoryFile{}, err
	}
	info, err := root.Stat(saved)
	if err != nil {
		return models.MemoryFile{}, err
	}
	return models.MemoryFile{Name: saved, Note: models.ValidNoteName(saved), Size: info.Size(), UpdatedAt: info.ModTime().UnixMilli()}, nil
}

// OpenMemoryFile opens file name of the company memory, for reading. The
// caller closes it.
func (s *Store) OpenMemoryFile(ctx context.Context, name string) (*os.File, fs.FileInfo, error) {
	if !models.ValidFileName(name) {
		return nil, nil, ErrNotFound
	}
	root, err := os.OpenRoot(s.memory)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close() // the file stays open
	f, err := root.Open(name)
	if err != nil {
		return nil, nil, notExist(err)
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, nil, ErrNotFound
	}
	return f, info, nil
}

// DeleteMemoryFile deletes file name of the company memory, a note or not.
// The versions of a note stay: making it again, people can bring one back.
func (s *Store) DeleteMemoryFile(ctx context.Context, name string) error {
	if !models.ValidFileName(name) {
		return ErrNotFound
	}
	if err := os.Remove(filepath.Join(s.memory, name)); err != nil {
		return notExist(err)
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM memory_files WHERE name = ?", name)
	return err
}

// MemoryForAgents returns the company memory as agents are told of it:
// its notes, each with its text after its front matter (Content), and the
// other files, with what each is. The runner decides what of it each agent
// is told (see models.MemoryBudget).
func (s *Store) MemoryForAgents(ctx context.Context) (notes, files []models.MemoryFile, err error) {
	all, err := s.Memory(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, f := range all {
		if !f.Note {
			files = append(files, f)
			continue
		}
		note, err := s.MemoryNote(ctx, f.Name)
		if err != nil {
			continue // deleted since the listing
		}
		notes = append(notes, note)
	}
	return notes, files, nil
}

// CopyMemory copies the company memory into the models.MemoryFolder folder
// of agent agentID's workspace, for its next run: the files that changed
// since the last copy, and without those deleted since. Whatever the agent
// put there goes.
func (s *Store) CopyMemory(ctx context.Context, agentID string) error {
	if !models.ValidFolderName(agentID) {
		return ErrNotFound
	}
	// Through an os.Root, so that a link the agent made never takes a copy
	// outside its workspace.
	root, err := os.OpenRoot(s.workspace(agentID))
	if err != nil {
		return err
	}
	defer root.Close()
	dir := models.MemoryFolder
	if info, err := root.Lstat(dir); err == nil && !info.IsDir() {
		if err := root.RemoveAll(dir); err != nil {
			return err
		}
	}
	// One the agent made again itself is its user's: Swarble writes in it
	// as one of its group, and changes its mode only when it makes it.
	if err := root.Mkdir(dir, 0o770); err == nil {
		// As the workspace: what Swarble puts in it is in the agents' group.
		if err := root.Chmod(dir, 0o770|os.ModeSetgid); err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrExist) {
		return err
	}
	files, err := s.Memory(ctx)
	if err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, f := range files {
		keep[f.Name] = true
		p := path.Join(dir, f.Name)
		if info, err := root.Lstat(p); err == nil && info.Mode().IsRegular() && info.Size() == f.Size && info.ModTime().UnixMilli() == f.UpdatedAt {
			continue // copied already
		}
		if err := copyMemoryFile(root, p, filepath.Join(s.memory, f.Name), time.UnixMilli(f.UpdatedAt)); err != nil {
			return fmt.Errorf("copy %s: %w", f.Name, err)
		}
	}
	d, err := root.Open(dir)
	if err != nil {
		return err
	}
	entries, err := d.ReadDir(-1)
	d.Close()
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !keep[e.Name()] {
			if err := root.RemoveAll(path.Join(dir, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// copyMemoryFile copies the file at from to path p of root, as a file that
// the group of the workspaces may read, and gives it the time modified.
func copyMemoryFile(root *os.Root, p, from string, modified time.Time) error {
	if err := root.RemoveAll(p); err != nil {
		return err
	}
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := root.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o660)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = root.Chmod(p, 0o660) // past Swarble's umask
	}
	if err == nil {
		err = root.Chtimes(p, modified, modified)
	}
	if err != nil {
		root.Remove(p)
	}
	return err
}
