//go:build integration

package repository_test

import (
	"slices"
	"testing"
	"time"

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

func TestServiceAccountGrants(t *testing.T) {
	db := testdb.Open(t, database.Open)
	if err := database.Migrate(t.Context(), db, nil); err != nil {
		t.Fatal(err)
	}
	owner := models.User{Username: "acme-owner"}
	if err := db.Create(&owner).Error; err != nil {
		t.Fatal(err)
	}
	repo := models.Repo{GitURL: "https://git.example.com/acme/addons.git", OwnerID: owner.ID}
	if err := db.Create(&repo).Error; err != nil {
		t.Fatal(err)
	}
	addon := func(name string, visibility models.Visibility) models.Addon {
		t.Helper()
		a := models.Addon{Name: name, RepoID: repo.ID, Visibility: visibility}
		if err := db.Create(&a).Error; err != nil {
			t.Fatal(err)
		}
		return a
	}
	readable := addon("acme_readable", models.VisibilityPrivate)
	writable := addon("acme_writable", models.VisibilityPrivate)
	hidden := addon("acme_hidden", models.VisibilityPrivate)
	public := addon("acme_public", models.VisibilityPublic)

	groups := repository.NewGroupRepository(db)
	readers, writers := models.Group{Name: "acme-readers"}, models.Group{Name: "acme-writers"}
	for _, g := range []*models.Group{&readers, &writers} {
		if err := groups.Create(g); err != nil {
			t.Fatal(err)
		}
	}
	if err := groups.GrantAddonAccess(readers.ID, readable.ID, models.AddonRoleRead); err != nil {
		t.Fatal(err)
	}
	if err := groups.GrantAddonAccess(writers.ID, writable.ID, models.AddonRoleWrite); err != nil {
		t.Fatal(err)
	}
	accounts := repository.NewServiceAccountRepository(db)
	account := models.ServiceAccount{Name: "deploy"}
	if err := accounts.Create(&account); err != nil {
		t.Fatal(err)
	}
	// The account may do what any of its groups allows.
	for _, g := range []models.Group{readers, writers} {
		if err := groups.EnsureServiceAccount(g.ID, account.ID); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		addon       models.Addon
		read, write bool
	}{
		{readable, true, false},
		{writable, true, true},
		{hidden, false, false},
	} {
		if got, err := groups.ServiceAccountCanReadAddon(account.ID, tc.addon.ID); err != nil || got != tc.read {
			t.Errorf("%s: read = %v, %v, want %v", tc.addon.Name, got, err, tc.read)
		}
		if got, err := groups.ServiceAccountCanWriteAddon(account.ID, tc.addon.ID); err != nil || got != tc.write {
			t.Errorf("%s: write = %v, %v, want %v", tc.addon.Name, got, err, tc.write)
		}
	}

	addons := repository.NewAddonRepository(db)
	var visible []string
	if err := addons.VisibleQuery(repository.Viewer{ServiceAccountID: &account.ID}, "private", repository.AddonSearch{}).
		Order("addons.name").Pluck("addons.name", &visible).Error; err != nil {
		t.Fatal(err)
	}
	if want := []string{public.Name, readable.Name, writable.Name}; !slices.Equal(visible, want) {
		t.Errorf("visible = %v, want %v", visible, want)
	}

	synced, err := addons.ListByServiceAccountAndRepos(account.ID, []uuid.UUID{repo.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(synced) != 1 || synced[0].ID != writable.ID {
		t.Errorf("webhook would sync %v, want only %s", synced, writable.Name)
	}

	if err := groups.Delete(writers.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.GetByID(account.ID); err != nil {
		t.Errorf("service account went with a group: %v", err)
	}
	if got, err := groups.ServiceAccountCanWriteAddon(account.ID, writable.ID); err != nil || got {
		t.Errorf("write after its group was deleted = %v, %v", got, err)
	}
	if got, err := groups.ServiceAccountCanReadAddon(account.ID, readable.ID); err != nil || !got {
		t.Errorf("read through the remaining group = %v, %v", got, err)
	}
}

func TestServiceAccountSummaries(t *testing.T) {
	db := testdb.Open(t, database.Open)
	if err := database.Migrate(t.Context(), db, nil); err != nil {
		t.Fatal(err)
	}
	groups := repository.NewGroupRepository(db)
	ci, release := models.Group{Name: "acme-ci"}, models.Group{Name: "acme-release"}
	for _, g := range []*models.Group{&ci, &release} {
		if err := groups.Create(g); err != nil {
			t.Fatal(err)
		}
	}
	accounts := repository.NewServiceAccountRepository(db)
	deploy, idle := models.ServiceAccount{Name: "deploy"}, models.ServiceAccount{Name: "idle"}
	for _, a := range []*models.ServiceAccount{&deploy, &idle} {
		if err := accounts.Create(a); err != nil {
			t.Fatal(err)
		}
	}
	for _, g := range []models.Group{release, ci} {
		if err := groups.EnsureServiceAccount(g.ID, deploy.ID); err != nil {
			t.Fatal(err)
		}
	}
	used := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	for i, lastUsed := range []*time.Time{nil, &used} {
		tok := models.APIToken{ServiceAccountID: &deploy.ID, Name: "ci", TokenHash: uuid.NewString(), Prefix: "odp_sat_", LastFour: "abcd", LastUsedAt: lastUsed}
		if err := db.Create(&tok).Error; err != nil {
			t.Fatalf("token %d: %v", i, err)
		}
	}

	got, err := accounts.ListSummaries()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d summaries, want 2", len(got))
	}
	if got[0].Name != "deploy" || len(got[0].Groups) != 2 || got[0].Groups[0].Name != "acme-ci" || got[0].Groups[1].Name != "acme-release" ||
		got[0].TokenCount != 2 || got[0].LastUsedAt == nil || !got[0].LastUsedAt.Equal(used) {
		t.Errorf("deploy = %+v", got[0])
	}
	if got[1].Name != "idle" || len(got[1].Groups) != 0 || got[1].TokenCount != 0 || got[1].LastUsedAt != nil {
		t.Errorf("idle = %+v", got[1])
	}
}
