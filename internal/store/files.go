package store

import (
	"cmp"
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

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// The company's files are in one folder that every person and every agent
// of the office shares: <data>/files, or the folder the files setting names.
// What people upload, what agents make and what integrations save goes
// there. People browse it, upload to it and download from it; agents read
// and write it beside their own workspace (see workspaces.go), which nobody
// else sees. Names starting with "." stay hidden.
//
// Every path is read through an os.Root of the folder, so that neither a
// path like "../x" nor a link someone made reaches outside it.

// FilesFolder returns the folder of the company's files.
func (s *Store) FilesFolder() string { return s.files }

// Files returns the files and folders in folder dir of the company's files
// ("" is the folder itself): folders first, then files, by name.
func (s *Store) Files(ctx context.Context, dir string) ([]models.File, error) {
	root, clean, err := s.openFiles(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(clean)
	if err != nil {
		return nil, notExist(err)
	}
	defer f.Close()
	entries, err := f.ReadDir(-1)
	if err != nil {
		return nil, notExist(err)
	}
	files := []models.File{}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		file := models.File{
			Path:       path.Join(clean, e.Name()),
			Name:       e.Name(),
			Dir:        e.IsDir(),
			ModifiedAt: info.ModTime().UnixMilli(),
		}
		if !file.Dir {
			file.Size = info.Size()
		}
		files = append(files, file)
	}
	slices.SortFunc(files, func(a, b models.File) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return files, nil
}

// MaxRecentFiles is the most files RecentFiles lists.
const MaxRecentFiles = 2000

// RecentFiles returns the company's files, in every folder, the newest
// first, at most MaxRecentFiles. It leaves out hidden ones.
func (s *Store) RecentFiles(ctx context.Context) ([]models.File, error) {
	files := []models.File{}
	s.walkFiles(ctx, func(f models.File) { files = append(files, f) })
	slices.SortStableFunc(files, func(a, b models.File) int { return cmp.Compare(b.ModifiedAt, a.ModifiedAt) })
	if len(files) > MaxRecentFiles {
		files = files[:MaxRecentFiles]
	}
	return files, ctx.Err()
}

// MadeFiles returns the paths of the company's files made or changed since
// since (Unix milliseconds), the newest first, at most models.MaxMade: what
// a run that started then made. Agents share the folder, so a run that
// goes on beside another may count what the other made too. It leaves out
// the files people gave with tasks (models.UploadsFolder).
func (s *Store) MadeFiles(ctx context.Context, since int64) []string {
	var files []models.File
	s.walkFiles(ctx, func(f models.File) {
		if f.ModifiedAt >= since && !strings.HasPrefix(f.Path, models.UploadsFolder+"/") {
			files = append(files, f)
		}
	})
	slices.SortStableFunc(files, func(a, b models.File) int { return cmp.Compare(b.ModifiedAt, a.ModifiedAt) })
	paths := []string{}
	for _, f := range files[:min(len(files), models.MaxMade)] {
		paths = append(paths, f.Path)
	}
	return paths
}

// walkFiles calls found with each of the company's files but the hidden
// ones, until ctx ends.
func (s *Store) walkFiles(ctx context.Context, found func(models.File)) {
	filepath.WalkDir(s.files, func(p string, d fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return filepath.SkipDir // unreadable: skip it
		}
		rel, _ := filepath.Rel(s.files, p)
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		found(models.File{Path: rel, Name: d.Name(), Size: info.Size(), ModifiedAt: info.ModTime().UnixMilli()})
		return nil
	})
}

// FilesSize returns how many of the company's files there are, and the room
// they take, hidden ones too: what a reset deletes.
func (s *Store) FilesSize(ctx context.Context) (count int, bytes int64) {
	filepath.WalkDir(s.files, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return nil
		}
		if info, err := d.Info(); err == nil && info.Mode().IsRegular() {
			count++
			bytes += info.Size()
		}
		return nil
	})
	return count, bytes
}

// OpenFile opens file name of the company's files, for reading. The caller
// closes it. It returns ErrNotFound for a folder.
func (s *Store) OpenFile(ctx context.Context, name string) (*os.File, fs.FileInfo, error) {
	root, clean, err := s.openFiles(name)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close() // the file stays open
	if clean == "." {
		return nil, nil, ErrNotFound
	}
	f, err := root.Open(clean)
	if err != nil {
		return nil, nil, notExist(err)
	}
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		f.Close()
		return nil, nil, ErrNotFound
	}
	return f, info, nil
}

