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

func TestUserAdminRole(t *testing.T) {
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
	users, groups := repository.NewUserRepository(db), repository.NewGroupRepository(db)
	group := models.Group{Name: "acme"}
	if err := groups.Create(&group); err != nil {
		t.Fatal(err)
	}
	if err := groups.EnsureMember(group.ID, member.ID); err != nil {
		t.Fatal(err)
	}

	sessions := auth.NewMemorySessionStore()
	t.Cleanup(sessions.Stop)
	sess, err := sessions.Create(admin.ID, time.Hour, "test", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	h := NewUserHandler(users, groups, sessions)
	r := gin.New()
	r.Use(problem.Handler(slog.New(slog.DiscardHandler)))
	requireAdmin := middleware.RequireAdmin(sessions, users)
	r.GET("/users", requireAdmin, h.List)
	r.PATCH("/users/:id", requireAdmin, h.Update)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sess.ID})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	if w := call(http.MethodPatch, "/users/"+admin.ID.String(), `{"is_admin":false}`); !strings.Contains(w.Body.String(), `"detail":"you cannot take away your own admin role"`) {
		t.Errorf("body = %s", w.Body)
	}
	for _, tc := range []struct {
		name, id, body string
		status         int
	}{
		{"drop own admin role", admin.ID.String(), `{"is_admin":false}`, http.StatusConflict},
		{"make a member admin", member.ID.String(), `{"is_admin":true}`, http.StatusNoContent},
		{"unknown user", uuid.NewString(), `{"is_admin":true}`, http.StatusNotFound},
		{"no role given", member.ID.String(), `{}`, http.StatusUnprocessableEntity},
		{"invalid id", "acme", `{"is_admin":true}`, http.StatusBadRequest},
	} {
		if w := call(http.MethodPatch, "/users/"+tc.id, tc.body); w.Code != tc.status {
			t.Errorf("%s: status = %d, want %d: %s", tc.name, w.Code, tc.status, w.Body)
		}
	}
	if got, err := users.GetByID(member.ID); err != nil || !got.IsAdmin {
		t.Errorf("member is admin = %v, %v", got != nil && got.IsAdmin, err)
	}
	if got, err := users.GetByID(admin.ID); err != nil || !got.IsAdmin {
		t.Errorf("admin lost the role: %v", err)
	}

	w := call(http.MethodGet, "/users", "")
	var listed []userResponse
	if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	for _, u := range listed {
		want := 0
		if u.ID == member.ID {
			want = 1
		}
		if len(u.Groups) != want || (want == 1 && u.Groups[0].Name != "acme") {
			t.Errorf("%s: groups = %+v", u.Username, u.Groups)
		}
	}
	if !strings.Contains(w.Body.String(), `"groups":[]`) {
		t.Errorf("a user without groups lacks an empty list: %s", w.Body)
	}
}
