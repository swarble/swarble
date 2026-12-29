package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/runner"
	"github.com/swarble/swarble/internal/store"
)

// doctorCmd checks this computer as Swarble's background service sees it:
// with its settings, its user and its PATH. It says what to do about what it
// finds, a line each, and exits with 1 if something is a problem. It only
// looks: it opens the database read-only, and changes nothing.
func doctorCmd(b Build, args []string) error {
	c, run, err := serviceConfig()
	fs := flags("doctor", "Usage: swarble doctor [flags]\n\nChecks this computer as Swarble's background service sees it: its settings, the data folder, the database, secret.key, "+
		"the company's files, the disk, the runners, git, the browser, the service and whether Swarble answers. It says what to do about what it finds, "+
		"and exits with 1 if something is a problem. It changes nothing. Each flag checks with another setting than the service's. On a server, run it with sudo.")
	c.addFlags(fs, "addr", "domain", "data", "files", "claude", "opencode", "codex", "agent-user")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	d := newDoctor(os.Stdout, c, run)
	exe, _ := os.Executable()
	fmt.Fprintf(d.w, "Swarble %s, %s. Checking this computer as its background service sees it:\n\n", b.Version, exe)

	d.command()
	// Look for programs where the service does.
	if run.path != "" {
		os.Setenv("PATH", run.path)
	}
	d.settings(err)
	if d.dataFolder() {
		d.organizations(func(folder string) {
			d.secretKey(folder, d.database(folder))
		})
	}
	d.files()
	d.agentUser()
	d.disk()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	d.runners(ctx)
	d.sandbox()
	d.codexSandbox(ctx)
	d.git()
	d.browser()
	st, up := ping(c, 3*time.Second)
	running := d.service(exe, up)
	d.address(st, up, running)

	switch {
	case d.problems == 1:
		fmt.Fprintln(d.w)
		return errors.New("1 problem: fix it, then run swarble doctor again")
	case d.problems > 1:
		fmt.Fprintln(d.w)
		return fmt.Errorf("%d problems: fix them, then run swarble doctor again", d.problems)
	case d.notes > 0:
		fmt.Fprintf(d.w, "\nNo problems, and %s.\n", count(d.notes, "note", "notes"))
	default:
		fmt.Fprintln(d.w, "\nAll is well.")
	}
	return nil
}

// doctor says how each check went, a line each: ok, a note, or a problem,
// with what to do about it.
type doctor struct {
	w      io.Writer
	c      Config
	run    serviceRun      // how the service runs swarble, if it is installed
	who    string          // the user Swarble runs as
	uid    int             // theirs
	self   bool            // this is that user: what it may do, Swarble may
	docker bool            // Swarble runs in Docker
	agent  *runner.Account // the user that runs agents, if it isn't Swarble's own

	problems, notes int
	schema          int // the database's schema this swarble builds; 0 until known
}

// newDoctor returns a doctor that checks c, as the user run says, on w.
func newDoctor(w io.Writer, c Config, run serviceRun) *doctor {
	d := &doctor{w: w, c: c, run: run, uid: os.Getuid(), docker: os.Getenv("SWARBLE_DOCKER") != ""}
	if u, err := user.Current(); err == nil {
		d.who = u.Username
	}
	if run.user != "" {
		if u, err := user.Lookup(run.user); err == nil {
			d.who = u.Username
			d.uid, _ = strconv.Atoi(u.Uid)
		}
	}
	d.self = d.uid == os.Getuid()
	return d
}

func (d *doctor) say(mark, label, format string, a ...any) {
	fmt.Fprintf(d.w, "%-8s %-12s %s\n", mark, label, fmt.Sprintf(format, a...))
}

func (d *doctor) ok(label, format string, a ...any) { d.say("ok", label, format, a...) }

func (d *doctor) note(label, format string, a ...any) {
	d.notes++
	d.say("note", label, format, a...)
}

func (d *doctor) problem(label, format string, a ...any) {
	d.problems++
	d.say("problem", label, format, a...)
}

// count is n of a thing, one or many.
func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// cant says why d couldn't look at something, and, on a server, where it
// wasn't allowed to, how to.
func (d *doctor) cant(err error) string {
	if errors.Is(err, fs.ErrPermission) && runtime.GOOS == "linux" && os.Geteuid() != 0 {
		return err.Error() + ": sudo swarble doctor checks it"
	}
	return err.Error()
}

