package config

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

// loadWith loads a config.yaml with content, none for "", and the
// environment env.
func loadWith(t *testing.T, content string, env map[string]string) (*Config, error) {
	t.Helper()
	t.Chdir(t.TempDir())
	if content != "" {
		if err := os.WriteFile("config.yaml", []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
	return load(viper.New())
}

func TestLoadConfigFile(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		ok            bool
	}{
		{"missing", "", true},
		{"valid", "instance:\n  mode: private\n", true},
		{"broken", "instance:\n  mode: [private\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := loadWith(t, tc.content, nil); (err == nil) != tc.ok {
				t.Errorf("load() = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

func TestLoadUnknownKeys(t *testing.T) {
	for _, tc := range []struct{ name, content, want string }{
		{"top level", "server_adress: :6969\n", "server_adress"},
		{"nested", "worker:\n  cout: 4\n", "cout"},
		{"limits", "limits:\n  zip_max: 1MiB\n", "zip_max"},
		{"provider", "auth:\n  acme:\n    type: github\n    client_secrett: x\n", "client_secrett"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadWith(t, tc.content, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("load() = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestLoadInstanceMode(t *testing.T) {
	for _, tc := range []struct {
		mode string
		ok   bool
	}{
		{"public", true},
		{"private", true},
		{"", false},
		{"privat", false},
		{"Private", false},
		{" private", false},
	} {
		_, err := loadWith(t, "instance:\n  mode: \""+tc.mode+"\"\n", nil)
		if (err == nil) != tc.ok {
			t.Errorf("instance.mode %q: %v, want ok=%v", tc.mode, err, tc.ok)
		}
	}
}

func TestLoadReportsEveryFailure(t *testing.T) {
	_, err := loadWith(t, "base_url: acme\ninstance:\n  mode: privat\nlimits:\n  job_timeout: 1s\n",
		map[string]string{"WORKER_COUNT": "0", "SESSION_STORE": "file"})
	if err == nil {
		t.Fatal("load() succeeded")
	}
	for _, key := range []string{"base_url", "instance.mode", "limits.job_timeout", "worker.count", "session.store"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error %q does not name %s", err, key)
		}
	}
}

func TestLoadUnsetByDefaultFromEnv(t *testing.T) {
	cfg, err := loadWith(t, "", map[string]string{"AUTH_COOKIE_SECURE": "false", "AUTO_MIGRATE": "true"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Auth.CookieSecure == nil || *cfg.Auth.CookieSecure {
		t.Errorf("auth.cookie_secure = %v, want false", cfg.Auth.CookieSecure)
	}
	if cfg.AutoMigrate == nil || !*cfg.AutoMigrate {
		t.Errorf("auto_migrate = %v, want true", cfg.AutoMigrate)
	}
}

func TestLoadProviders(t *testing.T) {
	cfg, err := loadWith(t, "auth:\n  cookie_secure: true\n  acme:\n    type: forgejo\n    base_url: https://git.acme.example\n    group_team_map:\n      admins: [core]\n",
		map[string]string{
			"AUTH_ACME_CLIENT_SECRET": "file-secret",
			"AUTH_PROVIDERS":          "env",
			"AUTH_ENV_TYPE":           "github",
			"AUTH_ENV_ALLOW_LOGIN":    "true",
		})
	if err != nil {
		t.Fatal(err)
	}
	acme, env := cfg.Auth.Providers["acme"], cfg.Auth.Providers["env"]
	if len(cfg.Auth.Providers) != 2 || acme.Type != "forgejo" || acme.ClientSecret != "file-secret" || len(acme.GroupTeamMap["admins"]) != 1 {
		t.Errorf("acme = %+v of %d providers", acme, len(cfg.Auth.Providers))
	}
	if env.Type != "github" || !env.AllowLogin {
		t.Errorf("env = %+v", env)
	}
}

func TestLoadProviderErrors(t *testing.T) {
	for _, tc := range []struct{ name, content, want string }{
		{"no type", "auth:\n  acme:\n    client_id: acme\n", "auth.acme.type is required"},
		{"not a provider", "auth:\n  acme: forgejo\n", "acme"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadWith(t, tc.content, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("load() = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestLoadWorkloadIdentity(t *testing.T) {
	cfg, err := loadWith(t, "workload_identity:\n  providers:\n    - name: github\n      issuer: https://token.actions.githubusercontent.com\n    - name: acme-ci\n      issuer: https://ci.acme.example\n      jwks_url: https://ci.acme.example/keys\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []WorkloadIdentityProvider{
		{Name: "github", Issuer: "https://token.actions.githubusercontent.com"},
		{Name: "acme-ci", Issuer: "https://ci.acme.example", JWKSURL: "https://ci.acme.example/keys"},
	}
	if !slices.Equal(cfg.WorkloadIdentity.Providers, want) {
		t.Errorf("providers = %+v", cfg.WorkloadIdentity.Providers)
	}
}

func TestLoadWorkloadIdentityErrors(t *testing.T) {
	const ok = "      issuer: https://ci.acme.example\n"
	for _, tc := range []struct{ name, providers, want string }{
		{"no name", "    - issuer: https://ci.acme.example\n", "workload_identity.providers[0].name is required"},
		{"name not a slug", "    - name: Acme CI\n" + ok, "workload_identity.providers[0].name must be"},
		{"no issuer", "    - name: acme\n", "workload_identity.providers[0].issuer is required"},
		{"http issuer", "    - name: acme\n      issuer: http://ci.acme.example\n", "workload_identity.providers[0].issuer must be an https url"},
		{"http jwks", "    - name: acme\n" + ok + "      jwks_url: http://ci.acme.example/keys\n", "workload_identity.providers[0].jwks_url must be an https url"},
		{"duplicate", "    - name: acme\n" + ok + "    - name: acme\n" + ok, "workload_identity.providers must be unique by name"},
		{"unknown key", "    - name: acme\n" + ok + "      jwks_uri: https://ci.acme.example/keys\n", "workload_identity.providers[0].jwks_uri"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadWith(t, "workload_identity:\n  providers:\n"+tc.providers, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("load() = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestLoadTokens(t *testing.T) {
	cfg, err := loadWith(t, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Tokens.MaxLifetimeDays != 365 {
		t.Errorf("tokens.max_lifetime_days = %d, want 365 by default", cfg.Tokens.MaxLifetimeDays)
	}
	if _, err := loadWith(t, "tokens:\n  max_lifetime_days: 0\n", nil); err == nil || !strings.Contains(err.Error(), "tokens.max_lifetime_days must be at least 1") {
		t.Errorf("load() = %v, want tokens.max_lifetime_days refused", err)
	}
	cfg, err = loadWith(t, "", map[string]string{"TOKENS_MAX_LIFETIME_DAYS": "30"})
	if err != nil || cfg.Tokens.MaxLifetimeDays != 30 {
		t.Errorf("tokens.max_lifetime_days from the environment = %v, %v, want 30", cfg, err)
	}
}

func TestOpenRegistration(t *testing.T) {
	providers := map[string]Provider{
		"github": {Type: "github", AllowLogin: true, AllowRegister: true},
		"acme":   {Type: "oidc", AllowLogin: true},
		"gitea":  {Type: "forgejo", AllowRegister: true},
	}
	private := Config{Instance: Instance{Mode: ModePrivate}, Auth: Auth{Providers: providers}}
	if got := private.OpenRegistration(); !slices.Equal(got, []string{"github"}) {
		t.Errorf("private: %v, want github", got)
	}
	public := Config{Instance: Instance{Mode: ModePublic}, Auth: Auth{Providers: providers}}
	if got := public.OpenRegistration(); got != nil {
		t.Errorf("public: %v, want none", got)
	}
}

func TestCookieSecure(t *testing.T) {
	yes, no := true, false
	for _, tc := range []struct {
		name         string
		baseURL      string
		explicit     *bool
		wantSecure   bool
		wantInsecure bool
	}{
		{"unset https", "https://packages.example.com", nil, true, false},
		{"unset https upper case scheme", "HTTPS://packages.example.com", nil, true, false},
		{"unset http", "http://localhost:6969", nil, false, false},
		{"unset unparsable", "://", nil, false, false},
		{"explicit true on http", "http://localhost:6969", &yes, true, false},
		{"explicit false on http", "http://localhost:6969", &no, false, false},
		{"explicit true on https", "https://packages.example.com", &yes, true, false},
		{"explicit false on https", "https://packages.example.com", &no, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			secure, insecure := CookieSecure(tc.baseURL, tc.explicit)
			if secure != tc.wantSecure || insecure != tc.wantInsecure {
				t.Errorf("CookieSecure(%q) = (%v, %v), want (%v, %v)", tc.baseURL, secure, insecure, tc.wantSecure, tc.wantInsecure)
			}
		})
	}
}

func TestMigrateOnStart(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
		env     map[string]string
		want    bool
	}{
		{"unset, production", "", nil, false},
		{"unset, dev mode", "dev_mode: true\n", nil, true},
		{"explicit false wins over dev mode", "dev_mode: true\nauto_migrate: false\n", nil, false},
		{"explicit true without dev mode", "auto_migrate: true\n", nil, true},
		{"env false wins over dev mode", "dev_mode: true\n", map[string]string{"AUTO_MIGRATE": "false"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := loadWith(t, tc.content, tc.env)
			if err != nil {
				t.Fatal(err)
			}
			if got := cfg.MigrateOnStart(); got != tc.want {
				t.Errorf("MigrateOnStart() = %v, want %v", got, tc.want)
			}
		})
	}
}
