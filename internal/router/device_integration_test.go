//go:build integration

package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
)

type deviceCode struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

type deviceToken struct {
	AccessToken      string `json:"access_token"`
	TokenType        string `json:"token_type"`
	ExpiresIn        int    `json:"expires_in"`
	Scope            string `json:"scope"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

// form posts as the CLI does: form-encoded, without Origin or cookie.
func (e *env) form(path string, values url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	e.engine.ServeHTTP(w, req)
	return w
}

func (e *env) deviceCode(scope string) deviceCode {
	e.t.Helper()
	w := e.form("/oauth/device/code", url.Values{"client_id": {"odoopack-cli"}, "scope": {scope}})
	var code deviceCode
	if err := json.Unmarshal(w.Body.Bytes(), &code); err != nil || w.Code != http.StatusOK {
		e.t.Fatalf("device code: %d %s", w.Code, w.Body)
	}
	return code
}

func (e *env) poll(deviceCode string) (int, deviceToken) {
	e.t.Helper()
	w := e.form("/oauth/token", url.Values{
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		"client_id":   {"odoopack-cli"},
		"device_code": {deviceCode},
	})
	if w.Header().Get("Cache-Control") != "no-store" {
		e.t.Errorf("token answer without Cache-Control: no-store: %v", w.Header())
	}
	var tok deviceToken
	if err := json.Unmarshal(w.Body.Bytes(), &tok); err != nil {
		e.t.Fatalf("%v: %s", err, w.Body)
	}
	return w.Code, tok
}

func (e *env) wantPoll(name, deviceCode, wantError string) {
	e.t.Helper()
	status, tok := e.poll(deviceCode)
	if status != http.StatusBadRequest || tok.Error != wantError || tok.ErrorDescription == "" {
		e.t.Errorf("%s: %d %+v, want 400 %s", name, status, tok, wantError)
	}
}

func TestDeviceFlow(t *testing.T) {
	e := newEnv(t, config.ModePrivate)
	user, cookie := e.login("acme-dev", false)
	_, other := e.login("acme-other", false)

	w := e.form("/oauth/device/code", url.Values{"client_id": {"odoopack-cli"}})
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("device code answer without Cache-Control: no-store")
	}
	var code deviceCode
	if err := json.Unmarshal(w.Body.Bytes(), &code); err != nil || w.Code != http.StatusOK {
		t.Fatalf("device code: %d %s", w.Code, w.Body)
	}
	if !regexp.MustCompile(`^[BCDFGHJKLMNPQRSTVWXZ]{4}-[BCDFGHJKLMNPQRSTVWXZ]{4}$`).MatchString(code.UserCode) {
		t.Errorf("user code %q is not XXXX-XXXX", code.UserCode)
	}
	if code.DeviceCode == "" || code.VerificationURI != testBaseURL+"/login/device" ||
		code.VerificationURIComplete != testBaseURL+"/login/device?user_code="+code.UserCode ||
		code.ExpiresIn != 600 || code.Interval != 5 {
		t.Errorf("device code = %+v", code)
	}
	var stored models.DeviceAuthorization
	if err := e.db.First(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if stored.DeviceCodeHash != apitoken.Hash(code.DeviceCode) {
		t.Error("the device code is not stored as its hash")
	}

	e.wantPoll("first poll", code.DeviceCode, "authorization_pending")
	e.wantPoll("poll at once", code.DeviceCode, "slow_down")
	e.advance(10 * time.Second)
	e.wantPoll("poll after the longer interval", code.DeviceCode, "authorization_pending")
	e.advance(5 * time.Second)
	e.wantPoll("poll after the first interval", code.DeviceCode, "slow_down")

	// Any case, with or without the dash.
	path := "/api/v1/device/" + strings.ToLower(strings.ReplaceAll(code.UserCode, "-", ""))
	w = e.do(http.MethodGet, path, "", cookie)
	var pending struct {
		UserCode  string    `json:"user_code"`
		Scopes    []string  `json:"scopes"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &pending); err != nil || w.Code != http.StatusOK {
		t.Fatalf("browser get: %d %s", w.Code, w.Body)
	}
	if pending.UserCode != code.UserCode || !slices.Equal(pending.Scopes, []string{"addons:read"}) || pending.ExpiresAt.IsZero() {
		t.Errorf("browser get = %+v", pending)
	}

	for _, tc := range []struct {
		name, body string
		cookie     *http.Cookie
		status     int
		want       string
	}{
		{"anonymous approve", `{"approve":true}`, nil, 401, "not authenticated"},
		{"no decision", `{}`, cookie, 422, "the request has invalid fields"},
		{"approve", `{"approve":true}`, cookie, 204, ""},
		{"approve twice", `{"approve":true}`, cookie, 409, "the device code is no longer pending"},
		{"deny after approval", `{"approve":false}`, other, 409, "the device code is no longer pending"},
	} {
		w := e.do(http.MethodPost, "/api/v1/device/"+code.UserCode, tc.body, tc.cookie)
		if w.Code != tc.status || detail(t, w) != tc.want {
			t.Errorf("%s: %d %s, want %d %s", tc.name, w.Code, w.Body, tc.status, tc.want)
		}
	}

	status, tok := e.poll(code.DeviceCode)
	if status != http.StatusOK || !strings.HasPrefix(tok.AccessToken, apitoken.PersonalPrefix) || tok.TokenType != "Bearer" ||
		tok.Scope != "addons:read" || tok.ExpiresIn != apitoken.DefaultLifetimeDays*24*60*60 {
		t.Fatalf("redeem: %d %+v", status, tok)
	}
	e.wantPoll("redeem twice", code.DeviceCode, "invalid_grant")

	var issued models.APIToken
	if err := e.db.Where("token_hash = ?", apitoken.Hash(tok.AccessToken)).First(&issued).Error; err != nil {
		t.Fatal(err)
	}
	if issued.UserID == nil || *issued.UserID != user.ID || issued.Name != "odoopack login" {
		t.Errorf("issued token = %+v, want one of %s named odoopack login", issued, user.ID)
	}

	// A private registry answers 401 without a token; with it the lookup runs.
	if w := e.bearer("/registry/v1/addons/acme/sale", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("registry without a token: %d %s", w.Code, w.Body)
	}
	if w := e.bearer("/registry/v1/addons/acme/sale", tok.AccessToken); w.Code != http.StatusNotFound {
		t.Errorf("registry with the token: %d %s, want 404 for the unknown addon", w.Code, w.Body)
	}
}