// asAgent is command as it runs as the user that runs agents, as Settings →
// AI says it.
func (d *doctor) asAgent(command string) string {
	switch {
	case d.docker:
		return "docker compose exec swarble " + command
	case d.agent != nil:
		return "sudo -u " + d.agent.Name + " -H " + command
	}
	return command
}

// volumeCopy is where runner key's own installer put it in Swarble's
// volume, with the files it keeps beside it, as one string of paths; "" if
// it isn't there.
func (d *doctor) volumeCopy(key string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	bin := filepath.Join(home, ".local", "bin", key)
	if _, err := os.Lstat(bin); err != nil {
		return ""
	}
	if key == models.RunnerClaude {
		return bin + " " + filepath.Join(home, ".local", "share", "claude")
	}
	return bin
}

// installCmd installs a runner as the user that runs agents: its install
// script, piped to shell. In Docker, it goes in the volume.
func (d *doctor) installCmd(script, shell string) string {
	switch {
	case d.docker:
		return "docker compose exec swarble sh -c 'curl -fsSL " + script + " | " + shell + "'"
	case d.agent != nil:
		return "curl -fsSL " + script + " | sudo -u " + d.agent.Name + " -H " + shell
	}
	return "curl -fsSL " + script + " | " + shell
}

// command checks that swarble is a command in this terminal.
func (d *doctor) command() {
	path, err := exec.LookPath("swarble")
	switch {
	case err == nil:
		d.ok("Command", "swarble is %s", path)
	case runtime.GOOS == "darwin":
		d.note("Command", "swarble isn't on this terminal's PATH: add %s to it, to type swarble", binFolder())
	default:
		d.note("Command", "swarble isn't on this terminal's PATH")
	}
}

// settings checks the settings file, and each setting in it.
func (d *doctor) settings(err error) {
	file := d.run.configFile()
	if err != nil {
		d.problem("Settings", "%s", d.cant(err))
		return
	}
	about := file
	if _, err := os.Stat(file); err != nil {
		about = "the defaults: there is no " + file
	}
	var given []string
	for _, a := range d.run.args {
		if strings.HasPrefix(a, "-") {
			given = append(given, a)
		}
	}
	if len(given) > 0 {
		about += ", and the service's flags " + strings.Join(given, " ")
	}
	d.ok("Settings", "%s", about)
	for _, s := range settings {
		if s.key == "claude" || s.key == "opencode" || s.key == "codex" {
			continue // the runners' checks say
		}
		if v := *s.field(&d.c); v != "" {
			if err := check(s.key, v); err != nil {
				d.problem("Settings", "%s is %s: %v", s.key, v, err)
			}
		}
	}
}

// dataFolder checks the data folder: that it is there, Swarble's and its
// alone. It reports whether there is one to look in.
func (d *doctor) dataFolder() bool {
	dir := d.c.dataDir()
	info, err := os.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		d.note("Data folder", "%s isn't there yet: Swarble makes it when it first runs", dir)
		return false
	case err != nil:
		d.problem("Data folder", "%s", d.cant(err))
		return false
	case !info.IsDir():
		d.problem("Data folder", "%s isn't a folder", dir)
		return false
	}
	if owner := ownerOf(info); owner != d.uid {
		d.problem("Data folder", "%s is %s's, and Swarble runs as %s: chown -R %s %s", dir, userName(owner), d.who, d.who, dir)
		return true
	}
	if d.self && syscall.Access(dir, 2 /* W_OK */) != nil {
		d.problem("Data folder", "Swarble can't write in %s: chmod u+rwx %s", dir, dir)
		return true
	}
	// The agent user, on a server, passes through it; nobody else may.
	mode, want := info.Mode().Perm(), "700"
	if d.c.AgentUser != "" {
		want = "710"
	}
	if mode&0o007 != 0 || (mode&0o040 != 0 && want == "700") {
		d.note("Data folder", "%s: others on this computer can look in it (%s): chmod %s %s", dir, mode, want, dir)
		return true
	}
	d.ok("Data folder", "%s, %s's alone", dir, d.who)
	return true
}

// organizations calls check with the folder of each organization: the data
// folder, the home organization's, then each in orgs/.
func (d *doctor) organizations(check func(folder string)) {
	dir := d.c.dataDir()
	check(dir)
	entries, _ := os.ReadDir(filepath.Join(dir, models.OrgsFolder))
	for _, e := range entries {
		if e.IsDir() {
			check(filepath.Join(dir, models.OrgsFolder, e.Name()))
		}
	}
}

