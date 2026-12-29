package server

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// sessionCookie is the cookie that keeps a browser signed in. It holds a
// random token; the store keeps only its hash.
const sessionCookie = "swarble_session"

// orgHeader names the organization a request is for (see models.Org): its
// ID. Without it, a request is for the home organization, the only one
// Swarble serves.
const orgHeader = "X-Swarble-Org"

// signedIn lets through only requests from someone signed in who is a
// member of the organization the request is for, and keeps who they are,
// with their role there, for the handlers (see currentUser).
func (s *server) signedIn(c *gin.Context) {
	u, err := s.sessionUser(c)
	if errors.Is(err, store.ErrNotFound) {
		writeError(c, http.StatusUnauthorized, "Sign in first.")
		return
	}
	if err != nil {
		fail(c, err)
		return
	}
	if org := c.GetHeader(orgHeader); org != "" && org != s.store.OrgID() {
		writeError(c, http.StatusNotFound, "There is no such organization here.")
		return
	}
	if u.Role == "" {
		writeError(c, http.StatusForbidden, "You aren't a member of this organization.")
		return
	}
	s.store.TouchUser(c.Request.Context(), u.ID)
	c.Set("user", u)
	c.Next()
}

// atLeast lets through only requests from someone whose role may do what
// role may (see models.Roles). It comes after signedIn.
func atLeast(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !models.RoleAtLeast(currentUser(c).Role, role) {
			onlyRole(c, role)
			return
		}
		c.Next()
	}
}

// onlyRole answers that only who may do what role may can do this.
func onlyRole(c *gin.Context, role string) {
	switch role {
	case models.RoleOwner:
		writeError(c, http.StatusForbidden, "Only an owner can do this.")
	case models.RoleAdmin:
		writeError(c, http.StatusForbidden, "Only an admin can do this.")
	case models.RoleEditor:
		writeError(c, http.StatusForbidden, "Only an editor or an admin can do this.")
	default:
		writeError(c, http.StatusForbidden, "Only a member can do this.")
	}
}

// can reports whether who made the request may do what role may.
func can(c *gin.Context, role string) bool { return models.RoleAtLeast(currentUser(c).Role, role) }

// sessionUser returns who the request's cookie signs in, or ErrNotFound.
func (s *server) sessionUser(c *gin.Context) (models.User, error) {
	token, err := c.Cookie(sessionCookie)
	if err != nil || token == "" {
		return models.User{}, store.ErrNotFound
	}
	return s.store.SessionUser(c.Request.Context(), token)
}

// currentUser returns who made the request, as signedIn found them.
func currentUser(c *gin.Context) models.User {
	u, _ := c.Get("user")
	user, _ := u.(models.User)
	return user
}

// setSessionCookie keeps the browser signed in with token; an empty token
// signs it out.
func setSessionCookie(c *gin.Context, token string) {
	maxAge := store.SessionLifetime / 1000
	if token == "" {
		maxAge = -1
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true, // the page's scripts never see it
		Secure:   isHTTPS(c.Request),
		SameSite: http.SameSiteLaxMode,
	})
}

// isHTTPS reports whether the browser reached Swarble over HTTPS: directly,
// or through a proxy of the company's that says so.
func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// securityHeaders tells browsers to keep Swarble's pages out of other
// sites' frames, and to take every file as the type it says it is.
func securityHeaders(c *gin.Context) {
	h := c.Writer.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "same-origin")
	// Over Swarble's own HTTPS (a domain's), browsers come back only so.
	if c.Request.TLS != nil {
		h.Set("Strict-Transport-Security", "max-age=31536000")
	}
	c.Next()
}

// limiter counts failed tries by address, so that nobody can guess a
// password by trying many: after maxTries in tryWindow, an address has to
// wait.
type limiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
}

const (
	maxTries  = 10
	tryWindow = 15 * time.Minute
)

func newLimiter() *limiter { return &limiter{failures: map[string][]time.Time{}} }

// blocked reports whether address addr has failed too often lately.
func (l *limiter) blocked(addr string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.recent(addr)) >= maxTries
}

// fail records a failed try from addr.
func (l *limiter) fail(addr string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failures[addr] = append(l.recent(addr), time.Now())
}

// reset forgets the failed tries of addr, which just succeeded.
func (l *limiter) reset(addr string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, addr)
}

// recent returns the failures of addr in the last tryWindow. Call it with
// l.mu held.
func (l *limiter) recent(addr string) []time.Time {
	times := l.failures[addr]
	for len(times) > 0 && time.Since(times[0]) > tryWindow {
		times = times[1:]
	}
	if len(times) == 0 {
		delete(l.failures, addr)
		return nil
	}
	l.failures[addr] = times
	return times
}
