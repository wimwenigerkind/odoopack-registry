package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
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
	if err := bindJSON(c, &req); err != nil {
		c.Error(err)
		return
	}
	group := &models.Group{Name: req.Name}
	if err := h.groups.Create(group); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			c.Error(problem.New(problem.Conflict, "a group of this name exists"))
			return
		}
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusCreated, group)
}

func (h *GroupHandler) List(c *gin.Context) {
	groups, err := h.groups.List()
	if err != nil {
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusOK, groups)
}

func (h *GroupHandler) Get(c *gin.Context) {
	id, err := pathID(c, "id")
	if err != nil {
		c.Error(err)
		return
	}
	group, err := h.groups.GetByID(id)
	if err := lookup(err, "group not found"); err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, group)
}

func (h *GroupHandler) Delete(c *gin.Context) {
	id, err := pathGroup(c, h.groups)
	if err != nil {
		c.Error(err)
		return
	}
	if err := h.groups.Delete(id); err != nil {
		c.Error(internal(err))
		return
	}
	c.Status(http.StatusNoContent)
}

type addMemberRequest struct {
	UserID uuid.UUID `json:"user_id" binding:"required"`
}

func (h *GroupHandler) AddMember(c *gin.Context) {
	groupID, err := pathGroup(c, h.groups)
	if err != nil {
		c.Error(err)
		return
	}
	var req addMemberRequest
	if err := bindJSON(c, &req); err != nil {
		c.Error(err)
		return
	}
	if _, err := h.users.GetByID(req.UserID); err != nil {
		c.Error(lookup(err, "user not found"))
		return
	}
	if err := h.groups.EnsureMember(groupID, req.UserID); err != nil {
		c.Error(internal(err))
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *GroupHandler) RemoveMember(c *gin.Context) {
	groupID, err := pathGroup(c, h.groups)
	if err != nil {
		c.Error(err)
		return
	}
	userID, err := pathID(c, "user_id")
	if err != nil {
		c.Error(err)
		return
	}
	if err := h.groups.RemoveMember(groupID, userID); err != nil {
		c.Error(internal(err))
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *GroupHandler) ListMembers(c *gin.Context) {
	groupID, err := pathGroup(c, h.groups)
	if err != nil {
		c.Error(err)
		return
	}
	members, err := h.groups.ListMembers(groupID)
	if err != nil {
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusOK, members)
}

type grantAddonRequest struct {
	AddonID uuid.UUID        `json:"addon_id" binding:"required"`
	Role    models.AddonRole `json:"role" binding:"required,oneof=read write"`
}

func (h *GroupHandler) GrantAddon(c *gin.Context) {
	groupID, err := pathGroup(c, h.groups)
	if err != nil {
		c.Error(err)
		return
	}
	var req grantAddonRequest
	if err := bindJSON(c, &req); err != nil {
		c.Error(err)
		return
	}
	if _, err := h.addons.GetByID(req.AddonID); err != nil {
		c.Error(lookup(err, "addon not found"))
		return
	}
	if err := h.groups.GrantAddonAccess(groupID, req.AddonID, req.Role); err != nil {
		c.Error(internal(err))
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *GroupHandler) RevokeAddon(c *gin.Context) {
	groupID, err := pathGroup(c, h.groups)
	if err != nil {
		c.Error(err)
		return
	}
	addonID, err := pathID(c, "addon_id")
	if err != nil {
		c.Error(err)
		return
	}
	if err := h.groups.RevokeAddonAccess(groupID, addonID); err != nil {
		c.Error(internal(err))
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *GroupHandler) ListAddons(c *gin.Context) {
	groupID, err := pathGroup(c, h.groups)
	if err != nil {
		c.Error(err)
		return
	}
	access, err := h.groups.ListAddonAccess(groupID)
	if err != nil {
		c.Error(internal(err))
		return
	}
	c.JSON(http.StatusOK, access)
}

// pathGroup returns the id of the path once it names a group.
func pathGroup(c *gin.Context, groups *repository.GroupRepository) (uuid.UUID, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return uuid.Nil, err
	}
	_, err = groups.GetByID(id)
	return id, lookup(err, "group not found")
}