func (e *env) bearer(path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	e.engine.ServeHTTP(w, req)
	return w
}

func TestDeviceFlowDenied(t *testing.T) {
	e := newEnv(t, config.ModePrivate)
	_, cookie := e.login("acme-dev", false)
	code := e.deviceCode("")

	if w := e.do(http.MethodPost, "/api/v1/device/"+code.UserCode, `{"approve":false}`, cookie); w.Code != http.StatusNoContent {
		t.Fatalf("deny: %d %s", w.Code, w.Body)
	}
	e.wantPoll("denied", code.DeviceCode, "access_denied")
	if w := e.do(http.MethodPost, "/api/v1/device/"+code.UserCode, `{"approve":true}`, cookie); w.Code != http.StatusConflict {
		t.Errorf("approve after deny: %d %s", w.Code, w.Body)
	}
}

func TestDeviceFlowExpired(t *testing.T) {
	e := newEnv(t, config.ModePrivate)
	_, cookie := e.login("acme-dev", false)
	code := e.deviceCode("")
	approved := e.deviceCode("")
	if w := e.do(http.MethodPost, "/api/v1/device/"+approved.UserCode, `{"approve":true}`, cookie); w.Code != http.StatusNoContent {
		t.Fatalf("approve: %d %s", w.Code, w.Body)
	}

	e.advance(10 * time.Minute)
	e.wantPoll("expired", code.DeviceCode, "expired_token")
	e.wantPoll("approved but expired", approved.DeviceCode, "expired_token")
	path := "/api/v1/device/" + code.UserCode
	if w := e.do(http.MethodGet, path, "", cookie); w.Code != http.StatusNotFound || detail(t, w) != "device code not found" {
		t.Errorf("browser get: %d %s", w.Code, w.Body)
	}
	if w := e.do(http.MethodPost, path, `{"approve":true}`, cookie); w.Code != http.StatusNotFound {
		t.Errorf("browser approve: %d %s", w.Code, w.Body)
	}
}

