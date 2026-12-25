package store

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// Artifacts are the pages agents publish (see models.Artifact). The
// database keeps each one and its versions; the files of a version are in
// artifacts/<id>/<version>/ of the data folder, and what its sources gave
// last in artifacts/<id>/data.json. Only Swarble writes there: an agent
// publishes from a folder of its own, which Swarble copies, so that no
// agent changes a page people already opened.

const artifactColumns = "a.id, a.title, a.description, a.version, v.agent_id, v.run_id, " +
	"COALESCE((SELECT CASE parent_id WHEN 0 THEN id ELSE parent_id END FROM runs WHERE id = v.run_id AND v.run_id != 0), 0), " +
	"v.sources, v.refresh_minutes, a.refreshed_at, a.created_at, a.updated_at"

// artifactFrom joins each artifact to its current version.
const artifactFrom = " FROM artifacts a JOIN artifact_versions v ON v.artifact_id = a.id AND v.version = a.version "

func scanArtifact(row scanner) (models.Artifact, error) {
	var a models.Artifact
	var sources string
	err := row.Scan(&a.ID, &a.Title, &a.Description, &a.Version, &a.AgentID, &a.RunID, &a.PostID, &sources, &a.RefreshMinutes, &a.RefreshedAt, &a.CreatedAt, &a.UpdatedAt)
	a.Sources = readSources(sources)
	return a, err
}

// readSources reads a version's sources, as JSON.
func readSources(s string) []models.Source {
	list := []models.Source{}
	json.Unmarshal([]byte(s), &list)
	return list
}

