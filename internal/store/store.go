// Package store keeps Swarble's data in its data folder (-data, ~/.swarble
// by default). A Store is one organization's (see models.Org): the home
// organization's is the data folder itself,
//
//	swarble.db     people, their sign-ins and invites, the AI providers, the
//	               secrets, the code repositories, the settings, the runs
//	               with their steps, and the modules' tables, in SQLite
//	secret.key     the key that encrypts the API keys, secrets and tokens
//	agents/        one folder per agent, in plain files (see models.Agent)
//	workspaces/    one folder per agent, where it works, with its memory, its
//	               copies of the code repositories, and its runner's sessions
//	memory/        the company memory: notes in Markdown, and uploaded files
//	files/         the company's files, which every person and agent shares:
//	               what people upload and agents make (-files may put the
//	               folder elsewhere)
//	artifacts/     the pages agents publish: one folder each, with a
//	               folder per version and the data its sources gave last
//	index.db       the search index of the memory and the posts: a cache,
//	               made again whenever it must be, and left out of backups
//	orgs/          the other organizations, a folder each, laid out as this
//	               one, but for the accounts (see orgs.go)
//
// People sign in to the server: their accounts, sign-ins and invites, and
// which organizations they are members of, are in the home organization's
// database (see users.go). Copying the folder copies everything: it is the
// whole backup. SQLite needs
// no database server, so Swarble stays one program, even on a small VM.
//
// This file opens the store. migrations.go builds the database's tables,
// frontmatter.go reads and writes the Markdown files of agents and skills,
// and each other file holds what the store does with one model: files.go,
// for one, the company's files, and artifacts.go the pages agents publish.
// modules.go builds the modules' tables, and keeps which modules are on.
package store

import (
	"context"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite" // SQLite in pure Go: no cgo, so one static binary
)

// ErrNotFound means what was asked for doesn't exist.
var ErrNotFound = errors.New("not found")

// ErrExists means there is one of that name already.
var ErrExists = errors.New("already exists")

// Store is Swarble's data. Its methods are safe to call from many
// goroutines.
type Store struct {
	db         *sql.DB
	acc        *sql.DB      // the database of the accounts: the home organization's, which is db in its own Store
	org        string       // the organization's ID (see models.Org)
	dir        string       // the organization's folder: the data folder, for the home organization
	agents     string       // the folder of the agents' folders
	workspaces string       // the folder of their workspaces
	memory     string       // the folder of the company memory
	files      string       // the folder of the company's files
	artifacts  string       // the folder of the artifacts' folders
	templates  fs.FS        // the agent templates, one folder each
	secret     atomic.Value // the cipher.AEAD that encrypts the AI providers' keys; Reset makes a new one
	search     *searchIndex // the search index of the memory (see search.go)
	// language is the company's language code, as the settings said when
	// last read: messages are written in it without asking the database,
	// which may be in the middle of a transaction (see WithLanguage).
	language atomic.Value
}

// Open opens the store of the home organization in the data folder dir,
// creating what it needs, and brings the database's tables up to date. files
// is the folder of the company's files; "" puts it in dir, as files/.
// templates holds the agent templates (see models.Template), a folder each.
func Open(dir, files string, templates fs.FS) (*Store, error) {
	s, err := openFolder(dir, files, templates)
	if err != nil {
		return nil, err
	}
	s.acc = s.db
	if s.org, err = s.homeOrg(context.Background()); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// openFolder opens the store of an organization in its folder dir, as Open does,
// but for its accounts and its ID, which its caller sets.
func openFolder(dir, files string, templates fs.FS) (*Store, error) {
	if files == "" {
		files = filepath.Join(dir, "files")
	}
	s := &Store{
		dir:        dir,
		agents:     filepath.Join(dir, "agents"),
		workspaces: filepath.Join(dir, "workspaces"),
		memory:     filepath.Join(dir, "memory"),
		files:      files,
		artifacts:  filepath.Join(dir, "artifacts"),
		templates:  templates,
		search:     &searchIndex{path: filepath.Join(dir, IndexFile)},
	}
	for _, folder := range []string{dir, s.agents, s.workspaces, s.memory, s.artifacts} {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return nil, err
		}
	}
	if err := s.makeFilesFolder(); err != nil {
		return nil, fmt.Errorf("the company's files folder, %s: %w", files, err)
	}
	secret, err := loadSecret(s.secretPath())
	if err != nil {
		return nil, err
	}
	s.secret.Store(secret)
	// The setup code of earlier versions: setup needs none now.
	os.Remove(filepath.Join(dir, "setup-code"))

	path := filepath.Join(dir, "swarble.db")
	if err := renameOldDatabase(dir, path); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	// One connection: SQLite writes one at a time anyway, and the pragmas
	// above then hold for every query. Read all rows of a query before the
	// next one, or it waits for a connection forever.
	db.SetMaxOpenConns(1)
	s.db = db
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if _, err := s.Language(context.Background()); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	// It holds password hashes and encrypted keys: only Swarble reads it.
	for _, f := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.Chmod(f, 0o600); err != nil && !errors.Is(err, fs.ErrNotExist) {
			db.Close()
			return nil, err
		}
	}
	return s, nil
}

// renameOldDatabase gives the database of the first Swarble, runs.db, the
// name it has now, swarble.db.
func renameOldDatabase(dir, path string) error {
	old := filepath.Join(dir, "runs.db")
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	if _, err := os.Stat(old); err != nil {
		return nil
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Rename(old+suffix, path+suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Close closes the database, and the search index.
func (s *Store) Close() error {
	s.closeIndex()
	return s.db.Close()
}

// cipher returns what encrypts the AI providers' keys, the secrets and the
// repositories' tokens.
func (s *Store) cipher() cipher.AEAD { return s.secret.Load().(cipher.AEAD) }

// seal encrypts plain with AES-256-GCM, by the key in secret.key, for the
// row that aad names: what it seals can't be moved to another row.
func (s *Store) seal(plain, aad string) []byte {
	c := s.cipher()
	nonce := make([]byte, c.NonceSize())
	rand.Read(nonce)
	return c.Seal(nonce, nonce, []byte(plain), []byte(aad))
}

// unseal decrypts what seal sealed for aad.
func (s *Store) unseal(sealed []byte, aad string) (string, error) {
	c := s.cipher()
	n := c.NonceSize()
	if len(sealed) < n {
		return "", errors.New("damaged")
	}
	plain, err := c.Open(nil, sealed[:n], sealed[n:], []byte(aad))
	return string(plain), err
}

func (s *Store) secretPath() string { return filepath.Join(s.dir, "secret.key") }

// now is the time kept on a row: Unix milliseconds.
func now() int64 { return time.Now().UnixMilli() }

// scanner is a *sql.Row or *sql.Rows.
type scanner interface{ Scan(dest ...any) error }

// notFound turns sql.ErrNoRows into ErrNotFound.
func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// changed reports whether a statement changed a row.
func changed(res sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// notExist turns a file that doesn't exist into ErrNotFound.
func notExist(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNotFound
	}
	return err
}
