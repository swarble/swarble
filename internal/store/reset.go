package store

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"

	"github.com/swarble/swarble/internal/models"
)

// Reset deletes everything Swarble keeps, as if it were new: the people and
// their sign-ins, the other organizations with their folders (the home one
// keeps its ID), the settings, the AI providers' keys, the secrets, the code
// repositories, the integrations, the schedules, the runs, the work agents
// gave each other and the questions they asked, what people said to each
// other, the agents with their workspaces, the company memory with
// its versions and the librarian's suggestions, the search index, the
// artifacts, what the modules keep in their tables (which stay, empty, and
// every module is off), and every one of the company's files, wherever
// their folder is (see FilesSize). It makes a new secret.key.
// The next person to open Swarble sets it up again. Stop every run first:
// Reset deletes their workspaces.
//
// The folders themselves stay, as the installer made them; so do the HTTPS
// certificates.
func (s *Store) Reset(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // if it didn't commit
	// The modules' tables first, in any order: their foreign keys are
	// checked once all is deleted.
	if _, err := tx.ExecContext(ctx, "PRAGMA defer_foreign_keys = ON"); err != nil {
		return err
	}
	tables, err := moduleTables(ctx, tx)
	if err != nil {
		return err
	}
	for _, table := range tables {
		if _, err := tx.ExecContext(ctx, `DELETE FROM "`+table+`"`); err != nil {
			return err
		}
	}
	for _, table := range []string{"run_events", "runs", "handoffs", "questions", "messages", "reads", "schedules", "sessions", "invites", "members", "users", "providers", "secrets", "repositories", "integrations", "telegram_messages", "artifact_versions", "artifacts", "memory_files", "note_versions", "memory_suggestions", "settings", "sqlite_sequence"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table); err != nil {
			return err
		}
	}
	// The other organizations go, with their folders; the home one keeps its
	// ID.
	if _, err := tx.ExecContext(ctx, "DELETE FROM orgs WHERE folder != ''"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.language.Store(models.DefaultLanguage) // its setting went with the others
	// What was deleted leaves no trace in the database's file, nor in the
	// search index, which the next search makes again.
	if _, err := s.db.ExecContext(ctx, "VACUUM"); err != nil {
		return err
	}
	s.dropIndex()
	if err := os.RemoveAll(filepath.Join(s.dir, models.OrgsFolder)); err != nil {
		return err
	}
	for _, folder := range []string{s.agents, s.workspaces, s.memory, s.artifacts, s.files} {
		if err := emptyFolder(folder); err != nil {
			return err
		}
	}
	return s.newSecret()
}

// emptyFolder deletes everything in folder, but not folder itself.
func emptyFolder(folder string) error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(folder, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// newSecret replaces secret.key with a new key, and encrypts with it from now
// on.
func (s *Store) newSecret() error {
	key := make([]byte, 32)
	rand.Read(key)
	// Written beside it, readable by Swarble only, then put in its place.
	tmp := s.secretPath() + ".new"
	os.Remove(tmp) // left by a reset that failed: WriteFile would keep its mode
	if err := os.WriteFile(tmp, key, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.secretPath()); err != nil {
		os.Remove(tmp)
		return err
	}
	secret, err := loadSecret(s.secretPath())
	if err != nil {
		return err
	}
	s.secret.Store(secret)
	return nil
}
