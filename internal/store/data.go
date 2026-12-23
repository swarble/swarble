package store

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"database/sql"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Everything Swarble keeps is in its data folder (see the package's doc):
// how much each part takes, and a backup of all of it to download.

// DataPart is a part of the data folder, and the room it takes.
type DataPart struct {
	Name  string `json:"name"`  // its file or folder in the data folder, e.g. "workspaces"
	Bytes int64  `json:"bytes"` // with everything in it
}

// dataParts are the parts of the data folder, in the order people read
// them. The company's files are one, even in a folder elsewhere.
var dataParts = []string{"swarble.db", "agents", "workspaces", "memory", "files", "artifacts", "secret.key", "certs"}

// Folder returns the data folder.
func (s *Store) Folder() string { return s.dir }

// partPath returns where part name of the data is.
func (s *Store) partPath(name string) string {
	if name == "files" {
		return s.files
	}
	return filepath.Join(s.dir, name)
}

// DataUsage returns the parts of the data folder, with the room each takes.
func (s *Store) DataUsage(ctx context.Context) ([]DataPart, error) {
	parts := make([]DataPart, 0, len(dataParts))
	for _, name := range dataParts {
		var n int64
		paths := []string{s.partPath(name)}
		if name == "swarble.db" {
			paths = append(paths, paths[0]+"-wal", paths[0]+"-shm")
		}
		for _, p := range paths {
			filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
				if err != nil || ctx.Err() != nil {
					return nil // unreadable, or gone
				}
				if info, err := d.Info(); err == nil && info.Mode().IsRegular() {
					n += info.Size()
				}
				return nil
			})
		}
		parts = append(parts, DataPart{Name: name, Bytes: n})
	}
	return parts, ctx.Err()
}

// Backup writes the whole data folder to w as a .tar.gz, in a folder named
// swarble-data: the database as it is now, secret.key, and every agent,
// workspace, memory and artifact file, and the company's files, as files/
// even if their folder is elsewhere. Unpacked, the folder is one that Swarble opens
// as it is (-data).
//
// The secrets go in it without their values, encrypted or not: their names,
// what they are for and their hints only. Restored, each waits for an admin
// to enter its value again (models.Secret.Missing).
func (s *Store) Backup(ctx context.Context, w io.Writer) error {
	// A copy of the database made now: the file itself may be mid-write.
	tmp, err := os.MkdirTemp("", "swarble-backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	db := filepath.Join(tmp, "swarble.db")
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO ?", db); err != nil {
		return err
	}
	if err := dropSecretValues(ctx, db); err != nil {
		return err
	}

	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	if err := addFile(tw, db, "swarble-data/swarble.db"); err != nil {
		return err
	}
	for _, part := range dataParts {
		if part == "swarble.db" {
			continue
		}
		root := s.partPath(part)
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if os.IsNotExist(err) && p == root {
					return nil // certs/, without HTTPS
				}
				return nil // unreadable: skip it
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			rel, _ := filepath.Rel(root, p)
			name := path.Join("swarble-data", part, filepath.ToSlash(rel))
			if strings.HasPrefix(d.Name(), ".swarble-") {
				return nil // half written
			}
			switch {
			case d.IsDir():
				info, err := d.Info()
				if err != nil {
					return nil
				}
				hdr, _ := tar.FileInfoHeader(info, "")
				hdr.Name = name + "/"
				return tw.WriteHeader(hdr)
			case d.Type()&fs.ModeSymlink != 0:
				target, err := os.Readlink(p)
				if err != nil {
					return nil
				}
				info, _ := d.Info()
				hdr, _ := tar.FileInfoHeader(info, target)
				hdr.Name = name
				return tw.WriteHeader(hdr)
			case d.Type().IsRegular():
				return addFile(tw, p, name)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

// dropSecretValues empties the value of every secret in the copy of the
// database at path, and leaves no trace of them in its file: it is written
// again from what is left, its journal deleted. Its folder must hold
// nothing else that is kept.
func dropSecretValues(ctx context.Context, path string) (err error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := db.Close(); err == nil {
			err = cerr
		}
	}()
	db.SetMaxOpenConns(1) // the pragmas hold for every statement
	for _, q := range []string{
		"PRAGMA journal_mode = DELETE",
		"PRAGMA secure_delete = ON",
		"UPDATE secrets SET secret = X''",
		"VACUUM",
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("leave the secrets' values out of the backup: %w", err)
		}
	}
	return nil
}

// addFile writes the file at path into tw, as name. A file that can't be
// read is left out.
func addFile(tw *tar.Writer, path, name string) error {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil
	}
	hdr, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return err
	}
	hdr.Name = name
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	_, err = io.CopyN(tw, f, info.Size()) // as long as the header says, if it grew meanwhile
	return err
}
