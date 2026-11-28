//go:build integration

package database

import (
	"testing"

	"github.com/wimwenigerkind/odoopack-registry/internal/models"
)

// A version that was ready before the builds table existed gets a row there,
// so its digest keeps resolving after the next build replaces it.
func TestMigrateBackfillsBuilds(t *testing.T) {
	db := testDB(t)
	if err := Migrate(t.Context(), db, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrator().DropTable(&models.Build{}); err != nil {
		t.Fatal(err)
	}
	user := models.User{Username: "acme"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	repo := models.Repo{GitURL: "https://git.acme.example/acme/addons.git", OwnerID: user.ID}
	if err := db.Create(&repo).Error; err != nil {
		t.Fatal(err)
	}
	addon := models.Addon{Name: "acme_sale", RepoID: repo.ID}
	if err := db.Create(&addon).Error; err != nil {
		t.Fatal(err)
	}
	const digest = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	versions := []models.AddonVersion{
		{AddonID: addon.ID, Version: "19.0.1.0.0", RefType: models.RefTypeTag, RefValue: "0123456789abcdef0123456789abcdef01234567",
			Status: models.StatusReady, StorageKey: "packages/ready.zip", ContentHash: digest, SizeBytes: 42},
		{AddonID: addon.ID, Version: "dev-main", RefType: models.RefTypeBranch, RefValue: "main", Status: models.StatusFailed},
	}
	if err := db.Create(&versions).Error; err != nil {
		t.Fatal(err)
	}

	for run := range 2 {
		if err := Migrate(t.Context(), db, nil); err != nil {
			t.Fatalf("run %d: %v", run+1, err)
		}
	}
	var builds []models.Build
	if err := db.Find(&builds).Error; err != nil {
		t.Fatal(err)
	}
	if len(builds) != 1 {
		t.Fatalf("builds = %+v, want the ready version only", builds)
	}
	b := builds[0]
	if b.AddonID != addon.ID || b.Version != "19.0.1.0.0" || b.CommitSHA != versions[0].RefValue || b.Digest != digest ||
		b.StorageKey != "packages/ready.zip" || b.SizeBytes != 42 {
		t.Errorf("build = %+v, want the ready version", b)
	}
}
