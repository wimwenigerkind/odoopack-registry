//go:build integration

package router

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
)

// fakeLogin is a login provider whose code is the subject it signs in.
type fakeLogin struct{ name string }

func (f fakeLogin) Name() string            { return f.name }
func (fakeLogin) Type() auth.ProviderType   { return auth.OIDC }
func (fakeLogin) AllowLogin() bool          { return true }
func (fakeLogin) AllowGitIntegration() bool { return false }
func (fakeLogin) AllowRegister() bool       { return false }
func (fakeLogin) LoginAuthURL(string, string, string) string {
	return "https://login.acme.example/authorize"
}

func (fakeLogin) ExchangeLogin(_ context.Context, code, _, _ string) (auth.LoginResult, error) {
	return auth.LoginResult{Subject: code, Email: code + "@acme.example", EmailVerified: true}, nil
}

// callback returns from provider as the subject, the way a browser does
// after the provider's sign in page.
func (e *env) callback(provider, subject string) *http.Cookie {
	e.t.Helper()
	state := uuid.NewString()
	if err := e.states.Save(state, auth.FlowState{Provider: provider}, time.Minute); err != nil {
		e.t.Fatal(err)
	}
	w := e.do(http.MethodGet, "/auth/"+provider+"/callback?state="+state+"&code="+url.QueryEscape(subject), "", &http.Cookie{Name: "oauth_state", Value: state})
	if w.Code != http.StatusFound {
		e.t.Fatalf("callback of %s: %d %s", subject, w.Code, w.Body)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == auth.SessionCookieName && c.Value != "" {
			return c
		}
	}
	if loc := w.Header().Get("Location"); loc != "/login?error=forbidden" {
		e.t.Errorf("callback of %s without a session went to %q, want /login?error=forbidden", subject, loc)
	}
	return nil
}

func (e *env) personalToken(cookie *http.Cookie) string {
	e.t.Helper()
	w := e.do(http.MethodPost, "/api/v1/me/tokens", `{"name":"ci","scopes":["addons:read"]}`, cookie)
	var created struct{ Token string }
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || w.Code != http.StatusCreated {
		e.t.Fatalf("create token: %d %s", w.Code, w.Body)
	}
	return created.Token
}

// wantAccess checks the session on /api/v1/me and the token on the registry,
// where an unknown addon answers 404 to an accepted token.
func (e *env) wantAccess(name string, cookie *http.Cookie, token string, ok bool) {
	e.t.Helper()
	session, bearer := http.StatusUnauthorized, http.StatusUnauthorized
	if ok {
		session, bearer = http.StatusOK, http.StatusNotFound
	}
	if cookie != nil {
		if w := e.do(http.MethodGet, "/api/v1/me", "", cookie); w.Code != session {
			e.t.Errorf("%s: session %d %s, want %d", name, w.Code, w.Body, session)
		}
	}
	if token != "" {
		if w := e.bearer("/registry/v1/addons/acme/sale", token); w.Code != bearer {
			e.t.Errorf("%s: token %d %s, want %d", name, w.Code, w.Body, bearer)
		}
	}
}

