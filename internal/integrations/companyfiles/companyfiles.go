// Package companyfiles reads and writes the company's files, the folder
// every person and agent of the office shares, for the tools of the
// integrations: they save what they download there, and send files from
// there. Those tools run in Swarble's own process, which can read Swarble's
// database and keys, so a path an agent gives them never leads out of the
// folder: not with "..", and not through a link.
package companyfiles

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
)

// Rel returns path as a path in the company's files folder dir: path is
// relative to dir, or absolute and in it.
func Rel(dir, path string) (string, error) {
	p := strings.TrimSpace(path)
	if p == "" {
		return "", errors.New("give the path of a file in the company's files folder")
	}
	if filepath.IsAbs(p) {
		rel, err := filepath.Rel(dir, filepath.Clean(p))
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("%s isn't in the company's files folder (%s): give the path of a file in it, and put a file of your workspace there first", path, dir)
		}
		p = rel
	}
	p = filepath.Clean(p)
	if p == ".." || strings.HasPrefix(p, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s isn't in the company's files folder (%s): give the path of a file in it", path, dir)
	}
	return p, nil
}

// File is one of the company's files, open for reading.
type File struct {
	*os.File
	Rel  string // its path in the company's files folder
	Size int64
}

// Open opens the regular file at path in the company's files folder dir, of
// at most max bytes, for reading.
func Open(dir, path string, max int64) (*File, error) {
	rel, err := Rel(dir, path)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(rel)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("there is no file %s in the company's files folder (%s)", rel, dir)
		}
		return nil, fmt.Errorf("can't read %s: it isn't a file of the company's files folder", rel)
	}
	info, err := f.Stat()
	switch {
	case err != nil:
		f.Close()
		return nil, err
	case !info.Mode().IsRegular():
		f.Close()
		return nil, fmt.Errorf("%s isn't a file", rel)
	case info.Size() > max:
		f.Close()
		return nil, fmt.Errorf("%s is %d MB; files over %d MB can't be sent", rel, info.Size()>>20, max>>20)
	}
	return &File{File: f, Rel: rel, Size: info.Size()}, nil
}

// ReadFile reads the regular file at path in the company's files folder
// dir, of at most max bytes. It returns its path there too.
func ReadFile(dir, path string, max int64) ([]byte, string, error) {
	f, err := Open(dir, path, max)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, max))
	return data, f.Rel, err
}

// Save writes what r has, up to limit bytes, to rel in the company's files
// folder dir, making its folders. It writes a temporary file first, so a failed
// download leaves nothing behind. The agent may read and change the file.
func Save(dir, rel string, r io.Reader, limit int64) (int64, error) {
	rel, err := Rel(dir, rel)
	if err != nil {
		return 0, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	if err := root.MkdirAll(filepath.Dir(rel), 0o770); err != nil {
		return 0, err
	}
	tmp := filepath.Join(filepath.Dir(rel), fmt.Sprintf(".download-%016x", rand.Uint64()))
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o660)
	if err != nil {
		return 0, err
	}
	defer root.Remove(tmp) // nothing to remove once it is renamed
	n, err := io.Copy(f, io.LimitReader(r, limit+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	switch {
	case err != nil:
		return 0, err
	case n > limit:
		return 0, fmt.Errorf("it is larger than %d MB", limit>>20)
	}
	// As the folder's other files: agents, which may run as another user
	// of Swarble's group, may change it.
	if err := root.Chmod(tmp, 0o660); err != nil {
		return 0, err
	}
	return n, root.Rename(tmp, rel)
}
