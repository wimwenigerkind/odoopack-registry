//go:build integration

package handler

import (
	"encoding/json"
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

func TestGroupAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.Open(t, database.Open)
	if err := database.Migrate(t.Context(), db, nil); err != nil {
		t.Fatal(err)
	}
	admin := models.User{Username: "acme-admin", Email: "admin@acme.example", IsAdmin: true}
	member := models.User{Username: "acme-member", Email: "member@acme.example"}
	for _, u := range []*models.User{&admin, &member} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := models.Repo{GitURL: "https://git.acme.example/acme/addons.git", OwnerID: admin.ID}
	if err := db.Create(&repo).Error; err != nil {
		t.Fatal(err)
	}
	addon := models.Addon{Name: "acme_sale", RepoID: repo.ID}
	if err := db.Create(&addon).Error; err != nil {
		t.Fatal(err)
	}
	users, groups := repository.NewUserRepository(db), repository.NewGroupRepository(db)
	group := models.Group{Name: "acme"}
	if err := groups.Create(&group); err != nil {
		t.Fatal(err)
	}

	sessions := auth.NewMemorySessionStore()
	t.Cleanup(sessions.Stop)
	sess, err := sessions.Create(admin.ID, time.Hour, "test", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	h := NewGroupHandler(groups, users, repository.NewAddonRepository(db))
	r := gin.New()
	r.Use(problem.Handler(slog.New(slog.DiscardHandler)))
	requireAdmin := middleware.RequireAdmin(sessions, users)
	r.POST("/groups", requireAdmin, h.Create)
	r.DELETE("/groups/:id", requireAdmin, h.Delete)
	r.POST("/groups/:id/members", requireAdmin, h.AddMember)
	r.DELETE("/groups/:id/members/:user_id", requireAdmin, h.RemoveMember)
	r.GET("/groups/:id/members", requireAdmin, h.ListMembers)
	r.POST("/groups/:id/addons", requireAdmin, h.GrantAddon)
	r.DELETE("/groups/:id/addons/:addon_id", requireAdmin, h.RevokeAddon)
	r.GET("/groups/:id/addons", requireAdmin, h.ListAddons)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sess.ID})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	groupPath := "/groups/" + group.ID.String()
	unknownPath := "/groups/" + uuid.NewString()
	addMember := `{"user_id":"` + member.ID.String() + `"}`
	grant := `{"addon_id":"` + addon.ID.String() + `","role":"read"}`

	for _, tc := range []struct {
		name, method, path, body string
		status                   int
	}{
		{"new group", http.MethodPost, "/groups", `{"name":"acme-ci"}`, http.StatusCreated},
		{"same name", http.MethodPost, "/groups", `{"name":"acme"}`, http.StatusConflict},
		{"add member", http.MethodPost, groupPath + "/members", addMember, http.StatusNoContent},
		{"add member again", http.MethodPost, groupPath + "/members", addMember, http.StatusNoContent},
		{"add unknown user", http.MethodPost, groupPath + "/members", `{"user_id":"` + uuid.NewString() + `"}`, http.StatusNotFound},
		{"grant addon", http.MethodPost, groupPath + "/addons", grant, http.StatusNoContent},
		{"grant unknown addon", http.MethodPost, groupPath + "/addons", `{"addon_id":"` + uuid.NewString() + `","role":"read"}`, http.StatusNotFound},
		{"add member to unknown group", http.MethodPost, unknownPath + "/members", addMember, http.StatusNotFound},
		{"remove member of unknown group", http.MethodDelete, unknownPath + "/members/" + member.ID.String(), "", http.StatusNotFound},
		{"members of unknown group", http.MethodGet, unknownPath + "/members", "", http.StatusNotFound},
		{"grant to unknown group", http.MethodPost, unknownPath + "/addons", grant, http.StatusNotFound},
		{"revoke of unknown group", http.MethodDelete, unknownPath + "/addons/" + addon.ID.String(), "", http.StatusNotFound},
		{"grants of unknown group", http.MethodGet, unknownPath + "/addons", "", http.StatusNotFound},
		{"delete unknown group", http.MethodDelete, unknownPath, "", http.StatusNotFound},
	} {
		if w := call(tc.method, tc.path, tc.body); w.Code != tc.status {
			t.Errorf("%s: status = %d, want %d: %s", tc.name, w.Code, tc.status, w.Body)
		}
	}
	w := call(http.MethodGet, groupPath+"/addons", "")
	var grants []repository.AddonGrant
	if err := json.Unmarshal(w.Body.Bytes(), &grants); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	if len(grants) != 1 || grants[0].AddonName != "acme_sale" || grants[0].Visibility != models.VisibilityPublic {
		t.Errorf("grants = %+v", grants)
	}

	members, err := groups.ListMembers(group.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 1 {
		t.Errorf("members = %+v, want one", members)
	}
	var orphans int64
	if err := db.Model(&models.GroupMembership{}).Where("group_id <> ?", group.ID).Count(&orphans).Error; err != nil {
		t.Fatal(err)
	}
	if orphans != 0 {
		t.Errorf("%d memberships of unknown groups", orphans)
	}
}
