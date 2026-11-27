//go:build integration

package repository_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/database"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/testdb"
)

func TestGroupRoles(t *testing.T) {
	db := testdb.Open(t, database.Open)
	if err := database.Migrate(t.Context(), db, nil); err != nil {
		t.Fatal(err)
	}
	owner, member := models.User{Username: "acme-owner"}, models.User{Username: "acme-member"}
	for _, u := range []*models.User{&owner, &member} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := models.Repo{GitURL: "https://git.example.com/acme/" + uuid.NewString() + ".git", OwnerID: owner.ID}
	if err := db.Create(&repo).Error; err != nil {
		t.Fatal(err)
	}
	addon := models.Addon{Name: "acme_" + uuid.NewString(), RepoID: repo.ID}
	if err := db.Create(&addon).Error; err != nil {
		t.Fatal(err)
	}
	groups := repository.NewGroupRepository(db)
	group := models.Group{Name: "acme"}
	if err := groups.Create(&group); err != nil {
		t.Fatal(err)
	}
	if err := groups.EnsureMember(group.ID, member.ID); err != nil {
		t.Fatal(err)
	}

	check := func(role models.AddonRole, read, write bool) {
		t.Helper()
		if err := groups.GrantAddonAccess(group.ID, addon.ID, role); err != nil {
			t.Fatal(err)
		}
		if got, err := groups.UserCanReadAddon(member.ID, addon.ID); err != nil || got != read {
			t.Errorf("%s: read = %v, %v, want %v", role, got, err, read)
		}
		if got, err := groups.UserCanWriteAddon(member.ID, addon.ID); err != nil || got != write {
			t.Errorf("%s: write = %v, %v, want %v", role, got, err, write)
		}
		writable, err := groups.AddonsUserCanWrite(member.ID, []uuid.UUID{addon.ID, uuid.New()})
		if err != nil || len(writable) != map[bool]int{true: 1}[write] || writable[addon.ID] != write {
			t.Errorf("%s: writable = %v, %v", role, writable, err)
		}
	}
	check(models.AddonRoleRead, true, false)
	check(models.AddonRoleWrite, true, true)
	check(models.AddonRoleRead, true, false)

	if got, err := groups.UserCanWriteAddon(owner.ID, addon.ID); err != nil || got {
		t.Errorf("a user outside the group can write: %v, %v", got, err)
	}
}