// Two polls at once redeem the code once.
func TestDeviceFlowRedeemsOnce(t *testing.T) {
	e := newEnv(t, config.ModePrivate)
	_, cookie := e.login("acme-dev", false)
	code := e.deviceCode("")
	if w := e.do(http.MethodPost, "/api/v1/device/"+code.UserCode, `{"approve":true}`, cookie); w.Code != http.StatusNoContent {
		t.Fatalf("approve: %d %s", w.Code, w.Body)
	}

	const polls = 8
	statuses := make(chan int, polls)
	var wg sync.WaitGroup
	for range polls {
		wg.Go(func() {
			w := e.form("/oauth/token", url.Values{
				"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
				"client_id":   {"odoopack-cli"},
				"device_code": {code.DeviceCode},
			})
			statuses <- w.Code
		})
	}
	wg.Wait()
	close(statuses)
	var ok int
	for s := range statuses {
		if s == http.StatusOK {
			ok++
		}
	}
	var count int64
	if err := e.db.Model(&models.APIToken{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if ok != 1 || count != 1 {
		t.Errorf("%d polls succeeded and %d tokens exist, want 1 each", ok, count)
	}
}

func TestDeviceFlowErrors(t *testing.T) {
	e := newEnv(t, config.ModePrivate)
	_, cookie := e.login("acme-dev", false)
	code := e.deviceCode("addons:sync addons:read addons:sync")

	w := e.do(http.MethodGet, "/api/v1/device/"+code.UserCode, "", cookie)
	var pending struct {
		Scopes []string `json:"scopes"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &pending); err != nil || !slices.Equal(pending.Scopes, []string{"addons:read", "addons:sync"}) {
		t.Errorf("requested scopes: %d %s", w.Code, w.Body)
	}

	grant := "urn:ietf:params:oauth:grant-type:device_code"
	for _, tc := range []struct {
		name, path string
		form       url.Values
		want       string
	}{
		{"code for an unknown client", "/oauth/device/code", url.Values{"client_id": {"acme"}}, "invalid_client"},
		{"code without a client", "/oauth/device/code", url.Values{}, "invalid_client"},
		{"code for an unknown scope", "/oauth/device/code", url.Values{"client_id": {"odoopack-cli"}, "scope": {"addons:read addons:write"}}, "invalid_scope"},
		{"token of another grant", "/oauth/token", url.Values{"grant_type": {"client_credentials"}, "client_id": {"odoopack-cli"}, "device_code": {code.DeviceCode}}, "unsupported_grant_type"},
		{"token without a grant", "/oauth/token", url.Values{"client_id": {"odoopack-cli"}, "device_code": {code.DeviceCode}}, "invalid_request"},
		{"token for an unknown client", "/oauth/token", url.Values{"grant_type": {grant}, "client_id": {"acme"}, "device_code": {code.DeviceCode}}, "invalid_client"},
		{"token without a device code", "/oauth/token", url.Values{"grant_type": {grant}, "client_id": {"odoopack-cli"}}, "invalid_request"},
		{"token for an unknown device code", "/oauth/token", url.Values{"grant_type": {grant}, "client_id": {"odoopack-cli"}, "device_code": {"acme"}}, "invalid_grant"},
	} {
		w := e.form(tc.path, tc.form)
		var body deviceToken
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != http.StatusBadRequest || body.Error != tc.want {
			t.Errorf("%s: %d %s, want 400 %s", tc.name, w.Code, w.Body, tc.want)
		}
	}

	for _, tc := range []struct {
		name, path string
		cookie     *http.Cookie
		status     int
	}{
		{"unknown user code", "/api/v1/device/BCDF-GHJK", cookie, 404},
		{"malformed user code", "/api/v1/device/AEIOU", cookie, 404},
		{"anonymous get", "/api/v1/device/" + code.UserCode, nil, 401},
	} {
		if w := e.do(http.MethodGet, tc.path, "", tc.cookie); w.Code != tc.status {
			t.Errorf("%s: %d %s, want %d", tc.name, w.Code, w.Body, tc.status)
		}
	}
	if w := e.do(http.MethodPost, "/api/v1/device/BCDF-GHJK", `{"approve":true}`, cookie); w.Code != http.StatusNotFound {
		t.Errorf("approve an unknown user code: %d %s", w.Code, w.Body)
	}
}
