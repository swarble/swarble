package server

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/module"
	"github.com/swarble/swarble/internal/store"
)

// listUsers answers GET /api/users: the members of the organization, by
// name, with their roles and profiles, for everyone: agents' questions and
// people's messages name them.
func (s *server) listUsers(c *gin.Context) {
	users, err := s.store.Users(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, users)
}

// updateUser answers PUT /api/users/:id: it gives the member the role, the
// title and what they say about themselves in the body ({role, title,
// about}), each that it has. Only an owner changes an owner, or makes one.
func (s *server) updateUser(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in struct {
		Role  *string `json:"role"`
		Title *string `json:"title"`
		About *string `json:"about"`
	}
	if !readJSON(c, &in) {
		return
	}
	ctx := c.Request.Context()
	u, err := s.store.User(ctx, id)
	if err != nil {
		fail(c, err)
		return
	}
	if !s.mayManage(c, u.Role, in.Role) {
		return
	}
	if in.Title != nil || in.About != nil {
		if in.Title != nil {
			u.Title = *in.Title
		}
		if in.About != nil {
			u.About = *in.About
		}
		if err := models.CheckProfile(u.Title, u.About); err != nil {
			writeError(c, http.StatusBadRequest, err.Error())
			return
		}
		if u, err = s.store.SetProfile(ctx, id, u); err != nil {
			fail(c, err)
			return
		}
	}
	if in.Role != nil && *in.Role != u.Role {
		u, err = s.store.SetRole(ctx, id, *in.Role)
		if errors.Is(err, store.ErrLastOwner) {
			writeError(c, http.StatusConflict, "The company needs an owner: make someone else an owner first.")
			return
		}
		if err != nil {
			fail(c, err)
			return
		}
	}
	c.JSON(http.StatusOK, u)
}

// mayManage checks that whoever made the request may change a member whose
// role is current, to role if it isn't nil: a role there is, and only an
// owner changes an owner, or makes one. If not, it answers the request and
// returns false.
func (s *server) mayManage(c *gin.Context, current string, role *string) bool {
	if role != nil && !models.ValidRole(*role) {
		writeError(c, http.StatusBadRequest, "A role is owner, admin, editor or user.")
		return false
	}
	if (current == models.RoleOwner || role != nil && *role == models.RoleOwner) && !can(c, models.RoleOwner) {
		writeError(c, http.StatusForbidden, "Only an owner can change an owner, or make someone an owner.")
		return false
	}
	return true
}

// deleteUser answers DELETE /api/users/:id: the member leaves the
// organization, and can't sign in anymore. Their runs stay. Only an owner
// removes an owner.
func (s *server) deleteUser(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	if id == currentUser(c).ID {
		writeError(c, http.StatusConflict, "You can't remove yourself: ask another admin.")
		return
	}
	u, err := s.store.User(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	if !s.mayManage(c, u.Role, nil) {
		return
	}
	err = s.store.DeleteUser(c.Request.Context(), id)
	if errors.Is(err, store.ErrLastOwner) {
		writeError(c, http.StatusConflict, "The company needs an owner.")
		return
	}
	if err != nil {
		fail(c, err)
		return
	}
	s.modules.Emit(c.Request.Context(), module.Event{Kind: module.UserDeleted, UserID: id})
	c.Status(http.StatusNoContent)
}

// listInvites answers GET /api/invites: the invite links nobody has used yet
// that still work, newest first.
func (s *server) listInvites(c *gin.Context) {
	invites, err := s.store.Invites(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, invites)
}

// createInvite answers POST /api/invites: it makes an invite link for a
// person to join with the role in the body ({role}), and answers {invite,
// token}. The token is in the link, and only this answer has it. Only an
// owner invites an owner.
func (s *server) createInvite(c *gin.Context) {
	var in struct {
		Role string `json:"role"`
	}
	if !readJSON(c, &in) {
		return
	}
	if !s.mayManage(c, "", &in.Role) {
		return
	}
	invite, token, err := s.store.CreateInvite(c.Request.Context(), in.Role, currentUser(c).ID)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"invite": invite, "token": token})
}

// cancelInvite answers DELETE /api/invites/:id: the link stops working.
func (s *server) cancelInvite(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	if err := s.store.CancelInvite(c.Request.Context(), id); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
