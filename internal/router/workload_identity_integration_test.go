//go:build integration

package router

import (
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/workload"
)

const (
	ciProvider = "acme-ci"
	ciSubject  = "repo:acme/addons:ref:refs/heads/main"
	refused    = "the token exchange was refused"
)

// fakeIssuer is a CI's OIDC issuer: discovery and JWKS over TLS, and tokens
// signed with its RSA key.
type fakeIssuer struct {
	srv  *httptest.Server
	key  *rsa.PrivateKey
	down atomic.Bool
}

func newFakeIssuer(t *testing.T) *fakeIssuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeIssuer{key: key}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		if f.down.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                f.srv.URL,
			"jwks_uri":                              f.srv.URL + "/jwks",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA",
			"kid": "ci",
			"use": "sig",
			"alg": "RS256",
			"n":   b64(key.N.Bytes()),
			"e":   b64(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	f.srv = httptest.NewTLSServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeIssuer) verifier() *workload.Verifier {
	return workload.NewVerifier([]config.WorkloadIdentityProvider{{Name: ciProvider, Issuer: f.srv.URL}}, testBaseURL, f.srv.Client().Transport)
}

func b64(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func jwtPart(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b64(b)
}

// claims are those of a valid token at now; a test changes what it checks.
func (f *fakeIssuer) claims(now time.Time) map[string]any {
	return map[string]any{
		"iss": f.srv.URL,
		"sub": ciSubject,
		"aud": testBaseURL,
		"iat": now.Unix(),
		"exp": now.Add(5 * time.Minute).Unix(),
	}
}

func (f *fakeIssuer) sign(t *testing.T, claims map[string]any) string {
	t.Helper()
	signed := jwtPart(t, map[string]string{"alg": "RS256", "kid": "ci", "typ": "JWT"}) + "." + jwtPart(t, claims)
	sum := sha256.Sum256([]byte(signed))
	sig, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return signed + "." + b64(sig)
}

type exchangeAnswer struct {
	AccessToken      string `json:"access_token"`
	IssuedTokenType  string `json:"issued_token_type"`
	TokenType        string `json:"token_type"`
	ExpiresIn        int    `json:"expires_in"`
	Scope            string `json:"scope"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

func (e *env) exchange(form url.Values) (int, exchangeAnswer) {
	e.t.Helper()
	w := e.form("/oauth/token", form)
	if w.Header().Get("Cache-Control") != "no-store" {
		e.t.Errorf("token answer without Cache-Control: no-store: %v", w.Header())
	}
	var answer exchangeAnswer
	if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil {
		e.t.Fatalf("%v: %s", err, w.Body)
	}
	return w.Code, answer
}

func exchangeForm(provider, account, token string) url.Values {
	return url.Values{
		"grant_type":                 {"urn:ietf:params:oauth:grant-type:token-exchange"},
		"subject_token_type":         {"urn:ietf:params:oauth:token-type:jwt"},
		"subject_token":              {token},
		"workload_identity_provider": {provider},
		"service_account":            {account},
	}
}

func (e *env) wantRefused(name string, form url.Values) {
	e.t.Helper()
	status, answer := e.exchange(form)
	if status != http.StatusBadRequest || answer.Error != "invalid_request" || answer.ErrorDescription != refused || answer.AccessToken != "" {
		e.t.Errorf("%s: %d %+v, want 400 invalid_request", name, status, answer)
	}
}

func (e *env) serviceAccount(name string) *models.ServiceAccount {
	e.t.Helper()
	sa := &models.ServiceAccount{Name: name}
	if err := e.db.Create(sa).Error; err != nil {
		e.t.Fatal(err)
	}
	return sa
}

func (e *env) bind(sa *models.ServiceAccount, provider, subject string) *models.WorkloadIdentityBinding {
	e.t.Helper()
	b := &models.WorkloadIdentityBinding{ServiceAccountID: sa.ID, Provider: provider, Subject: subject}
	if err := e.db.Create(b).Error; err != nil {
		e.t.Fatal(err)
	}
	return b
}

func TestWorkloadIdentityExchange(t *testing.T) {
	issuer := newFakeIssuer(t)
	e := newEnvWith(t, config.ModePrivate, issuer.verifier())
	sa := e.serviceAccount("acme-ci")
	binding := e.bind(sa, ciProvider, ciSubject)

	status, answer := e.exchange(exchangeForm(ciProvider, sa.Name, issuer.sign(t, issuer.claims(e.now()))))
	if status != http.StatusOK || !strings.HasPrefix(answer.AccessToken, apitoken.WorkloadPrefix) ||
		answer.IssuedTokenType != "urn:ietf:params:oauth:token-type:access_token" || answer.TokenType != "Bearer" ||
		answer.ExpiresIn != 15*60 || answer.Scope != "addons:read" {
		t.Fatalf("exchange: %d %+v", status, answer)
	}

	var issued models.APIToken
	if err := e.db.Where("token_hash = ?", apitoken.Hash(answer.AccessToken)).First(&issued).Error; err != nil {
		t.Fatal(err)
	}
	if issued.ServiceAccountID == nil || *issued.ServiceAccountID != sa.ID || issued.UserID != nil || issued.Name != "workload identity: acme-ci" {
		t.Errorf("issued token = %+v, want one of %s", issued, sa.ID)
	}
	if err := e.db.First(binding, "id = ?", binding.ID).Error; err != nil {
		t.Fatal(err)
	}
	if binding.LastUsedAt == nil {
		t.Error("the binding's last_used_at is not set")
	}

	if w := e.bearer("/registry/v1/addons/acme/sale", answer.AccessToken); w.Code != http.StatusNotFound {
		t.Errorf("registry with the token: %d %s, want 404 for the unknown addon", w.Code, w.Body)
	}

	// The Tokens tab leaves workload identity tokens out.
	_, admin := e.login("acme-admin", true)
	w := e.do(http.MethodGet, "/api/v1/service-accounts/"+sa.ID.String()+"/tokens", "", admin)
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Errorf("tokens of the service account: %d %s, want none", w.Code, w.Body)
	}
	w = e.do(http.MethodGet, "/api/v1/service-accounts/"+sa.ID.String(), "", admin)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"token_count":0`) || !strings.Contains(w.Body.String(), `"last_used_at":`) {
		t.Errorf("service account: %d %s, want no tokens counted but the last use", w.Code, w.Body)
	}

	e.advance(15*time.Minute + time.Second)
	if w := e.bearer("/registry/v1/addons/acme/sale", answer.AccessToken); w.Code != http.StatusUnauthorized {
		t.Errorf("registry after 15 minutes: %d %s, want 401", w.Code, w.Body)
	}
}

