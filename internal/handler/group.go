package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"gorm.io/gorm"
)

type GroupHandler struct {
	groups *repository.GroupRepository
	users  *repository.UserRepository
	addons *repository.AddonRepository
}

func NewGroupHandler(groups *repository.GroupRepository, users *repository.UserRepository, addons *repository.AddonRepository) *GroupHandler {
	return &GroupHandler{groups: groups, users: users, addons: addons}
}

type createGroupRequest struct {
	Name string `json:"name" binding:"required"`
}

func (h *GroupHandler) Create(c *gin.Context) {
	var req createGroupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	group := &models.Group{Name: req.Name}
	if err := h.groups.Create(group); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			c.JSON(http.StatusConflict, gin.H{"error": "a group of this name exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusCreated, group)
}

func (h *GroupHandler) List(c *gin.Context) {
	groups, err := h.groups.List()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusOK, groups)
}

func (h *GroupHandler) Get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	group, err := h.groups.GetByID(id)
	if errors.Is(err, repository.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "group not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusOK, group)
}

func (h *GroupHandler) Delete(c *gin.Context) {
	id, ok := h.group(c)
	if !ok {
		return
	}
	if err := h.groups.Delete(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.Status(http.StatusNoContent)
}

type addMemberRequest struct {
	UserID uuid.UUID `json:"user_id" binding:"required"`
}

func (h *GroupHandler) AddMember(c *gin.Context) {
	groupID, ok := h.group(c)
	if !ok {
		return
	}
	var req addMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if _, err := h.users.GetByID(req.UserID); !found(c, err, "user not found") {
		return
	}
	if err := h.groups.EnsureMember(groupID, req.UserID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *GroupHandler) RemoveMember(c *gin.Context) {
	groupID, ok := h.group(c)
	if !ok {
		return
	}
	userID, err := uuid.Parse(c.Param("user_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user_id"})
		return
	}
	if err := h.groups.RemoveMember(groupID, userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *GroupHandler) ListMembers(c *gin.Context) {
	groupID, ok := h.group(c)
	if !ok {
		return
	}
	members, err := h.groups.ListMembers(groupID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusOK, members)
}

type grantAddonRequest struct {
	AddonID uuid.UUID        `json:"addon_id" binding:"required"`
	Role    models.AddonRole `json:"role" binding:"required,oneof=read write"`
}

func (h *GroupHandler) GrantAddon(c *gin.Context) {
	groupID, ok := h.group(c)
	if !ok {
		return
	}
	var req grantAddonRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if _, err := h.addons.GetByID(req.AddonID); !found(c, err, "addon not found") {
		return
	}
	if err := h.groups.GrantAddonAccess(groupID, req.AddonID, req.Role); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *GroupHandler) RevokeAddon(c *gin.Context) {
	groupID, ok := h.group(c)
	if !ok {
		return
	}
	addonID, err := uuid.Parse(c.Param("addon_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid addon_id"})
		return
	}
	if err := h.groups.RevokeAddonAccess(groupID, addonID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *GroupHandler) ListAddons(c *gin.Context) {
	groupID, ok := h.group(c)
	if !ok {
		return
	}
	access, err := h.groups.ListAddonAccess(groupID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	c.JSON(http.StatusOK, access)
}

// group answers 400 or 404 itself when the :id of the path names no group.
func (h *GroupHandler) group(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return uuid.Nil, false
	}
	_, err = h.groups.GetByID(id)
	return id, found(c, err, "group not found")
}

// found answers 404 or 500 for a failed lookup.
func found(c *gin.Context, err error, notFound string) bool {
	if errors.Is(err, repository.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": notFound})
		return false
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return false
	}
	return true
}
