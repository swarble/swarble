package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestProviders(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(dir, "", templates)
	if err != nil {
		t.Fatal(err)
	}
	alex, _ := s.CreateUser(ctx, models.User{Name: "Alex Morgan", Email: "alex@example.com", Role: models.RoleAdmin}, password)

	providers, _ := s.Providers(ctx)
	if len(providers) != len(models.Providers) {
		t.Fatalf("providers %+v", providers)
	}
	for _, p := range providers {
		if p.Ready != p.Local {
			t.Errorf("before any key, %s ready = %v", p.ID, p.Ready)
		}
	}
	if key, err := s.ProviderKey(ctx, "anthropic"); key != "" || err != nil {
		t.Fatalf("key before any: %q, %v", key, err)
	}

	const key = "sk-ant-api03-abcdefghijklmnopqrstuvwxyz-4f2a"
	p, err := s.SetProviderKey(ctx, "anthropic", key, alex.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !p.HasKey || !p.Ready || p.KeyHint != "sk-ant-…4f2a" || p.UpdatedBy != "Alex Morgan" {
		t.Fatalf("provider %+v", p)
	}
	if got, err := s.ProviderKey(ctx, "anthropic"); got != key || err != nil {
		t.Fatalf("key %q, %v", got, err)
	}
	s.Close()

	// The database alone doesn't have it.
	db, _ := os.ReadFile(filepath.Join(dir, "swarble.db"))
	wal, _ := os.ReadFile(filepath.Join(dir, "swarble.db-wal"))
	if bytes.Contains(db, []byte("abcdefghijklmnop")) || bytes.Contains(wal, []byte("abcdefghijklmnop")) {
		t.Fatal("the database holds the key as plain text")
	}
	// With another secret.key, it can't be read.
	os.WriteFile(filepath.Join(dir, "secret.key"), bytes.Repeat([]byte{7}, 32), 0o600)
	s, _ = Open(dir, "", templates)
	defer s.Close()
	if _, err := s.ProviderKey(ctx, "anthropic"); err == nil {
		t.Fatal("a key read with the wrong secret.key")
	}

	if _, err := s.SetProviderKey(ctx, "ollama", "x", alex.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("key for a local provider: %v", err)
	}
	if p, _ := s.Provider(ctx, "ollama"); p.Added || p.Address != "http://127.0.0.1:11434" {
		t.Fatalf("ollama before it is added: %+v", p)
	}
	if p, err := s.SetProviderAddress(ctx, "ollama", "http://10.0.0.5:11434", alex.ID); err != nil || p.Address != "http://10.0.0.5:11434" || !p.Added {
		t.Fatalf("ollama %+v, %v", p, err)
	}
	if p, _ := s.RemoveProvider(ctx, "anthropic"); p.HasKey || p.Ready || p.Added {
		t.Fatalf("provider after removing it: %+v", p)
	}
	if p, _ := s.RemoveProvider(ctx, "ollama"); p.Added || p.Address != "http://127.0.0.1:11434" {
		t.Fatalf("ollama after removing it: %+v", p)
	}
}

func TestKeyHint(t *testing.T) {
	for key, want := range map[string]string{
		"sk-ant-api03-abcdefghijklmnop4f2a": "sk-ant-…4f2a",
		"sk-proj-abcdefghijklmnopqrst91bc":  "sk-proj-…91bc",
		"AIzaSyAbcdefghijklmnopqrstuvw1234": "AIzaSy…1234",
		"short":                             "…",
	} {
		if got := keyHint(key); got != want {
			t.Errorf("keyHint(%q) = %q, want %q", key, got, want)
		}
	}
}
