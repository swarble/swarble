package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Config is how Swarble runs on this computer: where it serves, where its
// data is, and where its runners are. It is kept in ~/.swarble/config.json
// (configPath), which `swarble config` changes; a flag of `swarble serve`
// overrides it. An empty field is its default.
type Config struct {
	Addr      string `json:"addr,omitempty"`       // where to serve over HTTP; 127.0.0.1:7700
	Domain    string `json:"domain,omitempty"`     // serve HTTPS for this name instead, on ports 443 and 80
	Data      string `json:"data,omitempty"`       // the data folder; ~/.swarble
	Files     string `json:"files,omitempty"`      // the company's files folder; files in the data folder
	Claude    string `json:"claude,omitempty"`     // Claude Code's executable; claude on PATH
	OpenCode  string `json:"opencode,omitempty"`   // opencode's; opencode on PATH
	Codex     string `json:"codex,omitempty"`      // Codex's; codex on PATH
	AgentUser string `json:"agent-user,omitempty"` // the user of this computer that runs agents; Swarble's own
}

// DefaultAddr is where Swarble serves unless told otherwise.
const DefaultAddr = "127.0.0.1:7700"

// setting is a setting of Config: its key, as flags and `swarble config`
// name it, what it is, its default, and its field.
type setting struct {
	key, about, fallback string
	field                func(*Config) *string
}

var settings = []setting{
	{"addr", "where to serve the web UI and API, over HTTP; unused with domain", DefaultAddr, func(c *Config) *string { return &c.Addr }},
	{"domain", "this server's domain, e.g. swarble.example.com: Swarble then serves HTTPS on ports 443 and 80, with a certificate from Let's Encrypt", "none", func(c *Config) *string { return &c.Domain }},
	{"data", "the folder of all Swarble's data: copy it to back Swarble up", "~/.swarble", func(c *Config) *string { return &c.Data }},
	{"files", "the folder of the company's files, which every person and agent shares: what people upload and agents make", "files in the data folder", func(c *Config) *string { return &c.Files }},
	{"claude", "Claude Code's executable", "claude on PATH", func(c *Config) *string { return &c.Claude }},
	{"opencode", "opencode's executable", "opencode on PATH", func(c *Config) *string { return &c.OpenCode }},
	{"codex", "Codex's executable", "codex on PATH", func(c *Config) *string { return &c.Codex }},
	{"agent-user", "the user of this computer that runs agents (Linux only; install.sh sets swarble-agent)", "Swarble's own", func(c *Config) *string { return &c.AgentUser }},
}

// home is the user's home folder.
func home() string {
	h, _ := os.UserHomeDir()
	return h
}

// configPath is where the settings are kept: in the default data folder,
// whichever data folder they name.
func configPath() string { return filepath.Join(home(), ".swarble", "config.json") }

// loadConfig reads the settings; none if there is no file.
func loadConfig() (Config, error) { return readConfig(configPath()) }

// readConfig reads the settings in file; none if there is no file.
func readConfig(file string) (Config, error) {
	var c Config
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("%s isn't valid: %v", file, err)
	}
	return c, nil
}

