//go:build integration

package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/database"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/testdb"
)

func TestRequireAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.Open(t, database.Open)
	if err := database.Migrate(t.Context(), db, nil); err != nil {
		t.Fatal(err)
	}
	disabledAt := time.Now()
	admin := models.User{Username: "acme-admin", Email: "admin@acme.example", IsAdmin: true}
	member := models.User{Username: "acme-member", Email: "member@acme.example"}
	disabled := models.User{Username: "acme-gone", Email: "gone@acme.example", IsAdmin: true, DisabledAt: &disabledAt}
	for _, u := range []*models.User{&admin, &member, &disabled} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	sessions := auth.NewMemorySessionStore()
	t.Cleanup(sessions.Stop)
	r := gin.New()
	r.GET("/", RequireAdmin(sessions, repository.NewUserRepository(db)), func(c *gin.Context) { c.Status(http.StatusOK) })
	call := func(u models.User) int {
		sess, err := sessions.Create(u.ID, time.Hour, "test", "127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sess.ID})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}

	if got := call(admin); got != http.StatusOK {
		t.Errorf("admin: status = %d, want 200", got)
	}
	if got := call(member); got != http.StatusForbidden {
		t.Errorf("member: status = %d, want 403", got)
	}
	if got := call(disabled); got != http.StatusUnauthorized {
		t.Errorf("disabled admin: status = %d, want 401", got)
	}
	if err := db.Exec("DROP TABLE users CASCADE").Error; err != nil {
		t.Fatal(err)
	}
	if got := call(admin); got != http.StatusInternalServerError {
		t.Errorf("failed lookup: status = %d, want 500", got)
	}
}
