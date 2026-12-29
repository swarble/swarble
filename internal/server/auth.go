package server

import (
	"crypto/subtle"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"unicode"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// state answers GET /api/state: what the web UI needs to know before anyone
// signs in. Whether Swarble needs setting up, the company's name, its
// language (the code: the UI is in it) and the languages a company can
// pick, and who is signed in, if anyone.
func (s *server) state(c *gin.Context) {
	ctx := c.Request.Context()
	needed, err := s.store.SetupNeeded(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	company, err := s.store.Company(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	language, err := s.store.Language(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	var user *models.User
	if u, err := s.sessionUser(c); err == nil {
		user = &u
	}
	c.JSON(http.StatusOK, gin.H{
		"setup_needed": needed,
		"setup_code":   needed && s.needsSetupCode(c),
		"company":      company,
		"language":     language.Code,
		"languages":    models.Languages,
		"user":         user,
		"boot":         boot,
	})
}

// newUserInput is a new person, as they write themselves.
type newUserInput struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// read checks the input. If something is wrong, it answers the request and
// returns false.
func (in *newUserInput) read(c *gin.Context) (models.User, bool) {
	in.Name, in.Email = strings.TrimSpace(in.Name), strings.TrimSpace(in.Email)
	if err := models.CheckNewUser(in.Name, in.Email, in.Password); err != nil {
		writeErr(c, http.StatusBadRequest, err)
		return models.User{}, false
	}
	return models.User{Name: in.Name, Email: in.Email}, true
}

// setup answers POST /api/setup: it makes the owner ({company, language,
// name, email, password}) and signs them in. The company works in language,
// a code of GET /api/state's languages: without it, in the default one. It
// answers {user}.
func (s *server) setup(c *gin.Context) {
	var in struct {
		newUserInput
		Company   string `json:"company"`
		Language  string `json:"language"`
		SetupCode string `json:"setup_code"`
	}
	if !readJSON(c, &in) {
		return
	}
	// Whoever sets up a new Swarble owns it: from elsewhere than its own
	// computer, only someone who can read its log or its data folder.
	if s.needsSetupCode(c) {
		addr := c.ClientIP()
		if s.signIns.blocked(addr) {
			writeError(c, http.StatusTooManyRequests, "Too many tries. Wait 15 minutes, then try again.")
			return
		}
		if subtle.ConstantTimeCompare([]byte(normalCode(in.SetupCode)), []byte(normalCode(s.host.SetupCode))) != 1 {
			s.signIns.fail(addr)
			writeError(c, http.StatusForbidden, "The setup code isn’t right. Swarble wrote it in its log when it started, and in the file setup-code in its data folder.")
			return
		}
	}
	// There is no company's language yet: setup answers in the one picked.
	if l, ok := models.LanguageOf(in.Language); ok {
		c.Request = c.Request.WithContext(i18n.WithLanguage(c.Request.Context(), func() string { return l.Code }))
	}
	in.Company = strings.TrimSpace(in.Company)
	if in.Company == "" || len(in.Company) > models.MaxCompany {
		writeError(c, http.StatusBadRequest, "Write the company's name, in at most 100 characters.")
		return
	}
	if _, ok := models.LanguageOf(in.Language); in.Language != "" && !ok {
		writeError(c, http.StatusBadRequest, "Pick one of Swarble's languages.")
		return
	}
	u, ok := in.read(c)
	if !ok {
		return
	}
	u, err := s.store.Setup(c.Request.Context(), in.Company, in.Language, u, in.Password)
	if errors.Is(err, store.ErrSetupDone) {
		writeError(c, http.StatusConflict, "Swarble is set up already: sign in.")
		return
	}
	if err != nil {
		fail(c, err)
		return
	}
	if s.host.SetupCodeFile != "" {
		os.Remove(s.host.SetupCodeFile)
	}
	token, err := s.store.CreateSession(c.Request.Context(), u.ID)
	if err != nil {
		fail(c, err)
		return
	}
	setSessionCookie(c, token)
	c.JSON(http.StatusCreated, gin.H{"user": u})
}

// signIn answers POST /api/signin: it signs in whoever has the email and
// password in the body ({email, password}).
func (s *server) signIn(c *gin.Context) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSON(c, &in) {
		return
	}
	addr := c.ClientIP()
	if s.signIns.blocked(addr) {
		writeError(c, http.StatusTooManyRequests, "Too many tries. Wait 15 minutes, then try again.")
		return
	}
	u, err := s.store.CheckPassword(c.Request.Context(), in.Email, in.Password)
	if errors.Is(err, store.ErrNotFound) {
		s.signIns.fail(addr)
		writeError(c, http.StatusUnauthorized, "The email or the password is wrong.")
		return
	}
	if err != nil {
		fail(c, err)
		return
	}
	s.signIns.reset(addr)
	s.startSession(c, http.StatusOK, u)
}

// signOut answers POST /api/signout: the browser isn't signed in anymore.
func (s *server) signOut(c *gin.Context) {
	if token, err := c.Cookie(sessionCookie); err == nil {
		if err := s.store.DeleteSession(c.Request.Context(), token); err != nil {
			fail(c, err)
			return
		}
	}
	setSessionCookie(c, "")
	c.Status(http.StatusNoContent)
}

// getInvite answers GET /api/join/:token: the invite of the link, for the
// page that asks the person's name: {role, invited_by, company}.
func (s *server) getInvite(c *gin.Context) {
	in, err := s.store.Invite(c.Request.Context(), c.Param("token"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(c, http.StatusNotFound, "This invite link doesn't work anymore: ask an admin for a new one.")
		return
	}
	if err != nil {
		fail(c, err)
		return
	}
	company, err := s.store.Company(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"role": in.Role, "invited_by": in.InvitedBy, "company": company})
}

// join answers POST /api/join/:token: by the invite of the link, it adds the
// person in the body ({name, email, password}) and signs them in.
func (s *server) join(c *gin.Context) {
	var in newUserInput
	if !readJSON(c, &in) {
		return
	}
	u, ok := in.read(c)
	if !ok {
		return
	}
	u, err := s.store.AcceptInvite(c.Request.Context(), c.Param("token"), u, in.Password)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(c, http.StatusNotFound, "This invite link doesn't work anymore: ask an admin for a new one.")
		return
	case errors.Is(err, store.ErrExists):
		writeError(c, http.StatusConflict, "Someone has this email already. Sign in instead.")
		return
	case err != nil:
		fail(c, err)
		return
	}
	s.startSession(c, http.StatusCreated, u)
}

// startSession signs u in and answers with them.
func (s *server) startSession(c *gin.Context, status int, u models.User) {
	token, err := s.store.CreateSession(c.Request.Context(), u.ID)
	if err != nil {
		fail(c, err)
		return
	}
	setSessionCookie(c, token)
	c.JSON(status, u)
}

// needsSetupCode reports whether setting up Swarble from the request of c
// takes the setup code: it does unless the request comes from a browser on
// the computer Swarble runs on.
func (s *server) needsSetupCode(c *gin.Context) bool {
	return s.host.SetupCode != "" && !fromThisComputer(c.Request)
}

// fromThisComputer reports whether r comes from the computer Swarble runs
// on, to its local address: from a loopback address, for a loopback name.
// One through a proxy, or for a domain, doesn't; nor does one a page
// elsewhere makes by pointing a name of its own at this computer.
func fromThisComputer(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
		return false
	}
	name := r.Host
	if h, _, err := net.SplitHostPort(name); err == nil {
		name = h
	}
	name = strings.Trim(name, "[]")
	if strings.EqualFold(name, "localhost") {
		return true
	}
	ip := net.ParseIP(name)
	return ip != nil && ip.IsLoopback()
}

// normalCode is a setup code as Swarble compares it: upper case, without
// the spaces and dashes people type in it.
func normalCode(code string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' {
			return -1
		}
		return unicode.ToUpper(r)
	}, code)
}
