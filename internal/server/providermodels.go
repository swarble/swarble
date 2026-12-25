package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// Swarble asks an AI provider for its models, with the company's key: to
// check a key before it is saved, and to suggest models for agents. These
// are the only calls Swarble makes to a provider itself; runs call them
// through their runner.

// errKeyRefused means the provider refused the key.
var errKeyRefused = i18n.Errorf("the provider refused the key")

// askProvider is providerModels; the tests put a stand-in in its place.
var askProvider = providerModels

// providerClient calls the providers, and gives up on one that doesn't
// answer.
var providerClient = &http.Client{Timeout: 10 * time.Second}

// providerModels returns the models of provider p that agents can work with,
// asking it with key, or for a local provider, at address. Its error says
// what went wrong, for the people of the office, in their language with
// i18n.Text; it wraps errKeyRefused if the key is the trouble.
func providerModels(ctx context.Context, p models.Provider, key, address string) ([]string, error) {
	switch p.ID {
	case models.ProviderAnthropic:
		var res struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		err := getJSON(ctx, "https://api.anthropic.com/v1/models?limit=100", map[string]string{"x-api-key": key, "anthropic-version": "2023-06-01"}, &res)
		ids := []string{}
		for _, m := range res.Data {
			ids = append(ids, m.ID)
		}
		return ids, err
	case models.ProviderOpenAI:
		var res struct {
			Data []openAIModel `json:"data"`
		}
		err := getJSON(ctx, "https://api.openai.com/v1/models", map[string]string{"Authorization": "Bearer " + key}, &res)
		slices.SortFunc(res.Data, func(a, b openAIModel) int { return cmp.Compare(b.Created, a.Created) }) // the newest first
		ids := []string{}
		for _, m := range res.Data {
			if openAIChatModel(m.ID) {
				ids = append(ids, m.ID)
			}
		}
		return ids, err
	case models.ProviderGoogle:
		var res struct {
			Models []struct {
				Name    string   `json:"name"`
				Methods []string `json:"supportedGenerationMethods"`
			} `json:"models"`
		}
		err := getJSON(ctx, "https://generativelanguage.googleapis.com/v1beta/models?pageSize=200", map[string]string{"x-goog-api-key": key}, &res)
		ids := []string{}
		for _, m := range res.Models {
			id := strings.TrimPrefix(m.Name, "models/")
			if strings.HasPrefix(id, "gemini") && slices.Contains(m.Methods, "generateContent") {
				ids = append(ids, id)
			}
		}
		return ids, err
	case models.ProviderOllama:
		return ollamaModels(ctx, address)
	}
	return nil, i18n.Errorf("Swarble doesn't know %s", p.Name)
}

// openAIModel is a model in OpenAI's list.
type openAIModel struct {
	ID      string `json:"id"`
	Created int64  `json:"created"`
}

// ollamaModels returns the models of the Ollama at address, by asking it.
func ollamaModels(ctx context.Context, address string) ([]string, error) {
	var res struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	err := getJSON(ctx, strings.TrimRight(address, "/")+"/api/tags", nil, &res)
	names := []string{}
	for _, m := range res.Models {
		names = append(names, m.Name)
	}
	if err != nil {
		return names, i18n.Errorf("nothing answers at %s (%w)", address, err)
	}
	return names, nil
}

// openAIChatModel reports whether OpenAI's model id is one agents can work
// with: a GPT or o-series model, not one for speech, pictures or search.
func openAIChatModel(id string) bool {
	if !strings.HasPrefix(id, "gpt-") && !strings.HasPrefix(id, "o1") && !strings.HasPrefix(id, "o3") && !strings.HasPrefix(id, "o4") {
		return false
	}
	for _, not := range []string{"audio", "realtime", "tts", "transcribe", "image", "search", "embedding", "instruct"} {
		if strings.Contains(id, not) {
			return false
		}
	}
	return true
}

// getJSON reads the JSON at address, sent with headers, into v. A
// provider's error message comes back in the error.
func getJSON(ctx context.Context, address string, headers map[string]string, v any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return err
	}
	for k, val := range headers {
		req.Header.Set(k, val)
	}
	res, err := providerClient.Do(req)
	if urlErr := (*url.Error)(nil); errors.As(err, &urlErr) {
		return urlErr.Err // without the method and address, which the caller says
	}
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		msg := providerMessage(body)
		if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden ||
			(res.StatusCode == http.StatusBadRequest && strings.Contains(strings.ToLower(msg), "key")) {
			return i18n.Errorf("%w: %s", errKeyRefused, msg)
		}
		return i18n.Errorf("it answered %s: %s", res.Status, msg)
	}
	return json.Unmarshal(body, v)
}

// providerMessage returns the message of a provider's error, as Anthropic,
// OpenAI and Google write them: {"error": {"message": …}}.
func providerMessage(body []byte) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil && e.Error.Message != "" {
		return e.Error.Message
	}
	return strings.TrimSpace(string(body[:min(len(body), 300)]))
}

// modelCache keeps the models of each provider for a while, so that the
// agent form doesn't ask the provider each time it opens.
type modelCache struct {
	mu   sync.Mutex
	byID map[string]cachedModels
}

type cachedModels struct {
	models []string
	at     time.Time
}

// modelsFor is how long the cache keeps a provider's models.
const modelsFor = 10 * time.Minute

func newModelCache() *modelCache { return &modelCache{byID: map[string]cachedModels{}} }

// get returns provider id's models, if the cache has them still.
func (m *modelCache) get(id string) ([]string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.byID[id]
	return c.models, ok && time.Since(c.at) < modelsFor
}

// put keeps models as provider id's.
func (m *modelCache) put(id string, models []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.byID[id] = cachedModels{models, time.Now()}
}

// forget forgets provider id's models, or every provider's if ids is empty:
// its key or address changed.
func (m *modelCache) forget(ids ...string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(ids) == 0 {
		clear(m.byID)
	}
	for _, id := range ids {
		delete(m.byID, id)
	}
}
