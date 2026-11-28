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
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/database"
	"github.com/wimwenigerkind/odoopack-registry/internal/middleware"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/testdb"
	"github.com/wimwenigerkind/odoopack-registry/internal/tokenissuer"
)

func TestServiceAccountAdmin(t *testing.T) {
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
	accounts, tokens := repository.NewServiceAccountRepository(db), repository.NewAPITokenRepository(db)
	group := models.Group{Name: "acme"}
	if err := groups.Create(&group); err != nil {
		t.Fatal(err)
	}

	sessions := auth.NewMemorySessionStore()
	t.Cleanup(sessions.Stop)
	session := func(u models.User) string {
		sess, err := sessions.Create(u.ID, time.Hour, "test", "127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		return sess.ID
	}
	adminSession, memberSession := session(admin), session(member)

	h := NewServiceAccountHandler(accounts, groups, tokens, tokenissuer.New(tokens, time.Now, apitoken.DefaultMaxLifetimeDays))
	problem.UseJSONFieldNames()
	r := gin.New()
	r.Use(problem.Handler(slog.New(slog.DiscardHandler)))
	requireAdmin := middleware.RequireAdmin(sessions, users)
	r.GET("/groups/:id/service-accounts", requireAdmin, h.ListOfGroup)
	r.POST("/groups/:id/service-accounts", requireAdmin, h.AddToGroup)
	r.DELETE("/groups/:id/service-accounts/:service_account_id", requireAdmin, h.RemoveFromGroup)
	r.POST("/service-accounts", requireAdmin, h.Create)
	r.GET("/service-accounts", requireAdmin, h.ListAll)
	r.GET("/service-accounts/:id", requireAdmin, h.Get)
	r.DELETE("/service-accounts/:id", requireAdmin, h.Delete)
	r.POST("/service-accounts/:id/tokens", requireAdmin, h.CreateToken)
	r.GET("/service-accounts/:id/tokens", requireAdmin, h.ListTokens)
	r.DELETE("/service-accounts/:id/tokens/:token_id", requireAdmin, h.DeleteToken)
	callAs := func(sessionID, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sessionID})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	call := func(method, path, body string) *httptest.ResponseRecorder {
		return callAs(adminSession, method, path, body)
	}
	decode := func(w *httptest.ResponseRecorder, v any) {
		t.Helper()
		if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
			t.Fatalf("%v: %s", err, w.Body)
		}
	}
	expect := func(name string, w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("%s: status = %d, want %d: %s", name, w.Code, status, w.Body)
		}
	}

	expect("member creates", callAs(memberSession, http.MethodPost, "/service-accounts", `{"name":"acme-ci"}`), http.StatusForbidden)
	expect("no session", callAs("", http.MethodGet, "/service-accounts", ""), http.StatusUnauthorized)

	w := call(http.MethodPost, "/service-accounts", `{"name":"acme-ci"}`)
	expect("create", w, http.StatusCreated)
	var account models.ServiceAccount
	decode(w, &account)
	if account.Name != "acme-ci" {
		t.Fatalf("created %+v", account)
	}
	expect("same name", call(http.MethodPost, "/service-accounts", `{"name":"acme-ci"}`), http.StatusConflict)
	expect("no name", call(http.MethodPost, "/service-accounts", `{}`), http.StatusUnprocessableEntity)

	groupPath := "/groups/" + group.ID.String() + "/service-accounts"
	add := `{"service_account_id":"` + account.ID.String() + `"}`
	expect("add to group", call(http.MethodPost, groupPath, add), http.StatusNoContent)
	expect("add again", call(http.MethodPost, groupPath, add), http.StatusNoContent)
	expect("add to unknown group", call(http.MethodPost, "/groups/"+uuid.NewString()+"/service-accounts", add), http.StatusNotFound)
	expect("add to invalid group id", call(http.MethodPost, "/groups/acme/service-accounts", add), http.StatusBadRequest)
	expect("add unknown account", call(http.MethodPost, groupPath, `{"service_account_id":"`+uuid.NewString()+`"}`), http.StatusNotFound)
	expect("add without account", call(http.MethodPost, groupPath, `{}`), http.StatusUnprocessableEntity)

	w = call(http.MethodGet, groupPath, "")
	expect("list of group", w, http.StatusOK)
	var listed []repository.GroupServiceAccount
	decode(w, &listed)
	if len(listed) != 1 || listed[0].ID != account.ID || listed[0].AddedAt.IsZero() {
		t.Errorf("group lists %+v", listed)
	}

	accountPath := "/service-accounts/" + account.ID.String()
	w = call(http.MethodGet, accountPath, "")
	expect("get", w, http.StatusOK)
	var one repository.ServiceAccountSummary
	decode(w, &one)
	if one.Name != "acme-ci" || len(one.Groups) != 1 || one.Groups[0].ID != group.ID {
		t.Errorf("get %+v", one)
	}
	expect("get unknown", call(http.MethodGet, "/service-accounts/"+uuid.NewString(), ""), http.StatusNotFound)
	w = call(http.MethodPost, accountPath+"/tokens", `{"name":"deploy","scopes":["addons:sync","addons:read"]}`)
	expect("create token", w, http.StatusCreated)
	var created createTokenResponse
	decode(w, &created)
	if !strings.HasPrefix(created.Token, apitoken.ServiceAccountPrefix) {
		t.Errorf("token %q lacks %q", created.Token, apitoken.ServiceAccountPrefix)
	}
	stored, err := tokens.GetByHash(apitoken.Hash(created.Token))
	if err != nil {
		t.Fatal(err)
	}
	if stored.ServiceAccountID == nil || *stored.ServiceAccountID != account.ID || stored.UserID != nil {
		t.Errorf("token owner: user %v, service account %v", stored.UserID, stored.ServiceAccountID)
	}
	expect("token of unknown account", call(http.MethodPost, "/service-accounts/"+uuid.NewString()+"/tokens", `{"name":"deploy","scopes":["addons:read"]}`), http.StatusNotFound)
	expect("token without scopes", call(http.MethodPost, accountPath+"/tokens", `{"name":"deploy","scopes":[]}`), http.StatusUnprocessableEntity)

	w = call(http.MethodGet, accountPath+"/tokens", "")
	expect("list tokens", w, http.StatusOK)
	var listedTokens []models.APIToken
	decode(w, &listedTokens)
	if len(listedTokens) != 1 || listedTokens[0].ID != created.ID {
		t.Errorf("account lists tokens %+v", listedTokens)
	}

	w = call(http.MethodGet, "/service-accounts", "")
	expect("overview", w, http.StatusOK)
	var summaries []repository.ServiceAccountSummary
	decode(w, &summaries)
	if len(summaries) != 1 || len(summaries[0].Groups) != 1 || summaries[0].Groups[0].Name != "acme" || summaries[0].TokenCount != 1 {
		t.Errorf("overview %+v", summaries)
	}

	expect("remove from group", call(http.MethodDelete, groupPath+"/"+account.ID.String(), ""), http.StatusNoContent)
	w = call(http.MethodGet, accountPath, "")
	expect("get after leaving the group", w, http.StatusOK)
	decode(w, &one)
	if len(one.Groups) != 0 {
		t.Errorf("groups after leaving %+v", one.Groups)
	}

	other := models.ServiceAccount{Name: "acme-backup"}
	if err := accounts.Create(&other); err != nil {
		t.Fatal(err)
	}
	expect("token through another account", call(http.MethodDelete, "/service-accounts/"+other.ID.String()+"/tokens/"+created.ID.String(), ""), http.StatusNotFound)

	second := call(http.MethodPost, accountPath+"/tokens", `{"name":"second","scopes":["addons:read"]}`)
	expect("second token", second, http.StatusCreated)
	expect("revoke token", call(http.MethodDelete, accountPath+"/tokens/"+created.ID.String(), ""), http.StatusNoContent)
	if _, err := tokens.GetByHash(apitoken.Hash(created.Token)); err == nil {
		t.Error("revoked token is still stored")
	}

	var secondToken createTokenResponse
	decode(second, &secondToken)
	expect("delete account", call(http.MethodDelete, accountPath, ""), http.StatusNoContent)
	if _, err := tokens.GetByHash(apitoken.Hash(secondToken.Token)); err == nil {
		t.Error("a token outlived its service account")
	}
	expect("tokens of deleted account", call(http.MethodGet, accountPath+"/tokens", ""), http.StatusNotFound)
	expect("delete again", call(http.MethodDelete, accountPath, ""), http.StatusNotFound)
}
