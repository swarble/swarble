package store

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestSecretHint(t *testing.T) {
	for value, want := range map[string]string{
		"":                         "…",
		"hunter2":                  "…",
		"fifteen-chars-x":          "…",
		"abcdefghij_klmno":         "…lmno", // the start of a key's hint was 11 of its 16
		"rk_live_0123456789abcdef": "…cdef",
		"şifre-şifre-şifre-çğüö":   "…çğüö", // characters, not bytes
	} {
		if got := secretHint(value); got != want {
			t.Errorf("secretHint(%q) = %q, want %q", value, got, want)
		}
	}
	s := open(t)
	sec, err := s.SaveSecret(context.Background(), models.Secret{Name: "DB_PASSWORD"}, "abcdefghij_klmno", 0)
	if err != nil || sec.Hint != "…lmno" || sec.Missing {
		t.Fatalf("a saved secret %+v, %v", sec, err)
	}
}

// A database whose hints show a secret's start keeps their last 4
// characters only, once it is opened again.
func TestSecretHintsOfBefore(t *testing.T) {
	// The secrets as a Swarble of now saves them, encrypted with its key.
	ctx := context.Background()
	now := open(t)
	now.SaveSecret(ctx, models.Secret{Name: "DB_PASSWORD"}, "abcdefghij_klmno", 0)
	now.SaveSecret(ctx, models.Secret{Name: "PIN"}, "1234", 0)

	// A database from before the migration, with them in it, hints and all.
	dir := t.TempDir()
	before := slices.IndexFunc(migrations, func(m string) bool { return strings.Contains(m, "substr(hint, -4)") })
	old := oldDatabase(t, dir, before)
	key, _ := os.ReadFile(now.secretPath())
	os.WriteFile(filepath.Join(dir, "secret.key"), key, 0o600)
	rows, err := now.db.QueryContext(ctx, "SELECT name, description, secret, hint, updated_by, updated_at FROM secrets")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name, description, hint string
		var secret []byte
		var by, at int64
		rows.Scan(&name, &description, &secret, &hint, &by, &at)
		if name == "DB_PASSWORD" {
			hint = "abcdefghij_…lmno"
		}
		if _, err := old.ExecContext(ctx, "INSERT INTO secrets (name, description, secret, hint, updated_by, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
			name, description, secret, hint, by, at); err != nil {
			t.Fatal(err)
		}
	}
	rows.Close()
	old.Close()

	s, err := Open(dir, "", templates)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	secrets, _ := s.Secrets(ctx)
	if len(secrets) != 2 || secrets[0].Hint != "…lmno" || secrets[1].Hint != "…" {
		t.Fatalf("the hints after the migration: %+v", secrets)
	}
}

// oldDatabase makes the database of an older Swarble in dir: with the
// first n migrations only, as it had them. The caller closes it.
func oldDatabase(t *testing.T, dir string, n int) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(dir, "swarble.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	for _, m := range migrations[:n] {
		if _, err := db.Exec(m); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", n)); err != nil {
		t.Fatal(err)
	}
	return db
}

// A backup holds every secret, but none of their values: restored, each is
// missing its value, and the rest of what secret.key decrypts still reads.
func TestBackupLeavesSecretValuesOut(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	const value = "rk_live_0123456789abcdef"
	if _, err := s.SaveSecret(ctx, models.Secret{Name: "STRIPE_API_KEY", Description: "Stripe, read only"}, value, 0); err != nil {
		t.Fatal(err)
	}
	in, err := s.AddIntegration(ctx, models.Integration{Type: "jira", Name: "Jira", Secrets: map[string]string{"api_token": "tok-123"}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	var sealed []byte
	if err := s.db.QueryRowContext(ctx, "SELECT secret FROM secrets").Scan(&sealed); err != nil || len(sealed) == 0 {
		t.Fatalf("the sealed value: %v", err)
	}

	var backup bytes.Buffer
	if err := s.Backup(ctx, &backup); err != nil {
		t.Fatal(err)
	}
	restored := unpack(t, &backup)
	for _, name := range []string{"swarble.db-wal", "swarble.db-journal"} {
		if _, err := os.Stat(filepath.Join(restored, name)); err == nil {
			t.Errorf("the backup holds %s", name)
		}
	}
	db, err := os.ReadFile(filepath.Join(restored, "swarble.db"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(db, sealed) || bytes.Contains(db, sealed[len(sealed)-16:]) || bytes.Contains(db, []byte(value)) {
		t.Fatal("the backup's database holds the secret's value")
	}

	// The data folder itself keeps the value.
	if values, _ := s.SecretValues(ctx, []string{"STRIPE_API_KEY"}); len(values) != 1 || values[0].Value != value || values[0].Missing {
		t.Fatalf("the secrets after a backup: %+v", values)
	}

	r, err := Open(restored, "", templates)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	secrets, _ := r.Secrets(ctx)
	if len(secrets) != 1 || secrets[0].Name != "STRIPE_API_KEY" || secrets[0].Description != "Stripe, read only" ||
		secrets[0].Hint != "…cdef" || !secrets[0].Missing {
		t.Fatalf("the restored secrets: %+v", secrets)
	}
	values, err := r.SecretValues(ctx, []string{"STRIPE_API_KEY"})
	if err != nil || len(values) != 1 || values[0].Value != "" || !values[0].Missing {
		t.Fatalf("the restored secrets of a run: %+v, %v", values, err)
	}
	if got, _ := r.Integration(ctx, in.ID); got.Secrets["api_token"] != "tok-123" {
		t.Errorf("the restored integration: %+v", got)
	}
	// Its value entered again, it is a secret like any other.
	r.SaveSecret(ctx, models.Secret{Name: "STRIPE_API_KEY", Description: "Stripe, read only"}, value, 0)
	if values, _ := r.SecretValues(ctx, []string{"STRIPE_API_KEY"}); len(values) != 1 || values[0].Value != value || values[0].Missing {
		t.Fatalf("a restored secret entered again: %+v", values)
	}
}

// unpack unpacks a backup into a new folder, and returns its swarble-data
// folder.
func unpack(t *testing.T, backup io.Reader) string {
	t.Helper()
	gz, err := gzip.NewReader(backup)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, filepath.FromSlash(hdr.Name))
		if !strings.HasPrefix(p, dir+string(filepath.Separator)) {
			t.Fatalf("a backup's path outside it: %s", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			os.MkdirAll(p, 0o700)
		case tar.TypeReg:
			os.MkdirAll(filepath.Dir(p), 0o700)
			b, err := io.ReadAll(tr)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, b, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return filepath.Join(dir, "swarble-data")
}
