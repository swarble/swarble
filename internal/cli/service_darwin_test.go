package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlist(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", "/usr/bin:/bin")
	bin := filepath.Join(binFolder(), "swarble")
	p := plist(bin, "/tmp/a & b/swarble.log")
	for _, want := range []string{"<string>" + bin + "</string>", "<string>serve</string>", "/tmp/a &amp; b/swarble.log",
		"<string>" + binFolder() + ":/usr/bin:/bin</string>", "<key>RunAtLoad</key>"} {
		if !strings.Contains(p, want) {
			t.Errorf("the plist lacks %q:\n%s", want, p)
		}
	}
	file := filepath.Join(t.TempDir(), "com.swarble.server.plist")
	os.WriteFile(file, []byte(p), 0o644)
	if out, err := exec.Command("plutil", "-lint", file).CombinedOutput(); err != nil {
		t.Fatalf("plutil: %v: %s", err, out)
	}
	// What doctor and update read of it.
	odd := "/tmp/a & b/swarble"
	if r := parsePlist(plist(odd, "/tmp/swarble.log")); r.bin != odd || len(r.args) != 1 || r.args[0] != "serve" || r.path != "/tmp/a & b:/usr/bin:/bin" {
		t.Errorf("read back: %+v", r)
	}
}

func TestInstallBinary(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	bin, err := installBinary()
	if err != nil {
		t.Fatal(err)
	}
	exe, _ := os.Executable()
	want, _ := os.ReadFile(exe)
	got, err := os.ReadFile(bin)
	if err != nil || len(got) != len(want) || bin != filepath.Join(os.Getenv("HOME"), ".local", "bin", "swarble") {
		t.Fatalf("installed %s (%d bytes, want %d): %v", bin, len(got), len(want), err)
	}
	if info, _ := os.Stat(bin); info.Mode()&0o111 == 0 {
		t.Errorf("%s isn't executable", bin)
	}
	// Again, from where it is: nothing to do.
	if again, err := installBinary(); err != nil || again != bin {
		t.Errorf("again: %s, %v", again, err)
	}
}
