package handler

import (
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-spec/name"
	"github.com/wimwenigerkind/odoopack-spec/registryapi"
)

// resolveVersionDepends loads only the addons that provide a module the
// versions depend on, so its cost follows the manifests and not the size of
// the registry. A failed visibility lookup leaves the depends unresolved.
func resolveVersionDepends(addons *repository.AddonRepository, versions []models.AddonVersion, v repository.Viewer, mode config.Mode) {
	modules := dependedModules(versions)
	if len(modules) == 0 {
		return
	}
	visible, err := addons.ListVisibleByModule(v, mode, modules)
	if err != nil {
		return
	}
	resolveDepends(versions, visible)
}

func dependedModules(versions []models.AddonVersion) []string {
	seen := make(map[string]bool)
	var modules []string
	for _, v := range versions {
		for _, module := range v.Depends {
			if !seen[module] {
				seen[module] = true
				modules = append(modules, module)
			}
		}
	}
	return modules
}

// resolveDepends reports a module of an addon the caller may not read as
// external, the same as one nobody publishes: a hidden addon answers 404, so
// its module name must not reveal that it exists either.
func resolveDepends(versions []models.AddonVersion, visible []models.Addon) {
	visByModule := make(map[string]*models.Addon, len(visible))
	for i := range visible {
		visByModule[name.ModuleName(visible[i].Name)] = &visible[i]
	}

	for vi := range versions {
		if len(versions[vi].Depends) == 0 {
			continue
		}
		resolved := make([]models.ResolvedDep, 0, len(versions[vi].Depends))
		for _, module := range versions[vi].Depends {
			rd := models.ResolvedDep{Module: module, Access: registryapi.AccessExternal}
			if a := visByModule[module]; a != nil {
				id := a.ID
				rd.AddonID = &id
				rd.Name = a.Name
				rd.Access = registryapi.AccessOK
			}
			resolved = append(resolved, rd)
		}
		versions[vi].DependsResolved = resolved
	}
}
