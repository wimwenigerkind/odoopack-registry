//go:build integration

package worker

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/wimwenigerkind/odoopack-registry/internal/git"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
)

// A manifest whose depends the registry metadata would reject fails the
// build with the reason, instead of a ready version that clients never see.
func TestUnpublishableManifestFailsTheBuild(t *testing.T) {
	db := testDB(t)
	addon := newAddon(t, db)
	c := buildConsumer(t, db, func(sha string) (git.ArchiveResult, error) {
		return archive(t, hashOf(sha), "base", "Acme-Sale"), nil
	})
	c.lsRemote = func(context.Context, string, *git.Credentials) ([]git.Ref, error) {
		return []git.Ref{{Type: git.RefTag, Name: "19.0.1.0.0", SHA: shaOld}}, nil
	}
	job := models.SyncJob{AddonID: addon.ID, Name: addon.Name, GitURL: addon.Repo.GitURL}
	err := c.process(context.Background(), slog.New(slog.DiscardHandler), job)
	if err == nil || !strings.Contains(err.Error(), `"Acme-Sale"`) {
		t.Fatalf("process err = %v, want the invalid module", err)
	}

	v, err := repository.NewAddonVersionRepository(db).Get(addon.ID, "19.0.1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if v.Status != models.StatusFailed || !strings.Contains(v.BuildError, "the registry cannot publish this build") ||
		!strings.Contains(v.BuildError, `invalid character 'A' in module name "Acme-Sale"`) {
		t.Errorf("version = %s %q, want failed with the reason", v.Status, v.BuildError)
	}
	var builds int64
	if err := db.Model(&models.Build{}).Where("addon_id = ?", addon.ID).Count(&builds).Error; err != nil {
		t.Fatal(err)
	}
	if builds != 0 {
		t.Errorf("builds = %d, want none", builds)
	}
}

// The clone gets the listed ref by its full name and commit, so it can
// archive exactly what the listing published.
func TestBuildClonesTheListedCommit(t *testing.T) {
	db := testDB(t)
	addon := newAddon(t, db)
	listed := []git.Ref{
		{Type: git.RefTag, Name: "19.0.1.0.0", SHA: shaOld},
		{Type: git.RefBranch, Name: "19.0.1.0.0", SHA: shaNew},
	}
	c := buildConsumer(t, db, nil)
	c.lsRemote = func(context.Context, string, *git.Credentials) ([]git.Ref, error) { return listed, nil }
	var cloned []git.Ref
	c.cloneAndZip = func(_ context.Context, _ string, _ *git.Credentials, ref git.Ref, _, _ string) (git.ArchiveResult, error) {
		cloned = append(cloned, ref)
		return archive(t, hashOf(ref.SHA)), nil
	}
	job := models.SyncJob{AddonID: addon.ID, Name: addon.Name, GitURL: addon.Repo.GitURL}
	if err := c.process(context.Background(), slog.New(slog.DiscardHandler), job); err != nil {
		t.Fatal(err)
	}
	if len(cloned) != 2 {
		t.Fatalf("cloned %+v, want both refs", cloned)
	}
	for _, ref := range cloned {
		if ref != listed[0] && ref != listed[1] {
			t.Errorf("cloned %+v, want a listed ref", ref)
		}
	}
	for version, sha := range map[string]string{"19.0.1.0.0": shaOld, "dev-19.0.1.0.0": shaNew} {
		v, err := repository.NewAddonVersionRepository(db).Get(addon.ID, version)
		if err != nil {
			t.Fatal(err)
		}
		if v.Status != models.StatusReady || v.RefValue != sha || v.ContentHash != "sha256:"+hashOf(sha) {
			t.Errorf("%s = %s at %s %s, want ready at %s", version, v.Status, v.RefValue, v.ContentHash, sha)
		}
	}
}
