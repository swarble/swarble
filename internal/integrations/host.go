package integrations

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/swarble/swarble/internal/integrations/mcp"
	"github.com/swarble/swarble/internal/models"
)

// Host serves the tools of the integrations to the runs of agents: each
// integration of a run is an MCP server at http://127.0.0.1:<port>/<run's
// key>/<server>, which the run's runner connects to. The key is new for
// each run, and nothing answers to it once the run has ended. The address
// is of this computer only: the agents run here.
type Host struct {
	srv  *http.Server
	base string // http://127.0.0.1:<port>

	mu   sync.Mutex
	runs map[string]map[string]mcp.Server // by key, then by server name
}

// Listen starts serving the tools of integrations to runs, on a port of
// this computer's loopback address that is free.
func Listen() (*Host, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("the integrations' tools can't be served: %w", err)
	}
	h := &Host{base: "http://" + ln.Addr().String(), runs: map[string]map[string]mcp.Server{}}
	h.srv = &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := h.srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			slog.Error("serving the integrations' tools stopped", "err", err)
		}
	}()
	return h, nil
}

// Close stops serving.
func (h *Host) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return h.srv.Shutdown(ctx)
}

// ServeHTTP answers a run's runner, for an MCP server of its run.
func (h *Host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key, name, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	h.mu.Lock()
	srv, ok := h.runs[key][name]
	h.mu.Unlock()
	if !ok || key == "" {
		http.NotFound(w, r)
		return
	}
	mcp.Handler(srv).ServeHTTP(w, r)
}

// Tools are the tools a run gets of its agent's integrations: an MCP
// server for each, by name, at its address; and what the agent is told of
// them, and of those it can't use now.
type Tools struct {
	Servers map[string]string // the MCP servers' addresses, by name
	Notes   []string
	close   func()
}

// Close stops serving the tools, once the run has ended.
func (t Tools) Close() {
	if t.close != nil {
		t.close()
	}
}

// Open serves the tools of integrations list to run, naming each MCP server
// after its integration's ID unless taken says another of the run's has
// that name. Close the Tools it returns when the run has ended.
func (h *Host) Open(list []models.Integration, run Run, taken func(name string) bool) Tools {
	t := Tools{Servers: map[string]string{}}
	servers := map[string]mcp.Server{}
	for _, in := range list {
		in = View("en", in) // for the agent: in English, as all it is told
		k := KindOf(in.Type)
		if k == nil || !in.Configured {
			t.Notes = append(t.Notes, brokenNote(k, in))
			continue
		}
		name := in.ID
		for n := 2; taken(name) || servers[name].Name != ""; n++ {
			name = fmt.Sprintf("%s-%d", in.ID, n)
		}
		srv, err := k.tools(in, run)
		if err != nil {
			in.Problem = err.Error()
			t.Notes = append(t.Notes, brokenNote(k, in))
			continue
		}
		servers[name] = srv
		t.Notes = append(t.Notes, k.note(in, name))
	}
	t.Add(h, servers)
	return t
}

// Add serves more MCP servers to the run of t, by name, as Open does: they
// stop with the others when t is closed.
func (t *Tools) Add(h *Host, servers map[string]mcp.Server) {
	if len(servers) == 0 {
		return
	}
	b := make([]byte, 24)
	rand.Read(b)
	key := hex.EncodeToString(b)
	h.mu.Lock()
	h.runs[key] = servers
	h.mu.Unlock()
	if t.Servers == nil {
		t.Servers = map[string]string{}
	}
	for name := range servers {
		t.Servers[name] = h.base + "/" + key + "/" + name
	}
	before := t.close
	t.close = func() {
		if before != nil {
			before()
		}
		h.mu.Lock()
		delete(h.runs, key)
		h.mu.Unlock()
		for _, srv := range servers {
			if srv.Close != nil {
				srv.Close()
			}
		}
	}
}

// brokenNote tells an agent that its integration in, of kind k, isn't
// working, so it has no tools for it.
func brokenNote(k *Kind, in models.Integration) string {
	kind := in.Type
	if k != nil {
		kind = k.Name
	}
	note := fmt.Sprintf("%s (%s): this integration is yours, but it isn't working, so you have no tools for it", in.Name, kind)
	if in.Problem != "" {
		note += " (" + strings.TrimSuffix(in.Problem, ".") + ")"
	}
	return note + ". If your task needs it, say so in your reply: an admin fixes it in Swarble's Settings → Integrations."
}
