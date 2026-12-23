package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// updateCompany answers PUT /api/company: it renames the company ({name}).
func (s *server) updateCompany(c *gin.Context) {
	var in struct {
		Name string `json:"name"`
	}
	if !readJSON(c, &in) {
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > models.MaxCompany {
		writeError(c, http.StatusBadRequest, "Write the company's name, in at most 100 characters.")
		return
	}
	if err := s.store.SetCompany(c.Request.Context(), name); err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"company": name})
}

// reset answers POST /api/reset: once the admin types the company's name
// ({company}) and accepts that every one of the company's files goes too
// (delete_files), it stops every run and deletes everything Swarble keeps
// (see store.Reset). Everyone is signed out, and the next person to open
// Swarble sets it up again.
func (s *server) reset(c *gin.Context) {
	var in struct {
		Company     string `json:"company"`
		DeleteFiles bool   `json:"delete_files"` // the admin accepts that every one of the company's files goes too
	}
	if !readJSON(c, &in) {
		return
	}
	ctx := c.Request.Context()
	company, err := s.store.Company(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	if !strings.EqualFold(strings.TrimSpace(in.Company), company) {
		writeError(c, http.StatusBadRequest, "Type the company's name, "+company+", to confirm.")
		return
	}
	if !in.DeleteFiles {
		writeError(c, http.StatusBadRequest, "A reset deletes every one of the company's files too, in "+s.store.FilesFolder()+
			": accept that they go, or copy them elsewhere first.")
		return
	}
	if err := s.queue.WhileStopped(ctx, func() error { return s.store.Reset(ctx) }); err != nil {
		fail(c, err)
		return
	}
	s.models.forget()
	setSessionCookie(c, "")
	c.Status(http.StatusNoContent)
}

// updateMe answers PUT /api/me: the person signed in changes their name
// ({name}), their profile in the organization ({title, about}), their
// password ({password, current_password}), or several of them.
func (s *server) updateMe(c *gin.Context) {
	var in struct {
		Name            string  `json:"name"`
		Title           *string `json:"title"`
		About           *string `json:"about"`
		Password        string  `json:"password"`
		CurrentPassword string  `json:"current_password"`
	}
	if !readJSON(c, &in) {
		return
	}
	ctx, me := c.Request.Context(), currentUser(c)
	if in.Title != nil || in.About != nil {
		profile := me
		if in.Title != nil {
			profile.Title = *in.Title
		}
		if in.About != nil {
			profile.About = *in.About
		}
		if err := models.CheckProfile(profile.Title, profile.About); err != nil {
			writeError(c, http.StatusBadRequest, err.Error())
			return
		}
		u, err := s.store.SetProfile(ctx, me.ID, profile)
		if err != nil {
			fail(c, err)
			return
		}
		me = u
	}
	if in.Password != "" {
		if err := models.CheckPassword(in.Password); err != nil {
			writeError(c, http.StatusBadRequest, err.Error())
			return
		}
		if !s.checkOwnPassword(c, in.CurrentPassword) {
			return
		}
	}
	if name := strings.TrimSpace(in.Name); name != "" && name != me.Name {
		if err := models.CheckName(name); err != nil {
			writeError(c, http.StatusBadRequest, err.Error())
			return
		}
		u, err := s.store.SetName(ctx, me.ID, name)
		if err != nil {
			fail(c, err)
			return
		}
		me = u
	}
	if in.Password == "" {
		c.JSON(http.StatusOK, me)
		return
	}
	// A new password signs them out everywhere: this browser signs in again.
	if err := s.store.SetPassword(ctx, me.ID, in.Password); err != nil {
		fail(c, err)
		return
	}
	s.startSession(c, http.StatusOK, me)
}

// checkOwnPassword reports whether password is that of the person signed
// in. If it isn't, it answers the request and returns false. Wrong tries
// count, as at sign-in.
func (s *server) checkOwnPassword(c *gin.Context, password string) bool {
	addr := c.ClientIP()
	if s.signIns.blocked(addr) {
		writeError(c, http.StatusTooManyRequests, "Too many tries. Wait 15 minutes, then try again.")
		return false
	}
	_, err := s.store.CheckPassword(c.Request.Context(), currentUser(c).Email, password)
	if errors.Is(err, store.ErrNotFound) {
		s.signIns.fail(addr)
		writeError(c, http.StatusForbidden, "That isn't your password.")
		return false
	}
	if err != nil {
		fail(c, err)
		return false
	}
	return true
}
