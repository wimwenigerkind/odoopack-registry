//go:build integration

package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/database"
	"github.com/wimwenigerkind/odoopack-registry/internal/middleware"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/testdb"
)

func TestAdminManagesForeignRepo(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.Open(t, database.Open)
	if err := database.Migrate(t.Context(), db, nil); err != nil {
		t.Fatal(err)
	}
	owner := models.User{Username: "acme-owner", Email: "owner@acme.example"}
	admin := models.User{Username: "acme-admin", Email: "admin@acme.example", IsAdmin: true}
	for _, u := range []*models.User{&owner, &admin} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	integration := models.OAuthIntegration{Provider: "github", OwnerID: owner.ID, AccountName: "acme", AccessToken: "secret"}
	other := models.OAuthIntegration{Provider: "forgejo", OwnerID: owner.ID, AccountName: "acme", AccessToken: "secret"}
	for _, it := range []*models.OAuthIntegration{&integration, &other} {
		if err := db.Create(it).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := models.Repo{GitURL: "https://git.acme.example/acme/addons.git", OwnerID: owner.ID, IntegrationID: &integration.ID}
	if err := db.Create(&repo).Error; err != nil {
		t.Fatal(err)
	}

	users, repos := repository.NewUserRepository(db), repository.NewRepoRepository(db)
	sessions := auth.NewMemorySessionStore()
	t.Cleanup(sessions.Stop)
	sess, err := sessions.Create(admin.ID, time.Hour, "test", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	h := NewRepoHandler(repos, repository.NewAddonRepository(db), repository.NewGroupRepository(db), users, repository.NewIntegrationRepository(db, nil), repository.NewWebhookSecretRepository(db, nil), "private")
	r := gin.New()
	r.Use(problem.Handler(slog.New(slog.DiscardHandler)))
	requireAuth := middleware.RequireAuth(sessions, users)
	r.PATCH("/repos/:id", requireAuth, h.Update)
	r.DELETE("/repos/:id", requireAuth, h.Delete)
	call := func(method, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/repos/"+repo.ID.String(), strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sess.ID})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	w := call(http.MethodPatch, `{"default_branch":"develop","integration_id":"`+integration.ID.String()+`"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("save with the owner's integration: status = %d: %s", w.Code, w.Body)
	}
	var saved models.Repo
	if err := json.Unmarshal(w.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.DefaultBranch != "develop" || saved.IntegrationID == nil || *saved.IntegrationID != integration.ID {
		t.Errorf("saved branch %q, integration %v", saved.DefaultBranch, saved.IntegrationID)
	}
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"switch to another integration of the owner", `{"integration_id":"` + other.ID.String() + `"}`, http.StatusNotFound},
		{"integration id no uuid", `{"integration_id":"acme"}`, http.StatusBadRequest},
		{"empty branch", `{"default_branch":""}`, http.StatusUnprocessableEntity},
		{"update without a field", `{}`, http.StatusUnprocessableEntity},
		{"unsupported scheme", `{"git_url":"ftp://git.acme.example/acme/addons.git"}`, http.StatusUnprocessableEntity},
	} {
		if w := call(http.MethodPatch, tc.body); w.Code != tc.status {
			t.Errorf("%s: status = %d, want %d: %s", tc.name, w.Code, tc.status, w.Body)
		}
	}

	if w := call(http.MethodDelete, ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete: status = %d: %s", w.Code, w.Body)
	}
	if _, err := repos.GetByID(repo.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("repo after delete: %v", err)
	}
	if w := call(http.MethodDelete, ""); w.Code != http.StatusNotFound {
		t.Errorf("delete again: status = %d, want 404", w.Code)
	}
}

func TestRepoListsAddonVersions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.Open(t, database.Open)
	if err := database.Migrate(t.Context(), db, nil); err != nil {
		t.Fatal(err)
	}
	owner := models.User{Username: "acme-owner", Email: "owner@acme.example"}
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
	for _, v := range []string{"19.0.1.0.0", "19.0.1.1.0"} {
		version := models.AddonVersion{AddonID: addon.ID, Version: v, RefType: models.RefTypeTag, RefValue: v}
		if err := db.Create(&version).Error; err != nil {
			t.Fatal(err)
		}
	}

	sessions := auth.NewMemorySessionStore()
	t.Cleanup(sessions.Stop)
	sess, err := sessions.Create(owner.ID, time.Hour, "test", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	users := repository.NewUserRepository(db)
	h := NewRepoHandler(repository.NewRepoRepository(db), repository.NewAddonRepository(db), repository.NewGroupRepository(db),
		users, repository.NewIntegrationRepository(db, nil), repository.NewWebhookSecretRepository(db, nil), "private")
	r := gin.New()
	r.Use(problem.Handler(slog.New(slog.DiscardHandler)))
	r.GET("/repos/:id", middleware.RequireAuth(sessions, users), h.Get)
	req := httptest.NewRequest(http.MethodGet, "/repos/"+repo.ID.String(), nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sess.ID})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	var got models.Repo
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Addons) != 1 || len(got.Addons[0].Versions) != 2 {
		t.Errorf("addons %d, versions of the first %v", len(got.Addons), got.Addons)
	}
}
