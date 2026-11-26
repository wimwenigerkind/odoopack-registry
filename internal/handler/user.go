package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/middleware"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
)

type UserHandler struct {
	users  *repository.UserRepository
	groups *repository.GroupRepository
}

func NewUserHandler(users *repository.UserRepository, groups *repository.GroupRepository) *UserHandler {
	return &UserHandler{users: users, groups: groups}
}

type userResponse struct {
	models.User
	Groups []models.Group `json:"groups"`
}

func (h *UserHandler) List(c *gin.Context) {
	users, err := h.users.List()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	groups, err := h.groups.GroupsByUser()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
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
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	var req updateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if self, ok := middleware.CurrentUserID(c); ok && self == id && !*req.IsAdmin {
		c.JSON(http.StatusConflict, gin.H{"error": "you cannot take away your own admin role"})
		return
	}
	if err := h.users.SetAdmin(id, *req.IsAdmin); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.Status(http.StatusNoContent)
}
