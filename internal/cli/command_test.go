package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// typeable links the command into the first folder it may write in, again
// in place of an old link, never over another program; with none, it adds
// the folder to the shell's profile, once.
func TestTypeable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links and shell profiles are for a Mac")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/zsh")
	bin := filepath.Join(home, ".local", "bin", "swarble")
	os.MkdirAll(filepath.Dir(bin), 0o755)
	os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755)

	local, brew := filepath.Join(t.TempDir(), "usr-local-bin"), t.TempDir()
	old := commandFolders
	commandFolders = []string{local, brew}
	defer func() { commandFolders = old }()
	t.Setenv("PATH", brew+string(os.PathListSeparator)+"/usr/bin")
	linked := func(dir string) string {
		target, _ := os.Readlink(filepath.Join(dir, "swarble"))
		return target
	}

	// /usr/local/bin isn't there yet: Homebrew's, on the PATH, takes it.
	if err := typeable(bin, false); err != nil || linked(brew) != bin {
		t.Fatalf("Homebrew's folder: %v, link %q", err, linked(brew))
	}
	// Once /usr/local/bin is there, it comes first; an old link there goes.
	os.MkdirAll(local, 0o755)
	os.Symlink("/old/swarble", filepath.Join(local, "swarble"))
	if err := typeable(bin, false); err != nil || linked(local) != bin {
		t.Fatalf("/usr/local/bin: %v, link %q", err, linked(local))
	}
	// A link to another program stays.
	os.Remove(filepath.Join(local, "swarble"))
	os.Symlink("/usr/bin/true", filepath.Join(local, "swarble"))
	if err := linkInto(local, bin); err != errOther {
		t.Errorf("over a link to another program: %v", err)
	}
	// Another program in the way stays.
	os.Remove(filepath.Join(local, "swarble"))
	os.WriteFile(filepath.Join(local, "swarble"), []byte("someone else's"), 0o755)
	os.Remove(filepath.Join(brew, "swarble"))
	t.Setenv("PATH", "/usr/bin")
	for range 2 {
		if err := typeable(bin, false); err != nil {
			t.Fatal(err)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(local, "swarble")); string(data) != "someone else's" {
		t.Errorf("another program was replaced: %q", data)
	}
	if data, _ := os.ReadFile(filepath.Join(home, ".zshrc")); strings.Count(string(data), profileLine) != 1 {
		t.Errorf(".zshrc: %q", data)
	}
	// Its folder on the PATH already: nothing to do.
	t.Setenv("PATH", filepath.Dir(bin))
	os.Remove(filepath.Join(home, ".zshrc"))
	if err := typeable(bin, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".zshrc")); err == nil {
		t.Error("a profile was written for a folder already on the PATH")
	}
}
