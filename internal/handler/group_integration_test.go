//go:build integration

package handler

import (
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
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/testdb"
)

func TestGroupAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.Open(t, database.Connect)
	if err := database.Migrate(db, nil); err != nil {
		t.Fatal(err)
	}
	admin := models.User{Username: "acme-admin", Email: "admin@acme.example", IsAdmin: true}
	member := models.User{Username: "acme-member", Email: "member@acme.example"}
	for _, u := range []*models.User{&admin, &member} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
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
	h := NewGroupHandler(groups)
	r := gin.New()
	requireAdmin := middleware.RequireAdmin(sessions, users)
	r.POST("/groups", requireAdmin, h.Create)
	r.POST("/groups/:id/members", requireAdmin, h.AddMember)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sess.ID})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	membersPath := "/groups/" + group.ID.String() + "/members"
	addMember := `{"user_id":"` + member.ID.String() + `"}`

	for _, tc := range []struct {
		name, path, body string
		status           int
	}{
		{"new group", "/groups", `{"name":"acme-ci"}`, http.StatusCreated},
		{"same name", "/groups", `{"name":"acme"}`, http.StatusConflict},
		{"add member", membersPath, addMember, http.StatusNoContent},
		{"add member again", membersPath, addMember, http.StatusNoContent},
	} {
		if w := call(http.MethodPost, tc.path, tc.body); w.Code != tc.status {
			t.Errorf("%s: status = %d, want %d: %s", tc.name, w.Code, tc.status, w.Body)
		}
	}
	members, err := groups.ListMembers(group.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 1 {
		t.Errorf("members = %+v, want one", members)
	}
}
