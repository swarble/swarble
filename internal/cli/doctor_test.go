package cli

import (
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// setSchema sets the schema of the database at path, as a migration would.
func setSchema(t *testing.T, path string, schema int) {
	t.Helper()
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE IF NOT EXISTS t (a)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA user_version = " + strconv.Itoa(schema)); err != nil {
		t.Fatal(err)
	}
}

func TestSchemaOf(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a folder #1")
	os.Mkdir(dir, 0o700)
	path := filepath.Join(dir, "swarble.db")
	setSchema(t, path, 5)
	if schema, err := schemaOf(path); err != nil || schema != 5 {
		t.Fatalf("schema %d, %v", schema, err)
	}
	// Nothing had it open: it left no -wal and -shm files.
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("beside it: %v", entries)
	}

	// While Swarble has it open, what is in its -wal counts, and it changes
	// none of the three files.
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=wal_autocheckpoint(0)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA user_version = 6"); err != nil {
		t.Fatal(err)
	}
	files := func() (s string) {
		for _, f := range []string{path, path + "-wal", path + "-shm"} {
			info, err := os.Stat(f)
			if err != nil {
				t.Fatal(err)
			}
			s += fmt.Sprint(info.ModTime().UnixNano(), info.Size(), " ")
		}
		return s
	}
	before := files()
	time.Sleep(10 * time.Millisecond)
	if schema, err := schemaOf(path); err != nil || schema != 6 {
		t.Errorf("open: schema %d, %v", schema, err)
	}
	if files() != before {
		t.Error("open: it changed the database's files")
	}

	junk := filepath.Join(dir, "junk.db")
	os.WriteFile(junk, []byte("this is no database, and it is long enough to tell"), 0o600)
	if _, err := schemaOf(junk); err == nil {
		t.Error("junk: no error")
	}
}

func TestBuildSchema(t *testing.T) {
	if schema, err := buildSchema(); err != nil || schema < 10 {
		t.Errorf("schema %d, %v", schema, err)
	}
}

// checkData runs the checks of the data folder, its databases and keys, and
// the files folder, on dir, and returns what they said.
func checkData(t *testing.T, dir string) (*doctor, string) {
	t.Helper()
	var out bytes.Buffer
	d := newDoctor(&out, Config{Data: dir}, serviceRun{})
	if d.dataFolder() {
		d.organizations(func(folder string) {
			d.secretKey(folder, d.database(folder))
		})
	}
	d.files()
	return d, out.String()
}

func TestDoctorData(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "data")

	// None yet: Swarble makes it.
	if d, out := checkData(t, dir); d.problems != 0 || d.notes == 0 {
		t.Errorf("no data folder: %d problems, %d notes:\n%s", d.problems, d.notes, out)
	}

	st, err := store.Open(dir, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	d, out := checkData(t, dir)
	if d.problems != 0 || d.notes != 0 || !strings.Contains(out, "schema ") {
		t.Errorf("a new store: %d problems, %d notes:\n%s", d.problems, d.notes, out)
	}
	if entries, _ := os.ReadDir(dir); slices.ContainsFunc(entries, func(e os.DirEntry) bool { return strings.HasSuffix(e.Name(), "-wal") }) {
		t.Errorf("it left a -wal file: %v", entries)
	}
	db := filepath.Join(dir, "swarble.db")
	schema, _ := schemaOf(db)

	key := filepath.Join(dir, "secret.key")
	org := filepath.Join(dir, models.OrgsFolder, "0123456789ab")
	for name, tc := range map[string]struct {
		change func()
		want   string
	}{
		"others look in the data folder": {func() { os.Chmod(dir, 0o755) }, "chmod 700 " + dir},
		"others read secret.key":         {func() { os.Chmod(key, 0o644) }, "chmod 600 " + key},
		"secret.key is short":            {func() { os.WriteFile(key, []byte("short"), 0o600) }, "holds 5 bytes"},
		"secret.key is missing":          {func() { os.Remove(key) }, key + " is missing"},
		"a newer database":               {func() { setSchema(t, db, 9999) }, "of a newer Swarble (schema 9999"},
		"an older database":              {func() { setSchema(t, db, 1) }, "of an older Swarble (schema 1)"},
		"an organization without its key": {func() {
			os.MkdirAll(org, 0o700)
			setSchema(t, filepath.Join(org, "swarble.db"), schema)
		}, filepath.Join(org, "secret.key") + " is missing"},
	} {
		t.Run(name, func(t *testing.T) {
			saved, _ := os.ReadFile(key)
			t.Cleanup(func() {
				os.Chmod(dir, 0o700)
				os.WriteFile(key, saved, 0o600)
				os.Chmod(key, 0o600)
				os.RemoveAll(filepath.Join(dir, models.OrgsFolder))
				setSchema(t, db, schema)
			})
			tc.change()
			d, out := checkData(t, dir)
			if !strings.Contains(out, tc.want) {
				t.Errorf("it doesn't say %q:\n%s", tc.want, out)
			}
			if name != "others look in the data folder" && name != "an older database" && d.problems == 0 {
				t.Errorf("no problem:\n%s", out)
			}
		})
	}
}

func TestDoctorRunners(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the runners are shell scripts")
	}
	t.Setenv("PATH", t.TempDir()) // no runner of this computer's
	dir := t.TempDir()
	opencode := filepath.Join(dir, "opencode")
	os.WriteFile(opencode, []byte("#!/bin/sh\n[ \"$1\" = --version ] && echo 2.6.7\n[ \"$1 $2\" = 'auth list' ] && echo '[]'\nexit 0\n"), 0o755)
	notProgram := filepath.Join(dir, "codex")
	os.Mkdir(notProgram, 0o755)
	check := func(c Config) (*doctor, string) {
		var out bytes.Buffer
		d := newDoctor(&out, c, serviceRun{})
		d.runners(t.Context())
		return d, out.String()
	}

	// Set where their installers put them, not installed yet: notes, as
	// install.sh leaves a server.
	d, out := check(Config{Claude: filepath.Join(dir, "claude"), OpenCode: opencode, Codex: filepath.Join(dir, "none", "codex")})
	if d.problems != 0 || strings.Count(out, "isn't installed: to run agents on it") != 2 {
		t.Errorf("runners not installed yet: %d problems:\n%s", d.problems, out)
	}
	// Something there that isn't a program is a problem.
	if d, out := check(Config{OpenCode: opencode, Codex: notProgram}); d.problems != 1 || !strings.Contains(out, "which isn't a program") {
		t.Errorf("a folder for codex: %d problems:\n%s", d.problems, out)
	}
	// No runner at all is a problem.
	if d, out := check(Config{Claude: filepath.Join(dir, "claude")}); d.problems == 0 || !strings.Contains(out, "neither is another runner") {
		t.Errorf("no runner: %d problems:\n%s", d.problems, out)
	}
}