// database checks the database in folder: that it opens, read-only, and
// that this swarble knows its schema. It reports whether there is one.
func (d *doctor) database(folder string) bool {
	path := filepath.Join(folder, "swarble.db")
	_, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if _, err := os.Stat(filepath.Join(folder, "runs.db")); err == nil {
			d.note("Database", "%s is of an earlier Swarble: Swarble names it swarble.db when it starts", filepath.Join(folder, "runs.db"))
			return true
		}
		d.note("Database", "there is none in %s yet: Swarble makes it when it first runs", folder)
		return false
	case err != nil:
		d.problem("Database", "%s", d.cant(err))
		return true
	}
	schema, err := schemaOf(path)
	if err != nil {
		d.problem("Database", "%s can't be read: %s", path, d.cant(err))
		return true
	}
	if d.schema == 0 {
		d.schema, _ = buildSchema()
	}
	switch {
	case d.schema != 0 && schema > d.schema:
		d.problem("Database", "%s is of a newer Swarble (schema %d; this one knows %d), which this one won't open: swarble update", path, schema, d.schema)
	case schema < d.schema:
		d.note("Database", "%s is of an older Swarble (schema %d): this one brings it to %d when it starts", path, schema, d.schema)
	default:
		d.ok("Database", "%s, schema %d", path, schema)
	}
	return true
}

// schemaOf returns the schema of the database at path: how many of the
// store's migrations it has had (its user_version). It opens it read-only,
// and writes nothing, not even beside it. With a -wal file and its -shm
// index, as Swarble leaves them, it reads what the -wal holds too, through
// an index of its own (readonly_shm). Without them, the file is all there
// is: it opens it as immutable, which makes no -wal or -shm files. (A -wal
// without its index it leaves out: Swarble reads it when it starts.)
func schemaOf(path string) (int, error) {
	uri := "file:" + (&url.URL{Path: path}).EscapedPath() + "?mode=ro"
	_, wal := os.Stat(path + "-wal")
	_, shm := os.Stat(path + "-shm")
	if wal == nil && shm == nil {
		uri += "&readonly_shm=1"
	} else {
		uri += "&immutable=1"
	}
	db, err := sql.Open("sqlite", uri)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	var schema int
	err = db.QueryRow("PRAGMA user_version").Scan(&schema)
	return schema, err
}

// buildSchema returns the schema this swarble builds.
func buildSchema() (int, error) { return store.Schema(), nil }

// secretKey checks the key in folder that encrypts the API keys, secrets and
// tokens: that it is there if a database is, and Swarble's alone.
func (d *doctor) secretKey(folder string, database bool) {
	path := filepath.Join(folder, "secret.key")
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist) && database:
		d.problem("secret.key", "%s is missing: Swarble makes a new one when it starts, and then can't read the API keys, secrets and tokens "+
			"the database keeps. Put it back from a backup first", path)
	case errors.Is(err, fs.ErrNotExist):
		d.note("secret.key", "there is none in %s yet: Swarble makes it when it first runs", folder)
	case err != nil:
		d.problem("secret.key", "%s", d.cant(err))
	case info.Size() != 32:
		d.problem("secret.key", "%s holds %d bytes, not 32, and Swarble won't start with it: put it back from a backup", path, info.Size())
	case ownerOf(info) != d.uid:
		d.problem("secret.key", "%s is %s's, and Swarble runs as %s: chown %s %s", path, userName(ownerOf(info)), d.who, d.who, path)
	case info.Mode().Perm()&0o077 != 0:
		d.problem("secret.key", "others on this computer can read %s (%s): chmod 600 %s", path, info.Mode().Perm(), path)
	default:
		d.ok("secret.key", "%s, readable by %s only", path, d.who)
	}
}

// files checks the folder of the company's files.
func (d *doctor) files() {
	dir := d.c.filesDir()
	info, err := os.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		d.note("Files", "%s isn't there yet: Swarble makes it when it first runs", dir)
	case err != nil:
		d.problem("Files", "%s", d.cant(err))
	case !info.IsDir():
		d.problem("Files", "%s isn't a folder", dir)
	case d.self && syscall.Access(dir, 2 /* W_OK */) != nil:
		d.problem("Files", "Swarble can't write in %s: chmod u+rwx %s", dir, dir)
	default:
		d.ok("Files", "%s", dir)
	}
}

