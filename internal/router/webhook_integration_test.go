//go:build integration

package router

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
)

func signBody(body, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

func (e *env) webhook(body, signature, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/webhooks/forgejo", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forgejo-Event", "push")
	if signature != "" {
		req.Header.Set("X-Forgejo-Signature", signature)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	e.engine.ServeHTTP(w, req)
	return w
}

// repoWithAddon registers gitURL for owner with one addon.
func (e *env) repoWithAddon(owner *models.User, gitURL string) (models.Repo, models.Addon) {
	e.t.Helper()
	repo := models.Repo{GitURL: gitURL, OwnerID: owner.ID}
	if err := e.db.Create(&repo).Error; err != nil {
		e.t.Fatal(err)
	}
	addon := models.Addon{Name: "acme_" + strings.ReplaceAll(uuid.NewString()[:8], "-", ""), RepoID: repo.ID}
	if err := e.db.Create(&addon).Error; err != nil {
		e.t.Fatal(err)
	}
	return repo, addon
}

// syncToken creates a token of user with only the addons:sync scope.
func (e *env) syncToken(user *models.User) string {
	e.t.Helper()
	plain, err := apitoken.Generate(apitoken.PersonalPrefix)
	if err != nil {
		e.t.Fatal(err)
	}
	prefix, lastFour := apitoken.DisplayParts(plain)
	expires := e.now().Add(time.Hour)
	tok := models.APIToken{UserID: &user.ID, Name: "forgejo", TokenHash: apitoken.Hash(plain), Prefix: prefix, LastFour: lastFour, Scopes: []string{apitoken.ScopeAddonsSync}, ExpiresAt: &expires}
	if err := e.db.Create(&tok).Error; err != nil {
		e.t.Fatal(err)
	}
	return plain
}

// takeQueued returns the addons with a queued sync and clears the queue.
func (e *env) takeQueued() []uuid.UUID {
	e.t.Helper()
	var ids []uuid.UUID
	if err := e.db.Model(&models.SyncJob{}).Order("addon_id").Pluck("addon_id", &ids).Error; err != nil {
		e.t.Fatal(err)
	}
	if err := e.db.Where("1 = 1").Delete(&models.SyncJob{}).Error; err != nil {
		e.t.Fatal(err)
	}
	return ids
}

func (e *env) rotateSecret(repo models.Repo, cookie *http.Cookie) string {
	e.t.Helper()
	w := e.do(http.MethodPost, "/api/v1/repos/"+repo.ID.String()+"/webhook-secret", "", cookie)
	var body struct{ Secret string }
	if err := json.Unmarshal(w.Body.Bytes(), &body); w.Code != http.StatusOK || err != nil || !strings.HasPrefix(body.Secret, apitoken.WebhookSecretPrefix) {
		e.t.Fatalf("rotate: %d %s", w.Code, w.Body)
	}
	return body.Secret
}

func TestWebhookSignature(t *testing.T) {
	var logs bytes.Buffer
	defer slog.SetDefault(slog.Default())
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))

	e := newEnv(t, config.ModePrivate)
	owner, cookie := e.login("acme-owner", false)
	_, stranger := e.login("acme-stranger", false)
	token := e.syncToken(owner)
	repo, addon := e.repoWithAddon(owner, "https://git.acme.example/acme/addons.git")
	e.repoWithAddon(owner, "https://git.acme.example/acme/addons-extra.git")
	repoPath := "/api/v1/repos/" + repo.ID.String() + "/webhook-secret"

	if w := e.do(http.MethodPost, repoPath, "", stranger); w.Code != http.StatusNotFound {
		t.Errorf("rotate by a stranger: %d %s", w.Code, w.Body)
	}
	secret := e.rotateSecret(repo, cookie)
	body := `{"ref":"refs/heads/main","repository":{"full_name":"acme/addons","clone_url":"https://git.acme.example/acme/addons.git"}}`

	w := e.webhook(body, signBody(body, secret), "")
	if got := e.takeQueued(); w.Code != http.StatusOK || !slices.Equal(got, []uuid.UUID{addon.ID}) {
		t.Fatalf("signed push: %d %s, queued %v, want only %s", w.Code, w.Body, got, addon.ID)
	}

	for _, tc := range []struct {
		name, body, signature, token string
	}{
		{"wrong signature", body, signBody(body, "odp_whs_acme"), ""},
		{"modified body", strings.Replace(body, "main", "evil", 1), signBody(body, secret), ""},
		{"token without signature", body, "", token},
		{"wrong signature with a token", body, signBody(body, "odp_whs_acme"), token},
		{"signed slash", `{"repository":{"full_name":"/"}}`, signBody(`{"repository":{"full_name":"/"}}`, secret), ""},
	} {
		if w := e.webhook(tc.body, tc.signature, tc.token); w.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body)
		}
	}
	if got := e.takeQueued(); len(got) != 0 {
		t.Errorf("refused requests queued %v", got)
	}

	rotated := e.rotateSecret(repo, cookie)
	if rotated == secret {
		t.Fatal("rotate kept the secret")
	}
	if w := e.webhook(body, signBody(body, secret), ""); w.Code != http.StatusUnauthorized {
		t.Errorf("old secret after rotate: %d %s", w.Code, w.Body)
	}
	if w := e.webhook(body, signBody(body, rotated), ""); w.Code != http.StatusOK {
		t.Errorf("new secret: %d %s", w.Code, w.Body)
	}
	e.takeQueued()

	var sealed string
	if err := e.db.Model(&models.Repo{}).Where("id = ?", repo.ID).Pluck("webhook_secret", &sealed).Error; err != nil || sealed == "" || strings.Contains(sealed, rotated) {
		t.Fatalf("stored secret %q, %v", sealed, err)
	}
	for _, path := range []string{"/api/v1/repos/" + repo.ID.String(), "/api/v1/me/repos", "/api/v1/addons/" + addon.ID.String()} {
		w := e.do(http.MethodGet, path, "", cookie)
		if w.Code != http.StatusOK || strings.Contains(w.Body.String(), rotated) || strings.Contains(w.Body.String(), sealed) {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	if !secretSet(t, e, repo, cookie) {
		t.Error("repo response does not say the secret is set")
	}
	if strings.Contains(logs.String(), rotated) || strings.Contains(logs.String(), secret) {
		t.Errorf("a secret is in the log:\n%s", logs.String())
	}

	if w := e.do(http.MethodDelete, repoPath, "", cookie); w.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if secretSet(t, e, repo, cookie) {
		t.Error("repo response says the secret is still set")
	}
	if w := e.webhook(body, "", token); w.Code != http.StatusOK {
		t.Errorf("token after delete: %d %s", w.Code, w.Body)
	}
	if w := e.webhook(body, signBody(body, rotated), ""); w.Code != http.StatusUnauthorized {
		t.Errorf("signature after delete: %d %s", w.Code, w.Body)
	}
}

func secretSet(t *testing.T, e *env, repo models.Repo, cookie *http.Cookie) bool {
	t.Helper()
	w := e.do(http.MethodGet, "/api/v1/repos/"+repo.ID.String(), "", cookie)
	var body struct {
		WebhookSecretSet *bool `json:"webhook_secret_set"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.WebhookSecretSet == nil {
		t.Fatalf("repo: %d %s", w.Code, w.Body)
	}
	return *body.WebhookSecretSet
}

func TestWebhookMatchesExactly(t *testing.T) {
	e := newEnv(t, config.ModePrivate)
	owner, _ := e.login("acme-owner", false)
	other, _ := e.login("acme-other", false)
	token := e.syncToken(owner)
	_, addons := e.repoWithAddon(owner, "https://GIT.acme.example/acme/addons")
	_, extra := e.repoWithAddon(owner, "https://git.acme.example/acme/addons-extra.git")
	_, foreign := e.repoWithAddon(other, "https://git.other.example/acme/addons.git")
	_, ssh := e.repoWithAddon(owner, "git@git.acme.example:acme/tools.git")

	for _, tc := range []struct {
		name, body string
		status     int
		want       []uuid.UUID
	}{
		{"full name", `{"repository":{"full_name":"acme/addons"}}`, 200, []uuid.UUID{addons.ID}},
		{"clone url with .git and host case", `{"repository":{"full_name":"acme/addons","clone_url":"https://git.ACME.example/acme/addons.git"}}`, 200, []uuid.UUID{addons.ID}},
		{"longer name", `{"repository":{"full_name":"acme/addons-extra"}}`, 200, []uuid.UUID{extra.ID}},
		{"ssh url", `{"repository":{"full_name":"acme/tools","ssh_url":"git@git.acme.example:acme/tools.git"}}`, 200, []uuid.UUID{ssh.ID}},
		{"prefix", `{"repository":{"full_name":"acme/add"}}`, 200, nil},
		{"other host", `{"repository":{"full_name":"acme/addons","clone_url":"https://git.other.example/acme/addons.git"}}`, 200, nil},
		{"slash", `{"repository":{"full_name":"/"}}`, 422, nil},
		{"owner only", `{"repository":{"full_name":"acme/"}}`, 422, nil},
	} {
		w := e.webhook(tc.body, "", token)
		got := e.takeQueued()
		if w.Code != tc.status || !slices.Equal(got, sorted(tc.want)) {
			t.Errorf("%s: %d %s, queued %v, want %d with %v", tc.name, w.Code, w.Body, got, tc.status, tc.want)
		}
		if slices.Contains(got, foreign.ID) {
			t.Errorf("%s: synced the repository of another owner", tc.name)
		}
	}
}

func sorted(ids []uuid.UUID) []uuid.UUID {
	out := slices.Clone(ids)
	slices.SortFunc(out, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return out
}

func TestWebhookRateLimit(t *testing.T) {
	e := newEnv(t, config.ModePrivate)
	owner, _ := e.login("acme-owner", false)
	token := e.syncToken(owner)
	body := `{"repository":{"full_name":"acme/addons"}}`
	for i := range 30 {
		if w := e.webhook(body, "", token); w.Code != http.StatusOK {
			t.Fatalf("request %d: %d %s", i+1, w.Code, w.Body)
		}
	}
	w := e.webhook(body, "", token)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" || w.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("after the burst: %d %v %s", w.Code, w.Header(), w.Body)
	}
}