func TestDisableUser(t *testing.T) {
	e := newEnv(t, config.ModePrivate)
	_, admin := e.login("acme-admin", true)
	member, cookie := e.login("acme-dev", false)
	token := e.personalToken(cookie)
	e.wantAccess("before", cookie, token, true)

	code := e.deviceCode("")
	if w := e.do(http.MethodPost, "/api/v1/device/"+code.UserCode, `{"approve":true}`, cookie); w.Code != http.StatusNoContent {
		t.Fatalf("approve: %d %s", w.Code, w.Body)
	}

	if w := e.do(http.MethodPost, "/api/v1/users/"+member.ID.String()+"/disable", "", admin); w.Code != http.StatusNoContent {
		t.Fatalf("disable: %d %s", w.Code, w.Body)
	}
	e.wantAccess("disabled", cookie, token, false)
	e.wantPoll("device sign in approved before", code.DeviceCode, "access_denied")
	var left int64
	if err := e.db.Model(&models.APIToken{}).Where("user_id = ?", member.ID).Count(&left).Error; err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("%d tokens of the disabled user left, want none", left)
	}

	// A sign in that was under way when the admin disabled the user.
	late, err := e.sessions.Create(member.ID, time.Hour, "test", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	e.wantAccess("session created after disabling", &http.Cookie{Name: auth.SessionCookieName, Value: late.ID}, "", false)

	w := e.do(http.MethodGet, "/api/v1/users", "", admin)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"disabled_at":`) {
		t.Errorf("users: %d %s, want the disabled user's disabled_at", w.Code, w.Body)
	}

	if w := e.do(http.MethodPost, "/api/v1/users/"+member.ID.String()+"/enable", "", admin); w.Code != http.StatusNoContent {
		t.Fatalf("enable: %d %s", w.Code, w.Body)
	}
	e.wantAccess("revoked token after enabling", nil, token, false)
	fresh, err := e.sessions.Create(member.ID, time.Hour, "test", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	freshCookie := &http.Cookie{Name: auth.SessionCookieName, Value: fresh.ID}
	e.wantAccess("enabled", freshCookie, e.personalToken(freshCookie), true)
	if w := e.do(http.MethodGet, "/api/v1/users", "", admin); strings.Contains(w.Body.String(), `"disabled_at":`) {
		t.Errorf("users after enabling: %s, want no disabled_at", w.Body)
	}
}

func TestDisableUserRefusals(t *testing.T) {
	e := newEnv(t, config.ModePrivate)
	self, admin := e.login("acme-admin", true)
	other, _ := e.login("acme-other-admin", true)
	_, member := e.login("acme-dev", false)

	for _, tc := range []struct {
		name   string
		id     string
		cookie *http.Cookie
		status int
	}{
		{"yourself", self.ID.String(), admin, http.StatusConflict},
		{"as a member", other.ID.String(), member, http.StatusForbidden},
		{"unknown user", uuid.NewString(), admin, http.StatusNotFound},
		{"not a uuid", "acme", admin, http.StatusBadRequest},
		{"anonymous", other.ID.String(), nil, http.StatusUnauthorized},
	} {
		if w := e.do(http.MethodPost, "/api/v1/users/"+tc.id+"/disable", "", tc.cookie); w.Code != tc.status {
			t.Errorf("disable %s: %d %s, want %d", tc.name, w.Code, w.Body, tc.status)
		}
	}
	if w := e.do(http.MethodPost, "/api/v1/users/"+other.ID.String()+"/enable", "", member); w.Code != http.StatusForbidden {
		t.Errorf("enable as a member: %d %s, want 403", w.Code, w.Body)
	}

	// Another admin may go while one stays.
	if w := e.do(http.MethodPost, "/api/v1/users/"+other.ID.String()+"/disable", "", admin); w.Code != http.StatusNoContent {
		t.Errorf("disable another admin: %d %s", w.Code, w.Body)
	}
}

func TestDisabledUserCannotSignIn(t *testing.T) {
	e := newEnvDeps(t, config.ModePrivate, func(d *Deps) {
		d.Auth = auth.NewRegistry(map[string]auth.Provider{"acme": fakeLogin{"acme"}, "backup": fakeLogin{"backup"}})
	})
	_, admin := e.login("acme-admin", true)
	member, _ := e.login("acme-dev", false)
	for _, id := range []models.Identity{{Provider: "acme", Subject: "acme-sso"}, {Provider: "backup", Subject: "acme-backup"}} {
		id.UserID = member.ID
		if err := e.db.Create(&id).Error; err != nil {
			t.Fatal(err)
		}
	}
	if e.callback("acme", "acme-sso") == nil {
		t.Fatal("sign in before disabling failed")
	}

	if w := e.do(http.MethodPost, "/api/v1/users/"+member.ID.String()+"/disable", "", admin); w.Code != http.StatusNoContent {
		t.Fatalf("disable: %d %s", w.Code, w.Body)
	}
	if e.callback("acme", "acme-sso") != nil {
		t.Error("a disabled user signed in")
	}
	if e.callback("backup", "acme-backup") != nil {
		t.Error("a disabled user signed in with a linked identity")
	}

	if w := e.do(http.MethodPost, "/api/v1/users/"+member.ID.String()+"/enable", "", admin); w.Code != http.StatusNoContent {
		t.Fatalf("enable: %d %s", w.Code, w.Body)
	}
	cookie := e.callback("backup", "acme-backup")
	if cookie == nil {
		t.Fatal("sign in after enabling failed")
	}
	e.wantAccess("signed in after enabling", cookie, "", true)
}

func TestSuspendServiceAccount(t *testing.T) {
	issuer := newFakeIssuer(t)
	e := newEnvWith(t, config.ModePrivate, issuer.verifier())
	_, admin := e.login("acme-admin", true)
	_, member := e.login("acme-dev", false)
	sa := e.serviceAccount("acme-ci")
	e.bind(sa, ciProvider, ciSubject)
	base := "/api/v1/service-accounts/" + sa.ID.String()

	w := e.do(http.MethodPost, base+"/tokens", `{"name":"deploy","scopes":["addons:read"]}`, admin)
	var created struct{ Token string }
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || w.Code != http.StatusCreated {
		t.Fatalf("create token: %d %s", w.Code, w.Body)
	}
	exchange := func() string {
		t.Helper()
		status, answer := e.exchange(exchangeForm(ciProvider, sa.Name, issuer.sign(t, issuer.claims(e.now()))))
		if status != http.StatusOK || !strings.HasPrefix(answer.AccessToken, apitoken.WorkloadPrefix) {
			t.Fatalf("exchange: %d %+v", status, answer)
		}
		return answer.AccessToken
	}
	workload := exchange()
	e.wantAccess("service account token", nil, created.Token, true)
	e.wantAccess("workload token", nil, workload, true)

	if w := e.do(http.MethodPost, base+"/suspend", "", member); w.Code != http.StatusForbidden {
		t.Errorf("suspend as a member: %d %s, want 403", w.Code, w.Body)
	}
	if w := e.do(http.MethodPost, "/api/v1/service-accounts/"+uuid.NewString()+"/suspend", "", admin); w.Code != http.StatusNotFound {
		t.Errorf("suspend an unknown service account: %d %s, want 404", w.Code, w.Body)
	}
	if w := e.do(http.MethodPost, base+"/suspend", "", admin); w.Code != http.StatusNoContent {
		t.Fatalf("suspend: %d %s", w.Code, w.Body)
	}
	e.wantAccess("suspended service account token", nil, created.Token, false)
	e.wantAccess("suspended workload token", nil, workload, false)
	e.wantRefused("exchange for a suspended service account", exchangeForm(ciProvider, sa.Name, issuer.sign(t, issuer.claims(e.now()))))
	for _, path := range []string{base, "/api/v1/service-accounts"} {
		if w := e.do(http.MethodGet, path, "", admin); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"suspended_at":`) {
			t.Errorf("%s: %d %s, want suspended_at", path, w.Code, w.Body)
		}
	}

	if w := e.do(http.MethodPost, base+"/resume", "", admin); w.Code != http.StatusNoContent {
		t.Fatalf("resume: %d %s", w.Code, w.Body)
	}
	e.wantAccess("resumed service account token", nil, created.Token, true)
	e.wantAccess("resumed workload token", nil, workload, true)
	e.wantAccess("workload token exchanged after resuming", nil, exchange(), true)
	if w := e.do(http.MethodGet, base, "", admin); strings.Contains(w.Body.String(), `"suspended_at":`) {
		t.Errorf("service account after resuming: %s, want no suspended_at", w.Body)
	}
}