// agentUser checks the user that runs agents, if Swarble has one: that it
// is there, and can reach the agents' folders, the workspaces and the
// company's files, as install.sh lets it.
func (d *doctor) agentUser() {
	name := d.c.AgentUser
	if name == "" {
		if runtime.GOOS == "linux" && !d.docker {
			d.note("Agent user", "none: agents run as %s, as Swarble does, and can read its data. install.sh makes a user for them, swarble-agent", d.who)
		}
		return
	}
	account, err := runner.LookupAccount(name)
	switch {
	case err != nil && runtime.GOOS != "linux":
		d.problem("Agent user", "agent-user is %s, and Swarble won't start with it: %v (swarble config unset agent-user)", name, err)
		return
	case err != nil:
		d.problem("Agent user", "agent-user is %s, and Swarble won't start with it: %v", name, err)
		return
	case account == nil:
		d.note("Agent user", "%s is the user that runs this: agents run as Swarble does", name)
		return
	}
	d.agent = account
	data := d.c.dataDir()
	var wrong []string
	for _, f := range []struct {
		path string
		need fs.FileMode // what its group may do in it
	}{
		{data, 0o010},
		{filepath.Join(data, "agents"), 0o050},
		{filepath.Join(data, "workspaces"), 0o070},
		{d.c.filesDir(), 0o070},
	} {
		info, err := os.Stat(f.path)
		if err != nil {
			continue
		}
		if groupOf(info) != int(account.GID) || info.Mode().Perm()&f.need != f.need {
			wrong = append(wrong, f.path)
		}
	}
	if len(wrong) > 0 {
		d.problem("Agent user", "%s can't reach %s as install.sh lets it: running install.sh again sets them right, and keeps the data", name, strings.Join(wrong, ", "))
		return
	}
	d.ok("Agent user", "agents run as %s, who reaches the agents' folders, the workspaces and the company's files, and nothing else of Swarble's", name)
}

// disk checks the room left where the data folder is, for workspaces and
// code repositories.
func (d *doctor) disk() {
	dir := d.c.dataDir()
	for {
		if _, err := os.Stat(dir); err == nil || dir == filepath.Dir(dir) {
			break
		}
		dir = filepath.Dir(dir)
	}
	var fs syscall.Statfs_t
	if err := syscall.Statfs(dir, &fs); err != nil {
		d.note("Disk", "couldn't tell the room left in %s: %v", dir, err)
		return
	}
	gb := float64(uint64(fs.Bavail)*uint64(fs.Bsize)) / (1 << 30)
	switch {
	case gb < 2:
		d.problem("Disk", "%.1f GB free in %s: agents can't clone or build much", gb, dir)
	case gb < 10:
		d.note("Disk", "%.1f GB free in %s", gb, dir)
	default:
		d.ok("Disk", "%.0f GB free in %s", gb, dir)
	}
}

