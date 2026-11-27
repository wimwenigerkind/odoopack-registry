package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
)

type right int

const (
	readRight right = iota
	// writeRight syncs and builds, which a group with the write role may.
	writeRight
	// manageRight changes the settings and deletes, for the owner and admins.
	manageRight
)

// access loads what the path names and checks the caller's right to it.
type access struct {
	addons *repository.AddonRepository
	groups *repository.GroupRepository
	users  *repository.UserRepository
	mode   config.Mode
}

var (
	errAddonNotFound = problem.New(problem.NotFound, "addon not found")
	errRepoNotFound  = problem.New(problem.NotFound, "repo not found")
)

// addon reports an addon the caller lacks the right to as missing, so that a
// private name stays hidden.
func (a access) addon(c *gin.Context, r right) (*models.Addon, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return nil, err
	}
	addon, err := a.addons.GetByID(id)
	if err := lookup(err, "addon not found"); err != nil {
		return nil, err
	}
	var allowed bool
	switch r {
	case readRight:
		allowed, err = canReadAddon(c, addon, a.groups, a.users, a.mode)
	case writeRight:
		allowed, err = canWriteAddon(c, addon, a.groups, a.users)
	case manageRight:
		allowed, err = ownsAddon(c, addon, a.users)
	}
	if err != nil {
		return nil, internal(err)
	}
	if !allowed {
		return nil, errAddonNotFound
	}
	return addon, nil
}

// repo is addon for a repository; writeRight and manageRight are the same.
func (a access) repo(c *gin.Context, repos *repository.RepoRepository, r right) (*models.Repo, error) {
	id, err := pathID(c, "id")
	if err != nil {
		return nil, err
	}
	repo, err := repos.GetByID(id)
	if err := lookup(err, "repo not found"); err != nil {
		return nil, err
	}
	allowed, err := canWriteRepo(c, repo, a.users)
	if r == readRight {
		allowed, err = canReadRepo(c, repo, repo.Addons, a.groups, a.users, a.mode)
	}
	if err != nil {
		return nil, internal(err)
	}
	if !allowed {
		return nil, errRepoNotFound
	}
	return repo, nil
}