func TestWorkloadIdentityRefusals(t *testing.T) {
	issuer := newFakeIssuer(t)
	e := newEnvWith(t, config.ModePrivate, issuer.verifier())
	sa := e.serviceAccount("acme-ci")
	other := e.serviceAccount("acme-other")
	e.bind(sa, ciProvider, "repo:acme/addons:ref:refs/heads/release")
	e.bind(other, ciProvider, ciSubject)

	now := e.now()
	with := func(change func(map[string]any)) string {
		claims := issuer.claims(now)
		change(claims)
		return issuer.sign(t, claims)
	}
	valid := with(func(map[string]any) {})
	unsigned := func(alg string, sign func(string) string) string {
		signed := jwtPart(t, map[string]string{"alg": alg, "typ": "JWT"}) + "." + jwtPart(t, issuer.claims(now))
		return signed + "." + sign(signed)
	}
	hs256 := unsigned("HS256", func(s string) string {
		mac := hmac.New(sha256.New, issuer.key.N.Bytes())
		mac.Write([]byte(s))
		return b64(mac.Sum(nil))
	})
	none := unsigned("none", func(string) string { return "" })

	for _, tc := range []struct {
		name string
		form url.Values
	}{
		{"binding of another service account", exchangeForm(ciProvider, sa.Name, valid)},
		{"wrong audience", exchangeForm(ciProvider, other.Name, with(func(c map[string]any) { c["aud"] = "https://other.acme.example" }))},
		{"wrong issuer", exchangeForm(ciProvider, other.Name, with(func(c map[string]any) { c["iss"] = "https://other.acme.example" }))},
		{"expired", exchangeForm(ciProvider, other.Name, with(func(c map[string]any) { c["exp"] = now.Add(-time.Minute).Unix() }))},
		{"no exp", exchangeForm(ciProvider, other.Name, with(func(c map[string]any) { delete(c, "exp") }))},
		{"no sub", exchangeForm(ciProvider, other.Name, with(func(c map[string]any) { delete(c, "sub") }))},
		{"empty sub", exchangeForm(ciProvider, other.Name, with(func(c map[string]any) { c["sub"] = "" }))},
		{"HS256", exchangeForm(ciProvider, other.Name, hs256)},
		{"alg none", exchangeForm(ciProvider, other.Name, none)},
		{"not a jwt", exchangeForm(ciProvider, other.Name, "acme")},
		{"unknown provider", exchangeForm("acme-unknown", other.Name, valid)},
		{"unknown service account", exchangeForm(ciProvider, "acme-unknown", valid)},
		{"no provider", exchangeForm("", other.Name, valid)},
		{"no service account", exchangeForm(ciProvider, "", valid)},
		{"no subject token", exchangeForm(ciProvider, other.Name, "")},
		{"wrong subject token type", func() url.Values {
			f := exchangeForm(ciProvider, other.Name, valid)
			f.Set("subject_token_type", "urn:ietf:params:oauth:token-type:id_token")
			return f
		}()},
	} {
		e.wantRefused(tc.name, tc.form)
	}

	var count int64
	if err := e.db.Model(&models.APIToken{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("%d tokens issued by refused exchanges", count)
	}

	// The same token works for the service account it is bound to.
	if status, answer := e.exchange(exchangeForm(ciProvider, other.Name, valid)); status != http.StatusOK {
		t.Errorf("exchange for the bound service account: %d %+v", status, answer)
	}
}

func TestWorkloadIdentityPrefix(t *testing.T) {
	issuer := newFakeIssuer(t)
	e := newEnvWith(t, config.ModePrivate, issuer.verifier())
	sa := e.serviceAccount("acme-ci")
	exact := e.bind(sa, ciProvider, "repo:acme/addons:ref:refs/heads/release")
	prefix := e.bind(sa, ciProvider, "repo:acme/addons:*")

	token := func(sub string) string {
		claims := issuer.claims(e.now())
		claims["sub"] = sub
		return issuer.sign(t, claims)
	}
	if status, answer := e.exchange(exchangeForm(ciProvider, sa.Name, token(ciSubject))); status != http.StatusOK {
		t.Fatalf("prefix binding: %d %+v", status, answer)
	}
	e.wantRefused("near miss of the prefix", exchangeForm(ciProvider, sa.Name, token("repo:acme/addons-evil:ref:refs/heads/main")))
	e.wantRefused("the prefix alone", exchangeForm(ciProvider, sa.Name, token("repo:acme/addons:")))

	for _, b := range []*models.WorkloadIdentityBinding{exact, prefix} {
		if err := e.db.First(b, "id = ?", b.ID).Error; err != nil {
			t.Fatal(err)
		}
	}
	if exact.LastUsedAt != nil || prefix.LastUsedAt == nil {
		t.Errorf("last used: exact %v, prefix %v, want only the prefix", exact.LastUsedAt, prefix.LastUsedAt)
	}
}

func TestWorkloadIdentityCleanup(t *testing.T) {
	issuer := newFakeIssuer(t)
	e := newEnvWith(t, config.ModePrivate, issuer.verifier())
	sa := e.serviceAccount("acme-ci")
	e.bind(sa, ciProvider, ciSubject)

	_, first := e.exchange(exchangeForm(ciProvider, sa.Name, issuer.sign(t, issuer.claims(e.now()))))
	e.advance(24 * time.Hour)
	_, kept := e.exchange(exchangeForm(ciProvider, sa.Name, issuer.sign(t, issuer.claims(e.now()))))
	e.advance(15*time.Minute + time.Minute)
	_, last := e.exchange(exchangeForm(ciProvider, sa.Name, issuer.sign(t, issuer.claims(e.now()))))

	var hashes []string
	if err := e.db.Model(&models.APIToken{}).Pluck("token_hash", &hashes).Error; err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{apitoken.Hash(kept.AccessToken): true, apitoken.Hash(last.AccessToken): true}
	if len(hashes) != 2 || !want[hashes[0]] || !want[hashes[1]] || first.AccessToken == "" {
		t.Errorf("tokens left: %d, want the two that expired less than 24 hours ago", len(hashes))
	}
}

func TestWorkloadIdentityOff(t *testing.T) {
	issuer := newFakeIssuer(t)
	e := newEnv(t, config.ModePrivate)
	sa := e.serviceAccount("acme-ci")
	e.bind(sa, ciProvider, ciSubject)

	e.wantRefused("no provider configured", exchangeForm(ciProvider, sa.Name, issuer.sign(t, issuer.claims(e.now()))))

	_, admin := e.login("acme-admin", true)
	if w := e.do(http.MethodGet, "/api/v1/workload-identity/providers", "", admin); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Errorf("providers: %d %s, want none", w.Code, w.Body)
	}
	w := e.do(http.MethodPost, "/api/v1/service-accounts/"+sa.ID.String()+"/workload-identity-bindings", `{"provider":"acme-ci","subject":"repo:acme/addons:*"}`, admin)
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("create binding while off: %d %s, want 422", w.Code, w.Body)
	}
}