// save writes the settings, readable by this user only.
func (c Config) save() error {
	if err := os.MkdirAll(filepath.Dir(configPath()), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(configPath(), append(data, '\n'), 0o600)
}

// addFlags adds a flag for each setting to fs, whose default is the
// setting's value in c.
func (c *Config) addFlags(fs *flag.FlagSet, keys ...string) {
	for _, s := range settings {
		for _, k := range keys {
			if s.key == k {
				about := s.about
				if *s.field(c) == "" {
					about += " (default: " + s.fallback + ")"
				}
				fs.StringVar(s.field(c), s.key, *s.field(c), about)
			}
		}
	}
}

// dataDir is the data folder, ~ expanded.
func (c Config) dataDir() string {
	if c.Data == "" {
		return filepath.Join(home(), ".swarble")
	}
	return expand(c.Data)
}

// filesDir is the folder of the company's files, ~ expanded: in the data
// folder, unless the files setting names another.
func (c Config) filesDir() string {
	if c.Files == "" {
		return filepath.Join(c.dataDir(), "files")
	}
	return expand(c.Files)
}

// addr is where Swarble serves over HTTP.
func (c Config) addr() string {
	if c.Addr == "" {
		return DefaultAddr
	}
	return c.Addr
}

// url is the address people open Swarble at.
func (c Config) url() string {
	if c.Domain != "" {
		return "https://" + c.Domain
	}
	host, port, err := net.SplitHostPort(c.addr())
	if err != nil {
		return "http://" + c.addr()
	}
	if ip := net.ParseIP(host); host == "" || ip == nil || ip.IsLoopback() || ip.IsUnspecified() {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// expand turns a leading ~ into the home folder.
func expand(path string) string {
	if path == "~" {
		return home()
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return filepath.Join(home(), rest)
	}
	return path
}

// check says what is wrong with value as setting key's, if anything.
func check(key, value string) error {
	switch key {
	case "addr":
		if _, port, err := net.SplitHostPort(value); err != nil || port == "" {
			return errors.New("an address is a host and a port, like 127.0.0.1:7700 (this computer only) or 0.0.0.0:7700 (every network it is on)")
		}
	case "data":
		if !filepath.IsAbs(expand(value)) {
			return errors.New("give the data folder's full path, like ~/swarble-data")
		}
	case "files":
		if !filepath.IsAbs(expand(value)) {
			return errors.New("give the files folder's full path, like ~/Company Files")
		}
	case "claude", "opencode", "codex":
		if _, err := exec.LookPath(expand(value)); err != nil {
			return fmt.Errorf("there is no program %s", value)
		}
	}
	return nil
}

func configCmd(b Build, args []string) error {
	fs := flag.NewFlagSet("config", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage:\n  swarble config                     show the settings\n  swarble config set <key> <value>   change one\n  swarble config unset <key>         put one back to its default")
		fmt.Fprintf(fs.Output(), "\nThey are kept in %s. Restart Swarble after changing one: swarble restart.\n\nKeys:\n", configPath())
		for _, s := range settings {
			fmt.Fprintf(fs.Output(), "  %-11s %s\n", s.key, s.about)
		}
	}
	if err := parse(fs, args); err != nil {
		return err
	}
	c, err := loadConfig()
	if err != nil {
		return err
	}
	args = fs.Args()
	if len(args) == 0 {
		fmt.Printf("Swarble's settings, in %s:\n\n", configPath())
		for _, s := range settings {
			if v := *s.field(&c); v != "" {
				fmt.Printf("  %-11s %s\n", s.key, v)
			} else {
				fmt.Printf("  %-11s %s\n", s.key, "(default: "+s.fallback+")")
			}
		}
		fmt.Println("\nswarble config set <key> <value> changes one; swarble config -h says what each is.")
		return nil
	}
	var s *setting
	if len(args) >= 2 {
		for i := range settings {
			if settings[i].key == args[1] {
				s = &settings[i]
			}
		}
		if s == nil {
			return usageError("there is no setting " + args[1] + ": swarble config -h lists them")
		}
	}
	switch {
	case args[0] == "set" && len(args) == 3:
		if err := check(s.key, args[2]); err != nil {
			return err
		}
		*s.field(&c) = args[2]
	case args[0] == "unset" && len(args) == 2:
		*s.field(&c) = ""
	default:
		return usageError("swarble config set <key> <value>, or swarble config unset <key>")
	}
	if err := c.save(); err != nil {
		return err
	}
	value := *s.field(&c)
	if value == "" {
		value = "its default, " + s.fallback
	}
	fmt.Printf("%s is %s now.\n", s.key, value)
	if svc, err := newService(); err == nil && svc.installed() {
		fmt.Println("Restart Swarble for it to take effect: swarble restart")
	}
	return nil
}
