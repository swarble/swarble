package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	c, err := loadConfig()
	if err != nil || c != (Config{}) {
		t.Fatalf("no file: %+v, %v", c, err)
	}
	if c.url() != "http://localhost:7700" || c.dataDir() != filepath.Join(home, ".swarble") {
		t.Errorf("defaults: %s, %s", c.url(), c.dataDir())
	}
	for _, args := range [][]string{{"set", "addr", "7700"}, {"set", "data", "relative/folder"}, {"set", "nope", "x"}, {"set", "addr"}} {
		if err := configCmd(Build{}, args); err == nil {
			t.Errorf("config %v: no error", args)
		}
	}
	if err := configCmd(Build{}, []string{"set", "addr", "0.0.0.0:8080"}); err != nil {
		t.Fatal(err)
	}
	if err := configCmd(Build{}, []string{"set", "data", "~/swarble-data"}); err != nil {
		t.Fatal(err)
	}
	c, _ = loadConfig()
	if c.url() != "http://localhost:8080" || c.dataDir() != filepath.Join(home, "swarble-data") {
		t.Errorf("set: %s, %s", c.url(), c.dataDir())
	}
	configCmd(Build{}, []string{"unset", "addr"})
	if c, _ = loadConfig(); c.Addr != "" || c.Data != "~/swarble-data" {
		t.Errorf("unset: %+v", c)
	}
	if (Config{Domain: "swarble.acme.com"}).url() != "https://swarble.acme.com" {
		t.Error("a domain's address")
	}
}

func TestCommands(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
	}{
		{nil, 0},
		{[]string{"help"}, 0},
		{[]string{"version"}, 0},
		{[]string{"nope"}, 2},
		{[]string{"serve", "-nope"}, 2},
		{[]string{"password"}, 2},
		{[]string{"serve", "extra"}, 2},
		{[]string{"doctor", "extra"}, 2},
		{[]string{"update", "-nope"}, 2},
	} {
		if code := Main(Build{Version: "test"}, tc.args); code != tc.code {
			t.Errorf("swarble %v: exit %d, want %d", tc.args, code, tc.code)
		}
	}
}

// The modules are hidden: Swarble runs with none of them unless
// SWARBLE_MODULES=1.
func TestModulesHidden(t *testing.T) {
	t.Setenv(ModulesEnv, "")
	if got := modulesFor(nil); len(got) != 0 {
		t.Fatalf("modules without %s: %d", ModulesEnv, len(got))
	}
	t.Setenv(ModulesEnv, "1")
	if got := modulesFor(nil); len(got) == 0 || got.Get("projects") == nil {
		t.Fatalf("modules with %s=1: %d", ModulesEnv, len(got))
	}
}

// TestIsTerminal: /dev/null is a character device, and no terminal: install
// doesn't ask it questions.
func TestIsTerminal(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	if isTerminal(null) {
		t.Error("/dev/null is a terminal")
	}
	file, _ := os.CreateTemp(t.TempDir(), "x")
	defer file.Close()
	if isTerminal(file) {
		t.Error("a file is a terminal")
	}
}