// runners checks Claude Code, opencode and Codex, as the user that runs
// agents: installed, their version, and signed in by themselves. One of
// them is enough: Swarble finds another once it is installed.
func (d *doctor) runners(ctx context.Context) {
	claude, opencode, codex := runner.NewClaude(expand(d.c.Claude)), runner.NewOpenCode(expand(d.c.OpenCode)), runner.NewCodex(expand(d.c.Codex))
	some := claude.Path() != "" || opencode.Path() != "" || codex.Path() != ""
	// Codex signs in in a browser; on a server or in Docker, with a code.
	codexLogin := "codex login"
	if d.docker || d.agent != nil {
		codexLogin += " --device-auth"
	}
	for _, r := range []struct {
		name, key, setting, login string
		rn                        runner.Runner
	}{
		{"Claude Code", "claude", d.c.Claude, "claude auth login", claude},
		{"opencode", "opencode", d.c.OpenCode, "opencode auth login", opencode},
		{"Codex", "codex", d.c.Codex, codexLogin, codex},
	} {
		info, _ := models.RunnerByID(r.key)
		// How to install it. Swarble's Docker image comes with all three:
		// one missing there is an image built some other way.
		howTo := fmt.Sprintf("install it with Install on Settings → AI, or in a terminal (%s)", d.installCmd(info.InstallScript, info.InstallShell))
		path := r.rn.Path()
		_, statErr := os.Stat(expand(r.setting))
		switch {
		case path == "" && r.setting != "" && errors.Is(statErr, fs.ErrPermission):
			d.note(r.name, "%s", d.cant(statErr))
			continue
		case path == "" && r.setting != "" && !errors.Is(statErr, fs.ErrNotExist):
			d.problem(r.name, "%s is %s, which isn't a program: install it there, or swarble config unset %s", r.key, r.setting, r.key)
			continue
		// Nothing at its setting yet is a runner not installed: install.sh
		// sets where its installer puts it, for when it is.
		case path == "" && !some:
			d.problem(r.name, "isn't installed, and neither is another runner, so agents can't run: to run them on this one, %s", howTo)
			continue
		case path == "":
			d.note(r.name, "isn't installed: to run agents on it, %s", howTo)
			continue
		case d.agent != nil && os.Geteuid() != 0:
			d.note(r.name, "%s: sudo swarble doctor checks its version and sign-in, as %s", path, d.agent.Name)
			continue
		}
		// In Docker, the image's comes before one installed in the volume
		// before the image had it, which then only takes room.
		where := path
		if d.docker && !runner.InHome(path) {
			where += ", in Swarble's image"
			if old := d.volumeCopy(r.key); old != "" {
				d.note(r.name, "a copy installed in the volume isn't used, as the image's comes first. It can go: docker compose exec swarble rm -rf %s", old)
			}
		}
		st := r.rn.Check(ctx, d.agent)
		switch {
		case st.Version == "":
			d.problem(r.name, "%s doesn't run: %s --version fails", path, path)
		case info.SignIn == nil:
			// opencode: the company's keys, or Ollama, from Settings → AI.
			d.ok(r.name, "%s at %s: its agents think with Gemini, with the company's Google key, or with open models on Ollama, as Settings → AI sets them up", st.Version, where)
		case len(st.SignedIn) > 0:
			d.ok(r.name, "%s at %s, signed in: %s", st.Version, where, st.Account)
		default:
			d.note(r.name, "%s at %s, not signed in by itself: its agents think with the company's API key, if an admin added one in Settings → AI; or sign it in, with Sign in on that page or in a terminal (%s)",
				st.Version, where, d.asAgent(r.login))
		}
	}
}

