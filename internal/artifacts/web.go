package artifacts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
)

// A web source is fetched with GET, as the page's sources say, under the
// web rules agents have here (models.Access): none if agents may not read
// the web, only the sites they may read if those are listed. Never an
// address of this computer or of a private network, whatever the name
// that leads there: Swarble, its integrations' tools and the company's
// other machines are there.

// webTime is how long an address has to answer.
const webTime = 20 * time.Second

// maxRedirects is how many times an address may send Swarble on.
const maxRedirects = 5

// reachable reports whether a page's source may connect to ip. Tests let
// it reach their servers on this computer.
var reachable = isPublic

// blocked are networks that aren't the public internet, beside those
// netip tells (see isPublic).
var blocked = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // shared address space: carriers' and VPNs' (Tailscale)
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2001:db8::/32"),
}

// isPublic reports whether ip is an address of the public internet: not
// this computer's, nor of a private or local network.
func isPublic(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, p := range blocked {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// newTransport returns how web sources connect: to public addresses only,
// checked as each connection is made, so that a name can't lead elsewhere
// after it was looked up; and through no proxy, which would connect for it.
func newTransport() *http.Transport {
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(network, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip, err := netip.ParseAddr(host)
			if err != nil || !reachable(ip) {
				return fmt.Errorf("%s is an address of this computer or of a private network, which pages may not reach", host)
			}
			return nil
		},
	}
	return &http.Transport{
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: webTime,
		MaxIdleConns:          20,
		IdleConnTimeout:       time.Minute,
	}
}

// web fetches the address of src, for agent.
func (f *Fetcher) web(ctx context.Context, src models.Source, agent models.Agent) (json.RawMessage, error) {
	access, err := f.store.Access(ctx)
	if err != nil {
		return nil, err
	}
	if !access.Web {
		return nil, i18n.Errorf("agents may not read the web on this computer, so pages may not either: an admin allows it in Settings → Computer access")
	}
	fill, err := f.secrets(ctx, agent)
	if err != nil {
		return nil, err
	}
	address, err := fill(src.URL, url.QueryEscape)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(address)
	if err != nil {
		return nil, i18n.Errorf("%s isn't an address", src.URL)
	}
	if err := allowed(u, access.Sites); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, i18n.Errorf("%s isn't an address", src.URL)
	}
	req.Header.Set("User-Agent", "Swarble")
	req.Header.Set("Accept", "application/json, application/rss+xml, application/atom+xml, text/*;q=0.9, */*;q=0.8")
	for k, v := range src.Headers {
		if v, err = fill(v, nil); err != nil {
			return nil, err
		}
		req.Header.Set(k, v)
	}
	client := &http.Client{
		Transport: f.transport,
		Timeout:   webTime,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects {
				return i18n.Errorf("it sent Swarble on too many times")
			}
			return allowed(r.URL, access.Sites)
		},
	}
	res, err := client.Do(req)
	if err != nil {
		// Without the address, which may hold a secret.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, i18n.Errorf("%s couldn't be fetched: %v", src.URL, err)
	}
	defer res.Body.Close()
	b, err := readAll(res.Body)
	if err != nil {
		return nil, i18n.Errorf("%s: %w", src.URL, err)
	}
	if res.StatusCode >= 400 {
		if text := strings.TrimSpace(string(b)); text != "" && utf8.ValidString(text) {
			return nil, i18n.Errorf("%s answered %s: %s", u.Host, res.Status, cut(text, 300))
		}
		return nil, i18n.Errorf("%s answered %s", u.Host, res.Status)
	}
	data, err := decode(b, res.Header.Get("Content-Type"), u.Path)
	if err != nil {
		return nil, i18n.Errorf("%s: %w", src.URL, err)
	}
	return data, nil
}

// secrets returns what fills the secrets of agent that a web source names
// (${NAME}) into text, with escape applied to each value if it isn't nil.
func (f *Fetcher) secrets(ctx context.Context, agent models.Agent) (func(text string, escape func(string) string) (string, error), error) {
	list, err := f.store.SecretValues(ctx, agent.Secrets)
	if err != nil {
		return nil, err
	}
	return func(text string, escape func(string) string) (string, error) {
		var missing error
		out := models.SecretRef.ReplaceAllStringFunc(text, func(ref string) string {
			name := models.SecretRef.FindStringSubmatch(ref)[1]
			for _, sec := range list {
				if sec.Name != name {
					continue
				}
				if sec.Missing && missing == nil {
					missing = i18n.Errorf("the secret %s has no value yet: an admin enters it in Settings → Secrets", name)
				}
				if escape != nil {
					return escape(sec.Value)
				}
				return sec.Value
			}
			if missing == nil {
				missing = i18n.Errorf("the agent has no secret %s: pick it on the agent's edit page, once an admin added it in Settings → Secrets", name)
			}
			return ""
		})
		return out, missing
	}, nil
}

// allowed checks that a page's source may fetch u, under the sites agents
// may read here: none listed means any. A site *.example.com is every site
// under example.com.
func allowed(u *url.URL, sites []string) error {
	if u.Scheme != "http" && u.Scheme != "https" {
		return i18n.Errorf("only addresses from http:// or https:// can be fetched, not %s:", u.Scheme)
	}
	if len(sites) == 0 {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	for _, site := range sites {
		if host == site || strings.HasPrefix(site, "*.") && strings.HasSuffix(host, site[1:]) {
			return nil
		}
	}
	return i18n.Errorf("agents may read only these sites here: %s, and %s isn't one: an admin can add it in Settings → Computer access", strings.Join(sites, ", "), host)
}

// cut returns s, cut to n characters at most.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}
