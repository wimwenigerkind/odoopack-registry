//go:build integration

package router

import (
	"net/http"
	"testing"
	"time"

	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
)

// A browser flow that fails lands on the frontend with the error code, not on
// a problem body in the tab.
func TestBrowserFlowErrorsRedirect(t *testing.T) {
	e := newEnv(t, config.ModePrivate)
	_, cookie := e.login("acme-dev", false)
	state := "acme-state"
	if err := e.states.Save(state, auth.FlowState{Provider: "acme", Kind: auth.FlowLink, ReturnTo: "/profile/accounts"}, time.Minute); err != nil {
		t.Fatal(err)
	}
	stateCookie := &http.Cookie{Name: "oauth_state", Value: state}

	for _, tc := range []struct {
		name, path string
		cookie     *http.Cookie
		location   string
	}{
		{"login with an unknown provider", "/auth/acme/login?return_to=/addons", nil, "/login?error=not_found&return_to=%2Faddons"},
		{"link without a session", "/auth/acme/link?return_to=/profile/accounts", nil, "/login?error=unauthorized&return_to=%2Fprofile%2Faccounts"},
		{"link with an unknown provider", "/auth/acme/link?return_to=/profile/accounts", cookie, "/profile/accounts?error=not_found"},
		{"connect with an unknown provider", "/integrations/acme/connect?return_to=/profile/integrations", cookie, "/profile/integrations?error=not_found"},
		{"callback without the state cookie", "/auth/acme/callback?state=" + state, nil, "/login?error=malformed_request"},
		{"callback with an error from the provider", "/auth/acme/callback?state=" + state + "&error=access_denied", stateCookie, "/login?error=unauthorized"},
		{"callback of a link the provider does not know", "/auth/other/callback?state=" + state + "&code=acme", stateCookie, "/profile/accounts?error=malformed_request"},
	} {
		w := e.do(http.MethodGet, tc.path, "", tc.cookie)
		if w.Code != http.StatusFound || w.Header().Get("Location") != tc.location {
			t.Errorf("%s: %d %q, want 302 %q: %s", tc.name, w.Code, w.Header().Get("Location"), tc.location, w.Body)
		}
	}
}
