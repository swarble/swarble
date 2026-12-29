package cli

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/acme/autocert"

	"github.com/swarble/swarble/internal/integrations"
	"github.com/swarble/swarble/internal/runner"
	"github.com/swarble/swarble/internal/server"
	"github.com/swarble/swarble/internal/store"
	"github.com/swarble/swarble/internal/update"
)

// serveCmd runs Swarble in this terminal: the web UI and API, and the queue
// that runs agents, until Ctrl-C or SIGTERM. The background service runs
// this too.
func serveCmd(b Build, args []string) error {
	c, err := loadConfig()
	if err != nil {
		return err
	}
	fs := flags("serve", "Usage: swarble serve [flags]\n\nRuns Swarble in this terminal, until Ctrl-C. Each flag overrides its setting in "+configPath()+".")
	c.addFlags(fs, "addr", "domain", "data", "files", "claude", "opencode", "codex", "agent-user")
	if err := noArgs(fs, args); err != nil {
		return err
	}
	err = serve(b, c)
	if errors.Is(err, errRestart) {
		// serve has closed the database and the listeners: start afresh,
		// with the settings, and the binary, as they are now.
		return reexec()
	}
	return err
}

func serve(b Build, cfg Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	data := cfg.dataDir()
	st, err := store.Open(data, cfg.filesDir(), b.Templates)
	if err != nil {
		return err
	}
	defer st.Close()
	// What Swarble writes for people while it works (a run's failure, a
	// message to a chat) is in the company's language.
	ctx = st.WithLanguage(ctx)
	if n, err := st.FailUnfinishedRuns(ctx); err != nil {
		return err
	} else if n > 0 {
		slog.Warn("runs left running when Swarble stopped are marked failed", "runs", n)
	}

	var account *runner.Account
	if cfg.AgentUser != "" {
		if account, err = runner.LookupAccount(cfg.AgentUser); err != nil {
			return err
		}
	}
	// The runners: those not installed yet are found once they are.
	runners := []runner.Runner{runner.NewClaude(expand(cfg.Claude)), runner.NewOpenCode(expand(cfg.OpenCode)), runner.NewCodex(expand(cfg.Codex))}
	found := []any{}
	for _, rn := range runners {
		found = append(found, rn.ID(), rn.Path())
	}
	if !slices.ContainsFunc(runners, func(rn runner.Runner) bool { return rn.Path() != "" }) {
		slog.Warn("no runner was found: agents can't run until Claude Code, opencode or Codex is installed (see Settings → AI)")
	}
	queue := runner.NewQueue(st, runners, account)
	// Artifacts, which are off unless SWARBLE_ARTIFACTS=1 (see artifactsOn).
	arts := artifactsOn()
	queue.UseArtifacts(arts)
	// The modules, which are hidden unless SWARBLE_MODULES=1 (see
	// modulesFor): their tables are built now.
	mods := modulesFor(queue.Office())
	if err := queue.UseModules(ctx, mods); err != nil {
		return err
	}
	// The tools of agents' integrations, which runs reach on this computer
	// only, and the Telegram bots, which Swarble hears.
	tools, err := integrations.Listen()
	if err != nil {
		return err
	}
	defer tools.Close()
	queue.ServeIntegrations(tools)
	bots := integrations.NewBots(st)
	restart := make(chan struct{}, 1)
	// The program an update from the web UI replaces: none in Docker, where
	// a new image updates Swarble.
	docker, program, clone, image := os.Getenv("SWARBLE_DOCKER") != "", "", "", ""
	if docker {
		// The folder of compose.yaml: SWARBLE_COMPOSE, or SWARBLE_CLONE in
		// the compose.yaml of a clone that built its image.
		clone = cmp.Or(os.Getenv("SWARBLE_COMPOSE"), os.Getenv("SWARBLE_CLONE"))
		image = os.Getenv("SWARBLE_IMAGE")
	} else {
		program, _ = update.Program()
	}
	// On a Mac, Swarble for Mac may run it, and says where it is there.
	macApp := ""
	if runtime.GOOS == "darwin" {
		macApp = update.AppFile()
	}
	// A new Swarble asks whoever sets it up from elsewhere than this
	// computer for a code that only someone who can read its log or its
	// data folder has.
	setupCode, setupCodeFile, err := setupCode(ctx, st, data)
	if err != nil {
		return err
	}
	handler := server.New(st, queue, b.UI, server.Host{
		Restart: func() {
			select {
			case restart <- struct{}{}:
			default: // it restarts already
			}
		},
		Docker:    docker,
		Bots:      bots,
		Modules:   mods,
		Artifacts: arts,
		Version:   b.Version,
		Program:   program,
		MacApp:    macApp,
		Updater:   updaterFolder(data),
		Clone:     clone,
		Image:     image,

		SetupCode:     setupCode,
		SetupCodeFile: setupCodeFile,
	})

	servers, err := listen(cfg, data, handler)
	if err != nil {
		return err
	}
	// Check the runners now, so Settings → AI finds them checked.
	queue.Known(ctx)
	queueDone, botsDone := make(chan struct{}), make(chan struct{})
	go func() {
		queue.Run(ctx)
		close(queueDone)
	}()
	go func() {
		bots.Run(ctx)
		close(botsDone)
	}()

	url := cfg.url()
	slog.Info(fmt.Sprintf("Swarble is running at %s", url), append([]any{"version", b.Version, "data", data, "files", st.FilesFolder()}, found...)...)
	if needed, err := st.SetupNeeded(ctx); err != nil {
		return err
	} else if needed {
		// Whoever sets it up is its owner: from elsewhere than this
		// computer, with the setup code.
		slog.Info(fmt.Sprintf("Swarble isn't set up yet: open %s to set it up, or run swarble setup. Opened from another computer, it asks for the setup code %s, which is also in %s.", url, setupCode, setupCodeFile))
	}

	errs := make(chan error, len(servers))
	for _, s := range servers {
		go func() { errs <- s.serve() }()
	}
	restarting := false
	select {
	case <-ctx.Done():
	case err = <-errs: // serving failed by itself
	case <-restart:
		restarting = true
		slog.Info("Swarble restarts, as an admin asked")
	}
	stop() // the queue stops too
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, s := range servers {
		s.Shutdown(shutdown)
	}
	<-queueDone // the runs going have ended and been saved
	<-botsDone
	if restarting {
		return errRestart
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// httpServer is a server and how it serves: over HTTP or HTTPS.
type httpServer struct {
	*http.Server
	serve func() error
}

// listen starts listening where cfg says, and returns the servers to run on
// handler. HTTPS keeps its certificates in the data folder.
func listen(cfg Config, data string, handler http.Handler) ([]httpServer, error) {
	if cfg.Domain == "" {
		ln, err := net.Listen("tcp", cfg.addr())
		if errors.Is(err, syscall.EADDRINUSE) {
			return nil, fmt.Errorf("something else serves at %s already: Swarble's background service, maybe (swarble status says), or start it elsewhere with -addr", cfg.addr())
		}
		if err != nil {
			return nil, err
		}
		srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10}
		return []httpServer{{srv, func() error { return srv.Serve(ln) }}}, nil
	}

	// HTTPS on 443, with a certificate from Let's Encrypt, which it renews.
	// Port 80 answers Let's Encrypt's checks and sends browsers to HTTPS.
	certs := &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		HostPolicy: autocert.HostWhitelist(cfg.Domain),
		Cache:      autocert.DirCache(filepath.Join(data, "certs")),
	}
	tlsLn, err := net.Listen("tcp", ":443")
	if err != nil {
		return nil, fmt.Errorf("HTTPS needs port 443: %w", err)
	}
	httpLn, err := net.Listen("tcp", ":80")
	if err != nil {
		tlsLn.Close()
		return nil, fmt.Errorf("HTTPS needs port 80 too, for Let's Encrypt: %w", err)
	}
	secure := &http.Server{Handler: handler, TLSConfig: certs.TLSConfig(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10}
	plain := &http.Server{Handler: certs.HTTPHandler(nil), ReadHeaderTimeout: 10 * time.Second}
	return []httpServer{
		{secure, func() error { return secure.ServeTLS(tlsLn, "", "") }},
		{plain, func() error { return plain.Serve(httpLn) }},
	}, nil
}

// setupCode returns the setup code of a Swarble not set up yet, and the
// file in data that keeps it, which it makes the first time: ten letters
// and digits that can't be mistaken for one another, as XXXXX-XXXXX. A
// Swarble set up has none, and the file goes.
func setupCode(ctx context.Context, st *store.Store, data string) (string, string, error) {
	file := filepath.Join(data, "setup-code")
	needed, err := st.SetupNeeded(ctx)
	if err != nil {
		return "", "", err
	}
	if !needed {
		os.Remove(file)
		return "", "", nil
	}
	if b, err := os.ReadFile(file); err == nil && len(strings.TrimSpace(string(b))) >= 10 {
		return strings.TrimSpace(string(b)), file, nil
	}
	const letters = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	code := make([]byte, 0, 11)
	for i := 0; i < 10; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(letters))))
		if err != nil {
			return "", "", err
		}
		if i == 5 {
			code = append(code, '-')
		}
		code = append(code, letters[n.Int64()])
	}
	if err := os.WriteFile(file, append(code, '\n'), 0o600); err != nil {
		return "", "", err
	}
	return string(code), file, nil
}