func TestTokenMaxLifetime(t *testing.T) {
	e := newEnvDeps(t, config.ModePrivate, func(d *Deps) { d.Tokens.MaxLifetimeDays = 30 })
	user, cookie := e.login("acme-dev", false)

	w := e.do(http.MethodPost, "/api/v1/me/tokens", `{"name":"ci","scopes":["addons:read"],"expires_in_days":31}`, cookie)
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "must be at most 30") {
		t.Errorf("31 days: %d %s, want 422 at most 30", w.Code, w.Body)
	}
	var issued models.APIToken
	if err := e.db.Where("token_hash = ?", apitoken.Hash(e.personalToken(cookie))).First(&issued).Error; err != nil {
		t.Fatal(err)
	}
	if lifetime := issued.ExpiresAt.Sub(issued.CreatedAt); lifetime != 30*24*time.Hour {
		t.Errorf("token without a lifetime lives %s, want the 30 days maximum", lifetime)
	}

	// Tokens issued before the maximum went down to 30 days, or before every
	// token had to expire.
	now := e.now()
	for _, tc := range []struct {
		name      string
		createdAt time.Time
		expiresAt *time.Time
		ok        bool
	}{
		{"within the maximum", now.Add(-24 * time.Hour), new(now.Add(29 * 24 * time.Hour)), true},
		{"beyond the maximum", now, new(now.Add(31 * 24 * time.Hour)), false},
		{"beyond the maximum and expiring soon", now.Add(-60 * 24 * time.Hour), new(now.Add(time.Hour)), false},
		{"without expiry", now, nil, false},
	} {
		plain, err := apitoken.Generate(apitoken.PersonalPrefix)
		if err != nil {
			t.Fatal(err)
		}
		prefix, lastFour := apitoken.DisplayParts(plain)
		tok := models.APIToken{Base: models.Base{CreatedAt: tc.createdAt}, UserID: &user.ID, Name: tc.name, TokenHash: apitoken.Hash(plain),
			Prefix: prefix, LastFour: lastFour, Scopes: []string{apitoken.ScopeAddonsRead}, ExpiresAt: tc.expiresAt}
		if err := e.db.Create(&tok).Error; err != nil {
			t.Fatal(err)
		}
		e.wantAccess(tc.name, nil, plain, tc.ok)
	}
}