// Artifacts returns every artifact, the one published last first.
func (s *Store) Artifacts(ctx context.Context) ([]models.Artifact, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+artifactColumns+artifactFrom+"ORDER BY a.updated_at DESC, a.id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []models.Artifact{}
	for rows.Next() {
		a, err := scanArtifact(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

// Artifact returns artifact id, as its current version is.
func (s *Store) Artifact(ctx context.Context, id int64) (models.Artifact, error) {
	a, err := scanArtifact(s.db.QueryRowContext(ctx, "SELECT "+artifactColumns+artifactFrom+"WHERE a.id = ?", id))
	return a, notFound(err)
}

// ArtifactVersions returns the versions of artifact id, the newest first.
func (s *Store) ArtifactVersions(ctx context.Context, id int64) ([]models.ArtifactVersion, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT v.version, v.agent_id, v.run_id,
		COALESCE((SELECT CASE parent_id WHEN 0 THEN id ELSE parent_id END FROM runs WHERE id = v.run_id AND v.run_id != 0), 0),
		v.user_id, COALESCE(u.name, ''), v.note, v.sources, v.refresh_minutes, v.created_at
		FROM artifact_versions v LEFT JOIN users u ON u.id = v.user_id WHERE v.artifact_id = ? ORDER BY v.version DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []models.ArtifactVersion{}
	for rows.Next() {
		var v models.ArtifactVersion
		var sources string
		if err := rows.Scan(&v.Version, &v.AgentID, &v.RunID, &v.PostID, &v.UserID, &v.UserName, &v.Note, &sources, &v.RefreshMinutes, &v.CreatedAt); err != nil {
			return nil, err
		}
		v.Sources = readSources(sources)
		list = append(list, v)
	}
	return list, rows.Err()
}

// artifactFolder returns the folder of artifact id: its versions' folders,
// and its data.
func (s *Store) artifactFolder(id int64) string {
	return filepath.Join(s.artifacts, strconv.FormatInt(id, 10))
}

// versionFolder returns the folder of the files of version of artifact id.
func (s *Store) versionFolder(id int64, version int) string {
	return filepath.Join(s.artifactFolder(id), strconv.Itoa(version))
}

// artifactFile is a file of a page to publish: where it is in the folder
// it comes from, and where it goes in the version's folder.
type artifactFile struct{ from, to string }

// PublishArtifact publishes a version of artifact a, a new artifact if
// a.ID is 0, with the files at src in root: a folder, whose index.html is
// the page that opens first, or an HTML file, which becomes its
// index.html. v says who published it, why, and its sources. Files whose
// names start with "." are left out, and so are links: root keeps every
// file inside it. Its errors are written for the agent that published it.
func (s *Store) PublishArtifact(ctx context.Context, a models.Artifact, v models.ArtifactVersion, root *os.Root, src string) (models.Artifact, error) {
	files, err := artifactFiles(root, src)
	if err != nil {
		return models.Artifact{}, err
	}
	sources, err := json.Marshal(v.Sources)
	if err != nil {
		return models.Artifact{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return models.Artifact{}, err
	}
	defer tx.Rollback() // if it didn't commit
	at := now()
	if a.ID == 0 {
		v.Version = 1
		if a.ID, err = insertID(tx.ExecContext(ctx, "INSERT INTO artifacts (title, description, version, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
			a.Title, a.Description, v.Version, at, at)); err != nil {
			return models.Artifact{}, err
		}
	} else {
		var current int
		if err := tx.QueryRowContext(ctx, "SELECT version FROM artifacts WHERE id = ?", a.ID).Scan(&current); err != nil {
			return models.Artifact{}, notFound(err)
		}
		if err := tx.QueryRowContext(ctx, "SELECT MAX(version) + 1 FROM artifact_versions WHERE artifact_id = ?", a.ID).Scan(&v.Version); err != nil {
			return models.Artifact{}, err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE artifacts SET title = ?, description = ?, version = ?, updated_at = ? WHERE id = ?",
			a.Title, a.Description, v.Version, at, a.ID); err != nil {
			return models.Artifact{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO artifact_versions (artifact_id, version, agent_id, run_id, user_id, note, sources, refresh_minutes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, a.ID, v.Version, v.AgentID, v.RunID, v.UserID, v.Note, string(sources), models.CleanRefresh(v.RefreshMinutes), at); err != nil {
		return models.Artifact{}, err
	}
	dst := s.versionFolder(a.ID, v.Version)
	if err := s.placeVersion(dst, func(tmp string) error { return copyArtifactFiles(root, files, tmp) }); err != nil {
		return models.Artifact{}, err
	}
	if err := tx.Commit(); err != nil {
		os.RemoveAll(dst)
		return models.Artifact{}, err
	}
	return s.Artifact(ctx, a.ID)
}

// RestoreArtifact makes version of artifact id its current one again, as a
// new version, for person userID: its files and its sources, as they were.
// The new version's note says so, in the company's language (that of ctx).
func (s *Store) RestoreArtifact(ctx context.Context, id int64, version int, userID int64) (models.Artifact, error) {
	// Before the transaction, which holds the database's one connection:
	// the company's language is looked up in it.
	note := i18n.Sprintf(i18n.Language(ctx), "Back to version %d.", version)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return models.Artifact{}, err
	}
	defer tx.Rollback() // if it didn't commit
	var sources string
	var refresh, next int
	if err := tx.QueryRowContext(ctx, "SELECT sources, refresh_minutes FROM artifact_versions WHERE artifact_id = ? AND version = ?", id, version).
		Scan(&sources, &refresh); err != nil {
		return models.Artifact{}, notFound(err)
	}
	if err := tx.QueryRowContext(ctx, "SELECT MAX(version) + 1 FROM artifact_versions WHERE artifact_id = ?", id).Scan(&next); err != nil {
		return models.Artifact{}, err
	}
	at := now()
	if _, err := tx.ExecContext(ctx, `INSERT INTO artifact_versions (artifact_id, version, user_id, note, sources, refresh_minutes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, id, next, userID, note, sources, refresh, at); err != nil {
		return models.Artifact{}, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE artifacts SET version = ?, updated_at = ? WHERE id = ?", next, at, id); err != nil {
		return models.Artifact{}, err
	}
	dst := s.versionFolder(id, next)
	if err := s.placeVersion(dst, func(tmp string) error {
		os.Remove(tmp) // CopyFS makes it
		return os.CopyFS(tmp, os.DirFS(s.versionFolder(id, version)))
	}); err != nil {
		return models.Artifact{}, err
	}
	if err := tx.Commit(); err != nil {
		os.RemoveAll(dst)
		return models.Artifact{}, err
	}
	return s.Artifact(ctx, id)
}

// placeVersion makes the folder of a version, dst, with fill, which writes
// its files in the folder it is given: beside dst first, so that dst holds
// all of them or nothing.
func (s *Store) placeVersion(dst string, fill func(tmp string) error) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	os.RemoveAll(dst) // left by a publish whose database change failed
	b := make([]byte, 8)
	rand.Read(b)
	tmp := filepath.Join(filepath.Dir(dst), ".swarble-"+hex.EncodeToString(b))
	if err := os.Mkdir(tmp, 0o700); err != nil {
		return err
	}
	if err := fill(tmp); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	return nil
}

// artifactFiles lists the files of a page at src in root, to publish, and
// checks it has its index.html and keeps to the limits.
func artifactFiles(root *os.Root, src string) ([]artifactFile, error) {
	src = path.Clean(filepath.ToSlash(src))
	info, err := root.Stat(src)
	if err != nil {
		return nil, errors.New("there is no file or folder " + src + " there")
	}
	if !info.IsDir() {
		ext := strings.ToLower(path.Ext(src))
		if ext != ".html" && ext != ".htm" {
			return nil, errors.New("publish a folder with an index.html in it, or an HTML file")
		}
		if info.Size() > models.MaxArtifactBytes {
			return nil, fmt.Errorf("the page is too large: at most %d MB", models.MaxArtifactBytes>>20)
		}
		return []artifactFile{{from: src, to: models.ArtifactIndex}}, nil
	}
	var files []artifactFile
	var total int64
	index := false
	err = fs.WalkDir(root.FS(), src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != src && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil // a folder, or a link: left out
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(p, src), "/")
		if src == "." {
			rel = p
		}
		index = index || rel == models.ArtifactIndex
		files = append(files, artifactFile{from: p, to: rel})
		total += info.Size()
		switch {
		case len(files) > models.MaxArtifactFiles:
			return fmt.Errorf("the folder has more than %d files: publish only the page's", models.MaxArtifactFiles)
		case total > models.MaxArtifactBytes:
			return fmt.Errorf("the folder's files are too large: at most %d MB together", models.MaxArtifactBytes>>20)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !index {
		return nil, errors.New("the folder has no " + models.ArtifactIndex + ": the page that opens first is index.html")
	}
	return files, nil
}

// copyArtifactFiles copies files from root into the folder dst.
func copyArtifactFiles(root *os.Root, files []artifactFile, dst string) error {
	for _, f := range files {
		to := filepath.Join(dst, filepath.FromSlash(f.to))
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return err
		}
		if err := copyFromRoot(root, f.from, to); err != nil {
			return fmt.Errorf("copy %s: %w", f.from, err)
		}
	}
	return nil
}

func copyFromRoot(root *os.Root, from, to string) error {
	in, err := root.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, io.LimitReader(in, models.MaxArtifactBytes+1)); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// DeleteArtifact deletes artifact id, with all its versions and its data.
func (s *Store) DeleteArtifact(ctx context.Context, id int64) error {
	ok, err := changed(s.db.ExecContext(ctx, "DELETE FROM artifacts WHERE id = ?", id))
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return os.RemoveAll(s.artifactFolder(id))
}

// OpenArtifactFile opens file name of version of artifact id, by its path
// in the version's folder.
func (s *Store) OpenArtifactFile(ctx context.Context, id int64, version int, name string) (*os.File, fs.FileInfo, error) {
	root, err := os.OpenRoot(s.versionFolder(id, version))
	if err != nil {
		return nil, nil, notExist(err)
	}
	defer root.Close()
	name = path.Clean("/" + filepath.ToSlash(name))[1:]
	if name == "" {
		name = models.ArtifactIndex
	}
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

// CopyArtifact copies the files of version of artifact id into folder dir
// of root, an agent's workspace, emptying it first, for the agent to change
// them. What it makes there is the agents' group's to change too, as the
// workspace is (see makeWorkspace).
func (s *Store) CopyArtifact(ctx context.Context, id int64, version int, root *os.Root, dir string) error {
	dir = path.Clean(filepath.ToSlash(dir))
	if err := root.RemoveAll(dir); err != nil {
		return err
	}
	src := s.versionFolder(id, version)
	if _, err := os.Stat(src); err != nil {
		return notExist(err)
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		to := path.Join(dir, filepath.ToSlash(rel))
		switch {
		case d.IsDir():
			return makeGroupFolders(root, to)
		case !d.Type().IsRegular():
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := root.WriteFile(to, b, 0o660); err != nil {
			return err
		}
		return root.Chmod(to, 0o660)
	})
}

// makeGroupFolders makes folder dir of root and those it is in, each the
// agents' group's to write in. A folder there already keeps its mode: an
// agent may have made it, and Swarble may not change what is its.
func makeGroupFolders(root *os.Root, dir string) error {
	if dir == "." || dir == "/" || dir == "" {
		return nil
	}
	if err := makeGroupFolders(root, path.Dir(dir)); err != nil {
		return err
	}
	if err := root.Mkdir(dir, 0o770); errors.Is(err, fs.ErrExist) {
		return nil
	} else if err != nil {
		return err
	}
	return root.Chmod(dir, 0o770|os.ModeSetgid)
}

// ArtifactData returns what the sources of artifact id gave when they were
// fetched last: none if they never were.
func (s *Store) ArtifactData(ctx context.Context, id int64) (models.ArtifactData, error) {
	data := models.ArtifactData{Sources: map[string]models.SourceData{}}
	b, err := os.ReadFile(filepath.Join(s.artifactFolder(id), "data.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return data, nil
	}
	if err != nil {
		return data, err
	}
	if err := json.Unmarshal(b, &data); err != nil {
		return models.ArtifactData{Sources: map[string]models.SourceData{}}, nil // damaged: fetched again
	}
	if data.Sources == nil {
		data.Sources = map[string]models.SourceData{}
	}
	return data, nil
}

// SaveArtifactData keeps data, what the sources of artifact id gave.
func (s *Store) SaveArtifactData(ctx context.Context, id int64, data models.ArtifactData) error {
	// As the sources gave it: without < and > written as \u003c and \u003e.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(data); err != nil {
		return err
	}
	b := buf.Bytes()
	dir := s.artifactFolder(id)
	if _, err := os.Stat(dir); err != nil {
		return notExist(err) // deleted meanwhile
	}
	tmp, err := os.CreateTemp(dir, ".swarble-data-")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, "data.json")); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	_, err = s.db.ExecContext(ctx, "UPDATE artifacts SET refreshed_at = ? WHERE id = ?", data.RefreshedAt, id)
	return err
}
