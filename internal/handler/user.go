package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/middleware"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
)

type UserHandler struct {
	users    *repository.UserRepository
	groups   *repository.GroupRepository
	sessions auth.SessionStore
}

func NewUserHandler(users *repository.UserRepository, groups *repository.GroupRepository, sessions auth.SessionStore) *UserHandler {
	return &UserHandler{users: users, groups: groups, sessions: sessions}
}

type userResponse struct {
	models.User
	Groups []models.Group `json:"groups"`
}

func (h *UserHandler) List(c *gin.Context) {
	users, err := h.users.List()
	if err != nil {
		c.Error(internal(err))
		return
	}
	groups, err := h.groups.GroupsByUser()
	if err != nil {
		c.Error(internal(err))
		return
	}
	resp := make([]userResponse, len(users))
	for i, u := range users {
		resp[i] = userResponse{User: u, Groups: groups[u.ID]}
		if resp[i].Groups == nil {
			resp[i].Groups = []models.Group{}
		}
	}
	c.JSON(http.StatusOK, resp)
}

type updateUserRequest struct {
	IsAdmin *bool `json:"is_admin" binding:"required"`
}

// Update changes the admin role. An admin cannot drop their own, so that the
// instance always keeps one; an admin_group of the login provider may still
// change it at the user's next login.
func (h *UserHandler) Update(c *gin.Context) {
	id, err := pathID(c, "id")
	if err != nil {
		c.Error(err)
		return
	}
	var req updateUserRequest
	if err := bindJSON(c, &req); err != nil {
		c.Error(err)
		return
	}
	if self, ok := middleware.CurrentUserID(c); ok && self == id && !*req.IsAdmin {
		c.Error(problem.New(problem.Conflict, "you cannot take away your own admin role"))
		return
	}
	if err := lookup(h.users.SetAdmin(id, *req.IsAdmin), "user not found"); err != nil {
		c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Disable is for a user who leaves: it ends their sessions and revokes their
// tokens, and keeps them from signing in again with any of their identities.
func (h *UserHandler) Disable(c *gin.Context) {
	id, err := pathID(c, "id")
	if err != nil {
		c.Error(err)
		return
	}
	if self, ok := middleware.CurrentUserID(c); ok && self == id {
		c.Error(problem.New(problem.Conflict, "you cannot disable yourself"))
		return
	}
	err = h.users.Disable(id, time.Now())
	if errors.Is(err, repository.ErrLastAdmin) {
		c.Error(problem.New(problem.Conflict, "the last admin cannot be disabled"))
		return
	}
	if err := lookup(err, "user not found"); err != nil {
		c.Error(err)
		return
	}
	// Session authentication refuses a disabled user anyway, so a store
	// outage here leaves stale sessions behind but no access.
	if err := h.sessions.DeleteUser(id); err != nil {
		slog.Warn("disable user: sessions not deleted", "user", id, "err", err)
	}
	c.Status(http.StatusNoContent)
}

func (h *UserHandler) Enable(c *gin.Context) {
	id, err := pathID(c, "id")
	if err != nil {
		c.Error(err)
		return
	}
	if err := lookup(h.users.Enable(id), "user not found"); err != nil {
		c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}
