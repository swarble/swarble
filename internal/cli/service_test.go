package cli

import (
	"slices"
	"testing"
)

// The unit install.sh writes.
const testUnit = `[Unit]
Description=Swarble, an office where people and AI agents work together

[Service]
User=swarble
Group=swarble
ExecStart=/usr/local/bin/swarble serve -data /var/lib/swarble -agent-user swarble-agent -claude /var/lib/swarble-agent/.local/bin/claude -opencode /var/lib/swarble-agent/.opencode/bin/opencode -domain swarble.example.com
Restart=on-failure
UMask=0027
`

func TestParseUnit(t *testing.T) {
	r := parseUnit(testUnit)
	if r.bin != "/usr/local/bin/swarble" || r.user != "swarble" || r.path != systemdPath || len(r.args) != 11 || r.args[0] != "serve" {
		t.Fatalf("%+v", r)
	}
	c := r.settings(Config{Data: "~/elsewhere", Addr: "0.0.0.0:7700", Files: "/srv/files"})
	want := Config{Addr: "0.0.0.0:7700", Domain: "swarble.example.com", Data: "/var/lib/swarble", Files: "/srv/files",
		Claude: "/var/lib/swarble-agent/.local/bin/claude", OpenCode: "/var/lib/swarble-agent/.opencode/bin/opencode", AgentUser: "swarble-agent"}
	if c != want {
		t.Errorf("settings:\n got %+v\nwant %+v", c, want)
	}

	// A unit of an earlier install.sh, which ran swarble with flags alone, and
	// one that sets its PATH.
	r = parseUnit("[Service]\nExecStart=/usr/local/bin/swarble -data=/var/lib/swarble -verbose -addr 127.0.0.1:7700\nEnvironment=\"PATH=/opt/bin:/usr/bin\" LANG=C\n")
	if c := r.settings(Config{}); c.Data != "/var/lib/swarble" || c.Addr != "127.0.0.1:7700" || r.path != "/opt/bin:/usr/bin" || r.user != "" {
		t.Errorf("%+v: %+v", r, c)
	}
	if !slices.Equal(r.args, []string{"-data=/var/lib/swarble", "-verbose", "-addr", "127.0.0.1:7700"}) {
		t.Errorf("args %q", r.args)
	}
}
