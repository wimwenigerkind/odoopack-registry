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
	"gorm.io/gorm"
)

func TestAdminLookedUpOncePerRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.Open(t, database.Open)
	if err := database.Migrate(t.Context(), db, nil); err != nil {
		t.Fatal(err)
	}
	user := models.User{Username: "acme-admin", IsAdmin: true}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	lookups := 0
	if err := db.Callback().Query().After("gorm:query").Register("count_users", func(tx *gorm.DB) {
		if strings.Contains(tx.Statement.SQL.String(), `"users"`) {
			lookups++
		}
	}); err != nil {
		t.Fatal(err)
	}
	sessions := auth.NewMemorySessionStore()
	t.Cleanup(sessions.Stop)
	sess, err := sessions.Create(user.ID, time.Hour, "test", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	users := repository.NewUserRepository(db)
	r := gin.New()
	r.GET("/", middleware.RequireAuth(sessions, users), func(c *gin.Context) {
		for range 3 {
			if admin, err := currentUserIsAdmin(c, users); err != nil || !admin {
				t.Errorf("admin = %v, %v", admin, err)
			}
		}
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sess.ID})
	r.ServeHTTP(httptest.NewRecorder(), req)
	if lookups != 1 {
		t.Errorf("%d lookups of users, want 1", lookups)
	}
}
