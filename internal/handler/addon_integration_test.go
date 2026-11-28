//go:build integration

package handler

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/database"
	"github.com/wimwenigerkind/odoopack-registry/internal/middleware"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/testdb"
)

func TestAddonErrors(t *testing.T) {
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
	other := models.Addon{Name: "acme_stock", RepoID: repo.ID}
	for _, a := range []*models.Addon{&addon, &other} {
		if err := db.Create(a).Error; err != nil {
			t.Fatal(err)
		}
	}
	version := models.AddonVersion{AddonID: addon.ID, Version: "19.0.1.0.0", RefType: models.RefTypeTag, RefValue: "19.0.1.0.0"}
	if err := db.Create(&version).Error; err != nil {
		t.Fatal(err)
	}

	users := repository.NewUserRepository(db)
	sessions := auth.NewMemorySessionStore()
	t.Cleanup(sessions.Stop)
	sess, err := sessions.Create(owner.ID, time.Hour, "test", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	h := NewAddonHandler(repository.NewAddonRepository(db), repository.NewRepoRepository(db), repository.NewAddonVersionRepository(db),
		repository.NewGroupRepository(db), users, repository.NewIntegrationRepository(db, nil), nil, "private")
	problem.UseJSONFieldNames()
	r := gin.New()
	r.Use(problem.Handler(slog.New(slog.DiscardHandler)))
	requireAuth := middleware.RequireAuth(sessions, users)
	r.POST("/addons", requireAuth, h.Register)
	r.GET("/addons/:id", requireAuth, h.Get)
	r.PATCH("/addons/:id", requireAuth, h.Update)
	r.GET("/addons/:id/versions/:version/readme", requireAuth, h.Readme)
	r.DELETE("/addons/:id/versions/:version", requireAuth, h.DeleteVersion)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sess.ID})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	addonPath := "/addons/" + addon.ID.String()

	for _, tc := range []struct {
		name, method, path, body string
		status                   int
		want                     string
	}{
		{"invalid id", http.MethodGet, "/addons/acme", "", 400, "invalid id"},
		{"unknown addon", http.MethodGet, "/addons/" + uuid.NewString(), "", 404, "addon not found"},
		{"blank name", http.MethodPatch, addonPath, `{"name":" "}`, 422, "name is required"},
		{"name of another addon", http.MethodPatch, addonPath, `{"name":"acme_stock"}`, 409, "addon name already taken"},
		{"update without a field", http.MethodPatch, addonPath, `{}`, 422, "the request changes nothing"},
		{"unknown visibility", http.MethodPatch, addonPath, `{"visibility":"secret"}`, 422, `{"field":"visibility","code":"not_allowed"`},
		{"unknown version", http.MethodGet, addonPath + "/versions/19.0.9.0.0/readme", "", 404, "version not found"},
		{"version without readme", http.MethodGet, addonPath + "/versions/19.0.1.0.0/readme", "", 404, "no readme for this version"},
		{"delete unknown version", http.MethodDelete, addonPath + "/versions/19.0.9.0.0", "", 404, "version not found"},
		{"register without git url", http.MethodPost, "/addons", `{"name":"acme_mrp"}`, 422, `{"field":"git_url","code":"required"`},
		{"register a taken name", http.MethodPost, "/addons", `{"name":"acme_stock","git_url":"https://93.184.215.14/acme/addons.git"}`, 409, "addon name already taken"},
		{"register with ftp", http.MethodPost, "/addons", `{"name":"acme_mrp","git_url":"ftp://git.acme.example/acme/addons.git"}`, 422, ""},
	} {
		w := call(tc.method, tc.path, tc.body)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) {
			t.Errorf("%s: %d %s, want %d %q", tc.name, w.Code, w.Body, tc.status, tc.want)
		}
	}
}