// SaveFile saves what r holds as a file in folder dir of the company's
// files, making the folder if it is new, and returns it. The file is named
// name (see saveUpload).
func (s *Store) SaveFile(ctx context.Context, dir, name string, r io.Reader) (models.File, error) {
	root, clean, err := s.openFiles(dir)
	if err != nil {
		return models.File{}, err
	}
	defer root.Close()
	if err := makeFolders(root, clean); err != nil {
		return models.File{}, err
	}
	saved, err := saveUpload(root, clean, name, r, 0o660)
	if err != nil {
		return models.File{}, err
	}
	p := path.Join(clean, saved)
	info, err := root.Stat(p)
	if err != nil {
		return models.File{}, err
	}
	return models.File{Path: p, Name: saved, Size: info.Size(), ModifiedAt: info.ModTime().UnixMilli()}, nil
}

// DeleteFile deletes file or folder name of the company's files, with
// everything in it.
func (s *Store) DeleteFile(ctx context.Context, name string) error {
	root, clean, err := s.openFiles(name)
	if err != nil {
		return err
	}
	defer root.Close()
	if clean == "." {
		return ErrNotFound // the folder itself stays
	}
	if _, err := root.Lstat(clean); err != nil {
		return notExist(err)
	}
	return root.RemoveAll(clean)
}

// IsFile reports whether name is one of the company's files.
func (s *Store) IsFile(ctx context.Context, name string) bool {
	f, _, err := s.OpenFile(ctx, name)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

// CleanFilePath returns name as a path in the company's files folder, with
// slashes and no "..": a path an agent or a person gave, relative to the
// folder or, if absolute, in it. It reports false if name can't be one, or
// is hidden.
func (s *Store) CleanFilePath(name string) (string, bool) {
	name = strings.TrimSpace(name)
	if filepath.IsAbs(name) {
		// By the folder's path, or by its real path, as runners name it.
		folders := []string{s.files}
		if real, err := filepath.EvalSymlinks(s.files); err == nil && real != s.files {
			folders = append(folders, real)
		}
		found := false
		for _, folder := range folders {
			rel, err := filepath.Rel(folder, filepath.Clean(name))
			if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				name, found = filepath.ToSlash(rel), true
				break
			}
		}
		if !found {
			return "", false
		}
	}
	clean, err := cleanFilePath(name)
	if err != nil || clean == "." {
		return "", false
	}
	return clean, true
}

// openFiles opens the company's files folder as an os.Root, and returns
// name made clean (see cleanFilePath).
func (s *Store) openFiles(name string) (*os.Root, string, error) {
	clean, err := cleanFilePath(name)
	if err != nil {
		return nil, "", err
	}
	root, err := os.OpenRoot(s.files)
	if err != nil {
		return nil, "", notExist(err)
	}
	return root, clean, nil
}

// cleanFilePath returns name made clean: a path in the company's files
// folder, with slashes, "." for the folder itself. It returns ErrNotFound if
// name can't be such a path, or is hidden.
func cleanFilePath(name string) (string, error) {
	clean := path.Clean("/" + name)[1:]
	if clean == "" {
		clean = "."
	}
	if !fs.ValidPath(clean) {
		return "", ErrNotFound
	}
	for _, part := range strings.Split(clean, "/") {
		if strings.HasPrefix(part, ".") && part != "." {
			return "", ErrNotFound
		}
	}
	return clean, nil
}

// makeFilesFolder makes the folder of the company's files if it is new,
// as the workspaces are made: the group may write in it too. On a server,
// install.sh makes it first, in the group of the user that runs agents
// (see runner.Account); a folder that is there already stays as it is.
func (s *Store) makeFilesFolder() error {
	err := os.Mkdir(s.files, 0o770)
	if errors.Is(err, fs.ErrNotExist) {
		err = os.MkdirAll(s.files, 0o770)
	}
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return os.Chmod(s.files, 0o770|os.ModeSetgid)
}

// makeFolders makes folder dir of root and those it is in, if they are new,
// as the company's files folder is made (see makeFilesFolder): the group
// may write in them too.
func makeFolders(root *os.Root, dir string) error {
	if dir == "." {
		return nil
	}
	parts := strings.Split(dir, "/")
	for i := range parts {
		p := strings.Join(parts[:i+1], "/")
		err := root.Mkdir(p, 0o770)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err := root.Chmod(p, 0o770|os.ModeSetgid); err != nil {
			return err
		}
	}
	return nil
}

// saveUpload saves what r holds in folder dir of root, as a new file with
// mode perm, and returns its name: name made clean (see
// models.CleanFileName), with a number after it if a file has that name
// already, like "report (2).pdf". A file it couldn't write whole goes.
func saveUpload(root *os.Root, dir, name string, r io.Reader, perm os.FileMode) (string, error) {
	name = models.CleanFileName(name)
	ext := path.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for n := 1; n <= 1000; n++ {
		try := name
		if n > 1 {
			try = fmt.Sprintf("%s (%d)%s", base, n, ext)
		}
		p := path.Join(dir, try)
		f, err := root.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = io.Copy(f, r)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = root.Chmod(p, perm) // past Swarble's umask
		}
		if err != nil {
			root.Remove(p)
			return "", err
		}
		return try, nil
	}
	return "", i18n.Errorf("too many files are named like %s", name)
}
