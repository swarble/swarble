// Package artifacts fetches the data of the pages agents publish (see
// models.Artifact): what each of a page's sources gives, an address on the
// web, a tool of an integration or one of the company's files. Swarble does
// it itself, without the agent and without AI, when someone opens the page
// and its data is older than the page's refresh time, so that the page
// shows the same thing, up to date.
//
// This file keeps a page's data fresh (Fetcher.Data). sources.go fetches a
// source, and web.go an address on the web, under the web rules agents
// have here, never on this computer or its network.
package artifacts

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// Fetcher fetches the data of artifacts. Its methods are safe to call from
// many goroutines.
type Fetcher struct {
	store     *store.Store
	transport *http.Transport // for the web, with nothing of this computer's network in reach

	mu      sync.Mutex
	running map[int64]*refresh // the refreshes going now, by artifact
}

// refresh is a refresh of an artifact's data going on, which everyone who
// asks for that data meanwhile waits for.
type refresh struct {
	done chan struct{}
	data models.ArtifactData
	err  error
}

// New returns a Fetcher of the data of st's artifacts.
func New(st *store.Store) *Fetcher {
	return &Fetcher{store: st, transport: newTransport(), running: map[int64]*refresh{}}
}

// The times a refresh takes at most: all of an artifact's sources, and
// each one.
const (
	refreshTime = time.Minute
	sourceTime  = 30 * time.Second
)

// minRefresh is how old an artifact's data must be before someone asking
// for fresh data has it fetched again: the sources it comes from aren't
// asked more often than that.
var minRefresh = 10 * time.Second

// Data returns the data of artifact a, for its page: what its sources gave
// last, fetched again first if that is older than a's refresh time, is of
// another version of it, or if fresh asks so. Several asking at once wait
// for the same refresh. A source that couldn't be fetched keeps what it
// gave before, with why.
func (f *Fetcher) Data(ctx context.Context, a models.Artifact, fresh bool) (models.ArtifactData, error) {
	old, err := f.store.ArtifactData(ctx, a.ID)
	if err != nil {
		return models.ArtifactData{}, err
	}
	if len(a.Sources) == 0 {
		return models.ArtifactData{Version: a.Version, Sources: map[string]models.SourceData{}}, nil
	}
	age := time.Since(time.UnixMilli(old.RefreshedAt))
	if old.RefreshedAt > 0 && old.Version == a.Version {
		lasts := time.Duration(models.CleanRefresh(a.RefreshMinutes)) * time.Minute
		if age < minRefresh || !fresh && age < lasts {
			return old, nil
		}
	}

	f.mu.Lock()
	r, ok := f.running[a.ID]
	if !ok {
		r = &refresh{done: make(chan struct{})}
		f.running[a.ID] = r
		// Not on ctx: whoever asked may go, others may wait for it too.
		go func() {
			r.data, r.err = f.refresh(a, old)
			f.mu.Lock()
			delete(f.running, a.ID)
			f.mu.Unlock()
			close(r.done)
		}()
	}
	f.mu.Unlock()
	select {
	case <-r.done:
		return r.data, r.err
	case <-ctx.Done():
		return old, ctx.Err()
	}
}

// refresh fetches every source of artifact a, whose data was old, and keeps
// what they gave, with why a source couldn't be fetched in the company's
// language.
func (f *Fetcher) refresh(a models.Artifact, old models.ArtifactData) (models.ArtifactData, error) {
	ctx, cancel := context.WithTimeout(f.store.WithLanguage(context.Background()), refreshTime)
	defer cancel()
	agent := f.agent(ctx, a.AgentID)
	data := models.ArtifactData{Version: a.Version, RefreshedAt: time.Now().UnixMilli(), Sources: map[string]models.SourceData{}}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, src := range a.Sources {
		wg.Go(func() {
			got, err := f.Fetch(ctx, src, agent)
			d := models.SourceData{Data: got, FetchedAt: data.RefreshedAt}
			if err != nil {
				d = models.SourceData{Data: json.RawMessage("null"), Error: i18n.Text(i18n.Language(ctx), err)}
				if before, ok := old.Sources[src.Name]; ok && old.Version == a.Version {
					d.Data, d.FetchedAt = before.Data, before.FetchedAt
				}
			}
			mu.Lock()
			data.Sources[src.Name] = d
			mu.Unlock()
		})
	}
	wg.Wait()
	if err := f.store.SaveArtifactData(context.WithoutCancel(ctx), a.ID, data); err != nil {
		slog.Error("keep an artifact's data", "artifact", a.ID, "err", err)
	}
	return data, nil
}

// agent returns agent id, which published an artifact, for the tools of
// the integrations its sources use; one of that ID if it is gone.
func (f *Fetcher) agent(ctx context.Context, id string) models.Agent {
	if a, err := f.store.Agent(ctx, id); err == nil {
		return a
	}
	return models.Agent{ID: id, Name: "Swarble"}
}
