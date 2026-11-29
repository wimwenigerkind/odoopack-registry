//go:build integration

package worker_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/database"
	"github.com/wimwenigerkind/odoopack-registry/internal/git"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/router"
	"github.com/wimwenigerkind/odoopack-registry/internal/storage"
	"github.com/wimwenigerkind/odoopack-registry/internal/testdb"
	"github.com/wimwenigerkind/odoopack-registry/internal/worker"
	"github.com/wimwenigerkind/odoopack-spec/registryapi"
)

const baseURL = "https://registry.acme.example"

// A lockfile keeps the zipball url of the build it resolved. That url must
// keep working after the branch moved on, and after the version was deleted
// and synced again, as long as storage still has the object.
func TestLockedZipballSurvivesRebuilds(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.Open(t, database.Open)
	if err := database.Migrate(t.Context(), db, nil); err != nil {
		t.Fatal(err)
	}
	store, err := storage.NewLocalStorage(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sessions, states := auth.NewMemorySessionStore(), auth.NewMemoryStateStore()
	t.Cleanup(sessions.Stop)
	t.Cleanup(states.Stop)
	engine, err := router.New(router.Deps{
		DB:       db,
		Storage:  store,
		Auth:     auth.NewRegistry(nil),
		States:   states,
		Sessions: sessions,
		Limits:   config.Limits{SyncInterval: time.Minute},
		Mode:     config.ModePublic,
		BaseURL:  baseURL,
		Log:      slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}

	owner := models.User{Username: "acme", Email: "acme@acme.example"}
	if err := db.Create(&owner).Error; err != nil {
		t.Fatal(err)
	}
	sess, err := sessions.Create(owner.ID, time.Hour, "test", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	repo := models.Repo{GitURL: "https://git.acme.example/acme/" + uuid.NewString() + ".git", OwnerID: owner.ID}
	if err := db.Create(&repo).Error; err != nil {
		t.Fatal(err)
	}
	addon := models.Addon{Name: "acme_sale", RepoID: repo.ID}
	if err := db.Create(&addon).Error; err != nil {
		t.Fatal(err)
	}

	head := strings.Repeat("1", 40)
	c := worker.NewConsumer(db, repository.NewAddonVersionRepository(db), nil, nil, store, time.Second, config.Limits{TagsPerSync: 10, BranchesPerSync: 10})
	c.SetGit(
		func(context.Context, string, *git.Credentials) ([]git.Ref, error) {
			return []git.Ref{{Type: git.RefBranch, Name: "main", SHA: head}}, nil
		},
		func(_ context.Context, _ string, _ *git.Credentials, ref git.Ref, _, _ string) (git.ArchiveResult, error) {
			content := "zip of " + ref.SHA
			path := filepath.Join(t.TempDir(), "build.zip")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				return git.ArchiveResult{}, err
			}
			sum := sha256.Sum256([]byte(content))
			return git.ArchiveResult{ZipPath: path, ContentHash: hex.EncodeToString(sum[:]), SizeBytes: int64(len(content))}, nil
		},
	)
	job := models.SyncJob{AddonID: addon.ID, Name: addon.Name, GitURL: repo.GitURL, DefaultBranch: "main"}
	sync := func() {
		t.Helper()
		if err := c.Process(context.Background(), job); err != nil {
			t.Fatal(err)
		}
	}
	do := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Origin", baseURL)
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sess.ID})
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		return w
	}
	lockedURL := func() string {
		t.Helper()
		w := do(http.MethodGet, "/registry/v1/addons/"+addon.Name)
		var meta registryapi.Addon
		if err := json.Unmarshal(w.Body.Bytes(), &meta); err != nil || len(meta.Versions) != 1 {
			t.Fatalf("metadata: %d %s", w.Code, w.Body)
		}
		return strings.TrimPrefix(meta.Versions[0].URL, baseURL)
	}
	wantZip := func(path, sha string) {
		t.Helper()
		w := do(http.MethodGet, path)
		if w.Code != http.StatusOK || w.Body.String() != "zip of "+sha {
			t.Errorf("GET %s: %d %q, want the build of %s", path, w.Code, w.Body, sha[:7])
		}
	}

	first := head
	sync()
	firstURL := lockedURL()

	head = strings.Repeat("2", 40)
	sync()
	secondURL := lockedURL()
	if secondURL == firstURL {
		t.Fatal("second push kept the url of the first")
	}
	wantZip(firstURL, first)
	wantZip(secondURL, head)

	if w := do(http.MethodDelete, "/api/v1/addons/"+addon.ID.String()+"/versions/dev-main"); w.Code != http.StatusNoContent {
		t.Fatalf("delete version: %d %s", w.Code, w.Body)
	}
	wantZip(firstURL, first)
	if w := do(http.MethodGet, secondURL); w.Code != http.StatusNotFound {
		t.Errorf("deleted build: %d %s, want 404", w.Code, w.Body)
	}

	sync()
	if got := lockedURL(); got != secondURL {
		t.Errorf("resync published %s, want %s", got, secondURL)
	}
	wantZip(firstURL, first)
	wantZip(secondURL, head)
}
