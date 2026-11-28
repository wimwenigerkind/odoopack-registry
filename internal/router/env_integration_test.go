//go:build integration

package router

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/crypto"
	"github.com/wimwenigerkind/odoopack-registry/internal/database"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/storage"
	"github.com/wimwenigerkind/odoopack-registry/internal/testdb"
	"github.com/wimwenigerkind/odoopack-registry/internal/workload"
	"gorm.io/gorm"
)

const testBaseURL = "https://registry.acme.example"

// env is the engine production serves, on a migrated schema of its own.
type env struct {
	t        *testing.T
	db       *gorm.DB
	sessions auth.SessionStore
	states   auth.StateStore
	engine   *gin.Engine
	// offset moves the clock of the engine, not of the session store.
	offset atomic.Int64
}

func newEnv(t *testing.T, mode config.Mode) *env {
	t.Helper()
	return newEnvWith(t, mode, nil)
}

// newEnvWith turns workload identity on with verifier.
func newEnvWith(t *testing.T, mode config.Mode, verifier *workload.Verifier) *env {
	t.Helper()
	return newEnvDeps(t, mode, func(d *Deps) { d.WorkloadIdentity = verifier })
}

// newEnvDeps lets change adjust the dependencies before the engine is built.
func newEnvDeps(t *testing.T, mode config.Mode, change func(*Deps)) *env {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := testdb.Open(t, database.Open)
	if err := database.Migrate(t.Context(), db, nil); err != nil {
		t.Fatal(err)
	}
	cipher, err := crypto.NewCipher(make([]byte, crypto.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.NewLocalStorage(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sessions, states := auth.NewMemorySessionStore(), auth.NewMemoryStateStore()
	t.Cleanup(sessions.Stop)
	t.Cleanup(states.Stop)
	e := &env{t: t, db: db, sessions: sessions, states: states}
	d := Deps{
		DB:       db,
		Cipher:   cipher,
		Storage:  store,
		Auth:     auth.NewRegistry(nil),
		States:   states,
		Sessions: sessions,
		Limits:   config.Limits{SyncInterval: time.Minute},
		Tokens:   config.Tokens{MaxLifetimeDays: apitoken.DefaultMaxLifetimeDays},
		Mode:     mode,
		BaseURL:  testBaseURL,
		Log:      slog.New(slog.DiscardHandler),
		Now:      e.now,
	}
	change(&d)
	engine, err := New(d)
	if err != nil {
		t.Fatal(err)
	}
	e.engine = engine
	return e
}

func (e *env) now() time.Time {
	return time.Now().Add(time.Duration(e.offset.Load()))
}

func (e *env) advance(d time.Duration) {
	e.offset.Add(int64(d))
}

// login creates a user and returns the cookie of a session for them.
func (e *env) login(name string, admin bool) (*models.User, *http.Cookie) {
	e.t.Helper()
	u := &models.User{Username: name, Email: name + "@acme.example", IsAdmin: admin}
	if err := e.db.Create(u).Error; err != nil {
		e.t.Fatal(err)
	}
	sess, err := e.sessions.Create(u.ID, time.Hour, "test", "127.0.0.1")
	if err != nil {
		e.t.Fatal(err)
	}
	return u, &http.Cookie{Name: auth.SessionCookieName, Value: sess.ID}
}

// do sends a request as the browser of cookie would, or anonymously for nil.
func (e *env) do(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Origin", testBaseURL)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	e.engine.ServeHTTP(w, req)
	return w
}