// A failed discovery is not kept: the next exchange tries again.
func TestWorkloadIdentityDiscoveryRetry(t *testing.T) {
	issuer := newFakeIssuer(t)
	e := newEnvWith(t, config.ModePrivate, issuer.verifier())
	sa := e.serviceAccount("acme-ci")
	e.bind(sa, ciProvider, ciSubject)

	issuer.down.Store(true)
	e.wantRefused("issuer down", exchangeForm(ciProvider, sa.Name, issuer.sign(t, issuer.claims(e.now()))))
	issuer.down.Store(false)
	if status, answer := e.exchange(exchangeForm(ciProvider, sa.Name, issuer.sign(t, issuer.claims(e.now())))); status != http.StatusOK {
		t.Errorf("exchange once the issuer is back: %d %+v", status, answer)
	}
}

func TestWorkloadIdentityBindingsAPI(t *testing.T) {
	issuer := newFakeIssuer(t)
	e := newEnvWith(t, config.ModePrivate, issuer.verifier())
	sa := e.serviceAccount("acme-ci")
	other := e.serviceAccount("acme-other")
	_, admin := e.login("acme-admin", true)
	_, user := e.login("acme-dev", false)
	path := "/api/v1/service-accounts/" + sa.ID.String() + "/workload-identity-bindings"

	w := e.do(http.MethodGet, "/api/v1/workload-identity/providers", "", admin)
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `[{"name":"acme-ci","issuer":"`+issuer.srv.URL+`"}]` {
		t.Errorf("providers: %d %s", w.Code, w.Body)
	}

	w = e.do(http.MethodPost, path, `{"provider":"acme-ci","subject":"repo:acme/addons:*"}`, admin)
	var created models.WorkloadIdentityBinding
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	if created.ServiceAccountID != sa.ID || created.Provider != ciProvider || created.Subject != "repo:acme/addons:*" || created.LastUsedAt != nil {
		t.Errorf("created = %+v", created)
	}
	if w := e.do(http.MethodPost, path, `{"provider":"acme-ci","subject":"`+ciSubject+`"}`, admin); w.Code != http.StatusCreated {
		t.Errorf("create a second: %d %s", w.Code, w.Body)
	}

	for _, tc := range []struct {
		name, body string
		status     int
		field      string
	}{
		{"duplicate", `{"provider":"acme-ci","subject":"repo:acme/addons:*"}`, 409, ""},
		{"wildcard inside a name", `{"provider":"acme-ci","subject":"repo:acme/app*"}`, 422, "subject"},
		{"wildcard alone", `{"provider":"acme-ci","subject":"*"}`, 422, "subject"},
		{"unknown provider", `{"provider":"acme-unknown","subject":"repo:acme/addons:*"}`, 422, "provider"},
		{"no subject", `{"provider":"acme-ci"}`, 422, "subject"},
	} {
		w := e.do(http.MethodPost, path, tc.body, admin)
		if w.Code != tc.status || (tc.field != "" && !strings.Contains(w.Body.String(), `"field":"`+tc.field+`"`)) {
			t.Errorf("%s: %d %s, want %d on %q", tc.name, w.Code, w.Body, tc.status, tc.field)
		}
	}

	w = e.do(http.MethodGet, path, "", admin)
	var listed []models.WorkloadIdentityBinding
	if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil || w.Code != http.StatusOK {
		t.Fatalf("list: %d %s", w.Code, w.Body)
	}
	if len(listed) != 2 || listed[0].ID != created.ID {
		t.Errorf("listed %+v, want two, oldest first", listed)
	}

	otherPath := "/api/v1/service-accounts/" + other.ID.String() + "/workload-identity-bindings/" + created.ID.String()
	if w := e.do(http.MethodDelete, otherPath, "", admin); w.Code != http.StatusNotFound {
		t.Errorf("delete through another service account: %d %s", w.Code, w.Body)
	}
	for _, tc := range []struct {
		name, method, path, body string
	}{
		{"list", http.MethodGet, path, ""},
		{"create", http.MethodPost, path, `{"provider":"acme-ci","subject":"repo:acme/other:*"}`},
		{"delete", http.MethodDelete, path + "/" + created.ID.String(), ""},
		{"providers", http.MethodGet, "/api/v1/workload-identity/providers", ""},
	} {
		if w := e.do(tc.method, tc.path, tc.body, user); w.Code != http.StatusForbidden {
			t.Errorf("non-admin %s: %d %s, want 403", tc.name, w.Code, w.Body)
		}
		if w := e.do(tc.method, tc.path, tc.body, nil); w.Code != http.StatusUnauthorized {
			t.Errorf("anonymous %s: %d %s, want 401", tc.name, w.Code, w.Body)
		}
	}

	if w := e.do(http.MethodDelete, path+"/"+created.ID.String(), "", admin); w.Code != http.StatusNoContent {
		t.Errorf("delete: %d %s", w.Code, w.Body)
	}
	if w := e.do(http.MethodDelete, path+"/"+created.ID.String(), "", admin); w.Code != http.StatusNotFound {
		t.Errorf("delete twice: %d %s", w.Code, w.Body)
	}

	if w := e.do(http.MethodDelete, "/api/v1/service-accounts/"+sa.ID.String(), "", admin); w.Code != http.StatusNoContent {
		t.Fatalf("delete the service account: %d %s", w.Code, w.Body)
	}
	var left int64
	if err := e.db.Model(&models.WorkloadIdentityBinding{}).Where("service_account_id = ?", sa.ID).Count(&left).Error; err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("%d bindings outlived their service account", left)
	}
}
