package googleanalytics

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"
	googleauth "golang.org/x/oauth2/google"

	"github.com/swarble/swarble/internal/i18n"
)

// Google's addresses. Swarble only ever talks to these, never to one from
// a key file; tests point them elsewhere.
var (
	tokenURL = googleauth.JWTTokenURL
	dataURL  = "https://analyticsdata.googleapis.com/v1beta"
	adminURL = "https://analyticsadmin.googleapis.com/v1beta"
)

// scope lets the service account read Google Analytics, and nothing more.
const scope = "https://www.googleapis.com/auth/analytics.readonly"

// api is one of Google Analytics' two APIs, for what its errors say: its
// name as people know it, a brand that messages say as it is ("the %s"),
// and where to turn it on in the service account's project.
type api struct {
	name      string
	enableURL string
}

var (
	dataAPI  = api{"Google Analytics Data API", "https://console.cloud.google.com/apis/library/analyticsdata.googleapis.com"}
	adminAPI = api{"Google Analytics Admin API", "https://console.cloud.google.com/apis/library/analyticsadmin.googleapis.com"}
)

// Client reads Google Analytics as a service account.
type Client struct {
	account string
	hc      *http.Client
}

// NewClient is a client for the service account of key, its JSON key
// file. Its requests, and those for its tokens, go through hc (nil for one
// with a 30-second timeout).
func NewClient(key string, hc *http.Client) (*Client, error) {
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	cfg, err := googleauth.JWTConfigFromJSON([]byte(key), scope)
	if err != nil {
		return nil, i18n.Errorf("the service account key can't be read: choose its JSON key file, or paste all of it, in Swarble's Settings → Integrations")
	}
	cfg.TokenURL = tokenURL
	// The token source keeps its context for the tokens it fetches later.
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, hc)
	authed := oauth2.NewClient(ctx, cfg.TokenSource(ctx))
	authed.Timeout = hc.Timeout
	return &Client{account: cfg.Email, hc: authed}, nil
}

// Account is the service account's email.
func (c *Client) Account() string { return c.account }

// apiError is an answer of Google Analytics that isn't a success, as
// answerError reads it.
type apiError struct {
	api     api
	status  int
	reason  string // SERVICE_DISABLED, PERMISSION_DENIED, …
	message string
	account string
}

// said is e as people read it, in their language (see i18n.Errorf), and
// as agents read it, in English.
func (e *apiError) said() error {
	name := e.api.name
	msg := strings.TrimSuffix(cmp.Or(e.message, http.StatusText(e.status)), ".")
	switch {
	case e.reason == "SERVICE_DISABLED" || e.reason == "accessNotConfigured" || strings.Contains(e.message, "has not been used in project") ||
		strings.Contains(e.message, "it is disabled"):
		return i18n.Errorf("The %s isn't turned on in the service account's Google Cloud project: turn it on at %s, wait a minute and try "+
			"again.", name, e.api.enableURL)
	case e.status == http.StatusUnauthorized:
		return i18n.Errorf("Google rejected the service account key. It may have been deleted: make a new key and choose it in Swarble's Settings → Integrations.")
	case e.status == http.StatusTooManyRequests || e.reason == "RESOURCE_EXHAUSTED" || e.reason == "rateLimitExceeded":
		return i18n.Errorf("The %s's rate limit or the property's quota was reached (%s). Try again later.", name, msg)
	case e.status == http.StatusForbidden:
		return i18n.Errorf("The %s refused the service account %s: %s. Add it to the property in Google Analytics, under Admin → Property access "+
			"management, as a Viewer.", name, e.account, msg)
	case e.status == http.StatusNotFound:
		return i18n.Errorf("The %s found no such thing: %s.", name, msg)
	case e.status == http.StatusBadRequest:
		return i18n.Errorf("The %s refused the request: %s.", name, msg)
	}
	return i18n.Errorf("The %s answered %d: %s.", name, e.status, msg)
}

// do sends a request to u, of API a, with body as JSON (none if nil), and
// decodes the answer into out (unless nil). An answer that isn't a success
// is an error as apiError says it.
func (c *Client) do(ctx context.Context, a api, method, u string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.hc.Do(req)
	if err != nil {
		return transportError(a, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return i18n.Errorf("could not read the answer of the %s: %w", a.name, err)
	}
	if res.StatusCode >= 300 {
		return c.answerError(a, res.StatusCode, raw)
	}
	if out == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return i18n.Errorf("the answer of the %s can't be read: %v", a.name, err)
	}
	return nil
}

// transportError explains a request that got no answer: most often, a key
// Google no longer takes.
func transportError(a api, err error) error {
	var re *oauth2.RetrieveError
	if errors.As(err, &re) {
		// The JWT token source leaves Google's answer unread.
		var answer struct {
			Error       string `json:"error"`
			Description string `json:"error_description"`
		}
		json.Unmarshal(re.Body, &answer)
		why := cmp.Or(re.ErrorDescription, answer.Description, re.ErrorCode, answer.Error, "no reason given")
		return i18n.Errorf("Google rejected the service account key (%s). It may have been deleted or its service account disabled: "+
			"make a new key and choose it in Swarble's Settings → Integrations.", strings.TrimSuffix(why, "."))
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return i18n.Errorf("could not reach the %s: %w", a.name, err)
}

// answerError reads Google's error answer: {"error": {"code", "message",
// "status", "errors": [{"reason"}], "details": [{"reason"}]}}, and says it
// (see apiError.said).
func (c *Client) answerError(a api, status int, raw []byte) error {
	var b struct {
		Error struct {
			Message string `json:"message"`
			Status  string `json:"status"`
			Errors  []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
			Details []struct {
				Reason string `json:"reason"`
			} `json:"details"`
		} `json:"error"`
	}
	json.Unmarshal(raw, &b)
	e := &apiError{api: a, status: status, message: b.Error.Message, account: c.account}
	for _, d := range b.Error.Details {
		if d.Reason != "" {
			e.reason = d.Reason
			break
		}
	}
	if e.reason == "" && len(b.Error.Errors) > 0 {
		e.reason = b.Error.Errors[0].Reason
	}
	if e.reason == "" {
		e.reason = b.Error.Status
	}
	if e.message == "" {
		e.message = strings.TrimSpace(string(raw))
		if len(e.message) > 300 || strings.HasPrefix(e.message, "<") {
			e.message = http.StatusText(status)
		}
	}
	return e.said()
}
