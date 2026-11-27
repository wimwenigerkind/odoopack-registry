package bootstrap

import (
	"encoding/base64"
	"testing"

	"github.com/wimwenigerkind/odoopack-registry/internal/config"
)

func TestMemoryStoreNeedsDevMode(t *testing.T) {
	for _, tc := range []struct {
		store   string
		devMode bool
		ok      bool
	}{
		{"memory", false, false},
		{"memory", true, true},
		{"redis", false, true},
	} {
		cfg := &config.Config{Session: config.Session{Store: tc.store}, DevMode: tc.devMode}
		if _, err := sessionStore(cfg); (err == nil) != tc.ok {
			t.Errorf("sessionStore() with store %q, dev_mode %v: err = %v, want ok=%v", tc.store, tc.devMode, err, tc.ok)
		}
	}
}

func TestIntegrationCipher(t *testing.T) {
	validKey := base64.StdEncoding.EncodeToString(make([]byte, 32))
	login := map[string]config.Provider{"acme": {Type: "github", AllowLogin: true}}
	git := func(typ string) map[string]config.Provider {
		return map[string]config.Provider{"acme": {Type: typ, AllowGitIntegration: true}}
	}
	cases := []struct {
		name       string
		providers  map[string]config.Provider
		key        string
		wantCipher bool
		wantErr    bool
	}{
		{"no provider, no key", nil, "", false, false},
		{"login only provider, no key", login, "", false, false},
		{"git integration, no key", git("forgejo"), "", false, true},
		{"git integration, valid key", git("github"), validKey, true, false},
		{"git integration, short key", git("bitbucket"), base64.StdEncoding.EncodeToString(make([]byte, 16)), false, true},
		{"no provider, valid key", nil, validKey, true, false},
		{"no provider, invalid key", nil, "not base64!", false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{Integrations: config.Integrations{EncryptionKey: tc.key}, Auth: config.Auth{Providers: tc.providers}}
			c, err := IntegrationCipher(cfg)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err %v, want error %v", err, tc.wantErr)
			}
			if (c != nil) != tc.wantCipher {
				t.Errorf("cipher %v, want one %v", c, tc.wantCipher)
			}
		})
	}
}