// sandbox checks, on Linux, for what Claude Code's sandbox needs.
func (d *doctor) sandbox() {
	if runtime.GOOS != "linux" || d.docker {
		return
	}
	var missing []string
	for _, p := range []string{"bwrap", "socat"} {
		if _, err := exec.LookPath(p); err != nil {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		d.problem("Sandbox", "Claude Code's sandbox needs bubblewrap and socat, and %s isn't here: install them (sudo apt install bubblewrap socat, or dnf)", strings.Join(missing, " and "))
		return
	}
	d.ok("Sandbox", "bubblewrap and socat, for Claude Code's sandbox")
}

// codexSandbox checks, on Linux, that Codex's sandbox starts, as the user
// that runs agents: Codex reads files with commands, so without it, its
// agents do nothing while commands run in a sandbox.
func (d *doctor) codexSandbox(ctx context.Context) {
	codex := runner.NewCodex(expand(d.c.Codex))
	if runtime.GOOS != "linux" || codex.Path() == "" || (d.agent != nil && os.Geteuid() != 0) {
		return
	}
	problem := codex.SandboxProblem(ctx, d.agent)
	switch {
	case problem == "":
		d.ok("Sandbox", "Codex's starts")
	case d.docker:
		d.problem("Sandbox", "Codex's can't start in this container (%s): Codex's agents can't run commands, nor read files, while commands run in a sandbox. "+
			"Run the container with security_opt seccomp:unconfined, as Swarble's compose.yaml does, or let commands run without a sandbox in Settings → Access", problem)
	default:
		d.problem("Sandbox", "Codex's can't start (%s): Codex's agents can't run commands, nor read files, while commands run in a sandbox. "+
			"Let bubblewrap make user namespaces here, or let commands run without a sandbox in Settings → Access", problem)
	}
}

// versionPattern finds the version in what a program's --version prints.
var versionPattern = regexp.MustCompile(`\d+\.\d+(\.\d+)?`)

// git checks for git, which agents' code repositories need.
func (d *doctor) git() {
	path, err := exec.LookPath("git")
	install := "sudo apt install git, or dnf"
	if runtime.GOOS == "darwin" {
		install = "xcode-select --install"
	}
	switch {
	case err != nil:
		d.note("git", "isn't installed, so agents can't work on code repositories: install it (%s)", install)
		return
	case runtime.GOOS == "darwin" && path == "/usr/bin/git" && exec.Command("xcode-select", "-p").Run() != nil:
		// Without them, /usr/bin/git only offers to install them.
		d.note("git", "needs Apple's command line tools, which aren't installed: %s", install)
		return
	}
	out, err := exec.Command(path, "--version").Output()
	if err != nil {
		d.note("git", "%s doesn't run: %v", path, err)
		return
	}
	d.ok("git", "%s at %s", versionPattern.FindString(string(out)), path)
}

// browser checks for what the browser agents may use needs: Node.js and
// Google Chrome.
func (d *doctor) browser() {
	p := strings.TrimSuffix(runner.BrowserProblem("en"), ".") // the terminal's words are English
	switch {
	case p == "":
		d.ok("Browser", "Node.js (npx) and Google Chrome, for agents allowed a browser")
	case d.docker:
		d.note("Browser", "%s: an image built with WITH_CHROME=true has it (the build: lines in compose.yaml, amd64 only)", p)
	default:
		d.note("Browser", "agents can't use a browser: %s", p)
	}
}

// service checks the background service: installed, running, and running
// this swarble, exe. up says whether Swarble answers. It reports whether the
// service runs.
func (d *doctor) service(exe string, up bool) bool {
	if d.docker {
		d.ok("Service", "Swarble runs in Docker: the container is its service")
		return up
	}
	svc, err := newService()
	if err != nil {
		d.note("Service", "%v", err)
		return false
	}
	start := "swarble start"
	if runtime.GOOS == "linux" {
		start = "sudo swarble start"
	}
	switch {
	case !svc.installed() && runtime.GOOS == "linux":
		d.note("Service", "isn't installed: install.sh installs Swarble as a systemd service")
		return false
	case !svc.installed():
		d.note("Service", "isn't installed: swarble install runs Swarble in the background, from when you log in")
		return false
	}
	pid := svc.pid()
	switch {
	case pid > 0:
		d.ok("Service", "running (process %d), as %s", pid, svc.file())
	case up:
		d.note("Service", "%s isn't running, and Swarble answers at %s: it runs some other way, like swarble serve", svc.file(), d.c.url())
	default:
		d.problem("Service", "%s is installed, but isn't running: %s starts it, and swarble logs says why it stopped", svc.file(), start)
	}
	if d.run.bin != "" && exe != "" && !sameFile(d.run.bin, exe) {
		d.note("Service", "it runs %s, not this swarble", d.run.bin)
	}
	if runtime.GOOS == "linux" {
		d.updater()
	}
	return pid > 0
}

// updater checks the swarble-update service, which installs a release when
// an admin asks for one in Settings → Updates, on a server.
func (d *doctor) updater() {
	if updaterFolder(d.c.dataDir()) == "" {
		d.note("Updates", "Settings → Updates can't install a new release itself here: sudo swarble update does it. "+
			"Running install.sh again once makes the service that lets it")
		return
	}
	out, _ := exec.Command("systemctl", "is-active", "swarble-update.path").Output()
	if strings.TrimSpace(string(out)) != "active" {
		d.problem("Updates", "swarble-update.path isn't running, so Settings → Updates can't install a new release: sudo systemctl enable --now swarble-update.path")
		return
	}
	d.ok("Updates", "Settings → Updates installs a new release itself, through the swarble-update service")
}

// address checks that Swarble answers where it serves, and is set up.
func (d *doctor) address(st state, up, running bool) {
	url := d.c.url()
	switch {
	case up && st.SetupNeeded:
		d.note("Address", "%s answers, but Swarble isn't set up yet: set it up now (swarble setup, or open it; from another computer, it asks for the setup code in its data folder)", url)
	case up:
		d.ok("Address", "%s answers: the Swarble of %s", url, st.Company)
	case running:
		d.problem("Address", "the service runs, but nothing answers at %s: swarble logs says why", url)
	default:
		d.problem("Address", "nothing answers at %s: Swarble isn't running there", url)
	}
}

// ownerOf and groupOf are the user and the group that own a file.
func ownerOf(info fs.FileInfo) int {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return int(st.Uid)
	}
	return -1
}

func groupOf(info fs.FileInfo) int {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return int(st.Gid)
	}
	return -1
}

// userName is the name of the user uid, or its number.
func userName(uid int) string {
	if u, err := user.LookupId(strconv.Itoa(uid)); err == nil {
		return u.Username
	}
	return strconv.Itoa(uid)
}
