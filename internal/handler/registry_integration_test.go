//go:build integration

package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/database"
	"github.com/wimwenigerkind/odoopack-registry/internal/git"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/storage"
	"github.com/wimwenigerkind/odoopack-registry/internal/testdb"
)

// brokenStorage fails every read the way an unreachable S3 does, or reports
// every object missing when err is storage.ErrNotFound.
type brokenStorage struct{ err error }

func (s brokenStorage) Put(context.Context, string, io.Reader, storage.PutOptions) error {
	return s.err
}

func (s brokenStorage) Get(context.Context, string) (io.ReadCloser, error) { return nil, s.err }

func (s brokenStorage) Delete(context.Context, string) error { return s.err }

// Only a missing object is a 404; a storage failure is a 503 the client
// retries, since the object may well exist.
func TestZipballStorageFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.Open(t, database.Open)
	if err := database.Migrate(t.Context(), db, nil); err != nil {
		t.Fatal(err)
	}
	owner := models.User{Username: "acme-owner"}
	if err := db.Create(&owner).Error; err != nil {
		t.Fatal(err)
	}
	repo := models.Repo{GitURL: "https://git.acme.example/acme/addons.git", OwnerID: owner.ID}
	if err := db.Create(&repo).Error; err != nil {
		t.Fatal(err)
	}
	addon := models.Addon{Name: "acme_sale", RepoID: repo.ID}
	if err := db.Create(&addon).Error; err != nil {
		t.Fatal(err)
	}
	const (
		sha = "0123456789abcdef0123456789abcdef01234567"
		hex = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	)
	version := models.AddonVersion{AddonID: addon.ID, Version: "19.0.1.0.0", RefType: models.RefTypeTag, RefValue: sha,
		Status: models.StatusReady, StorageKey: "packages/acme_sale.zip", ContentHash: "sha256:" + hex}
	if err := db.Create(&version).Error; err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name      string
		err       error
		reference string
		status    int
		code      problem.Code
	}{
		{"digest, storage down", errors.New("dial tcp: connection refused"), hex, http.StatusServiceUnavailable, problem.Unavailable},
		{"commit, storage down", errors.New("dial tcp: connection refused"), sha, http.StatusServiceUnavailable, problem.Unavailable},
		{"digest, object missing", storage.ErrNotFound, hex, http.StatusNotFound, problem.NotFound},
	} {
		h := NewRegistryHandler(repository.NewAddonRepository(db), repository.NewBuildRepository(db), repository.NewGroupRepository(db),
			repository.NewUserRepository(db), nil, nil, brokenStorage{tc.err}, config.ModePublic, "https://registry.acme.example", git.SizeLimits{})
		r := gin.New()
		r.Use(problem.Handler(slog.New(slog.DiscardHandler)))
		r.GET("/zipball/:addon_id/:reference", h.Zipball)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/zipball/"+addon.ID.String()+"/"+tc.reference, nil))

		var body struct{ Code problem.Code }
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != tc.status || body.Code != tc.code || w.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("%s: %d %s, want %d %s", tc.name, w.Code, w.Body, tc.status, tc.code)
		}
		wantRetry := ""
		if tc.status == http.StatusServiceUnavailable {
			wantRetry = storageRetryAfter
		}
		if got := w.Header().Get("Retry-After"); got != wantRetry {
			t.Errorf("%s: Retry-After %q, want %q", tc.name, got, wantRetry)
		}
		if strings.Contains(w.Body.String(), "connection refused") {
			t.Errorf("%s: the cause leaks: %s", tc.name, w.Body)
		}
	}
}
