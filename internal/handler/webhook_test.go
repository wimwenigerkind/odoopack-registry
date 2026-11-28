package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/middleware"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/tokenissuer"
	"github.com/wimwenigerkind/odoopack-registry/internal/worker"
)

type fakeTokens map[string]models.APIToken

func (f fakeTokens) GetActiveByHash(hash string) (*models.APIToken, error) {
	tok, ok := f[hash]
	if !ok {
		return nil, nil
	}
	return &tok, nil
}

func (fakeTokens) TouchLastUsed(uuid.UUID, time.Time) error { return nil }

// fakeWebhookStore keeps repositories with plain secrets and their addons.
type fakeWebhookStore struct {
	repos   []models.Repo
	secrets map[uuid.UUID]string
	addons  []models.Addon
	queued  []worker.SyncJob
}

func (f *fakeWebhookStore) ListByGitURLContaining(paths []string) ([]models.Repo, error) {
	var out []models.Repo
	for _, r := range f.repos {
		if slices.ContainsFunc(paths, func(p string) bool { return strings.Contains(strings.ToLower(r.GitURL), strings.ToLower(p)) }) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeWebhookStore) Open(repo *models.Repo) (string, error) {
	return f.secrets[repo.ID], nil
}

func (f *fakeWebhookStore) ListByRepos(ids []uuid.UUID) ([]models.Addon, error) {
	var out []models.Addon
	for _, a := range f.addons {
		if slices.Contains(ids, a.RepoID) {
			out = append(out, a)
		}
	}
	return out, nil
}

func (f *fakeWebhookStore) ListByServiceAccountAndRepos(uuid.UUID, []uuid.UUID) ([]models.Addon, error) {
	return nil, nil
}

func (f *fakeWebhookStore) Enqueue(job worker.SyncJob) error {
	f.queued = append(f.queued, job)
	return nil
}

// add registers a repository with one addon; an empty secret leaves the
// webhook to tokens.
func (f *fakeWebhookStore) add(gitURL string, owner uuid.UUID, secret string) models.Repo {
	repo := models.Repo{GitURL: gitURL, OwnerID: owner, DefaultBranch: "main"}
	repo.ID = uuid.New()
	if secret != "" {
		repo.WebhookSecret = "sealed"
		if f.secrets == nil {
			f.secrets = map[uuid.UUID]string{}
		}
		f.secrets[repo.ID] = secret
	}
	f.repos = append(f.repos, repo)
	addon := models.Addon{Name: "acme_" + repo.ID.String()[:8], RepoID: repo.ID, Repo: &repo}
	addon.ID = uuid.New()
	f.addons = append(f.addons, addon)
	return repo
}

func sign(body, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

func webhookRouter(tokens middleware.TokenStore, store *fakeWebhookStore) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.RequestID(), problem.Handler(slog.New(slog.DiscardHandler)))
	h := NewWebhookHandler(store, store, store, store, "https://registry.example.com", time.Now)
	r.POST("/webhooks/forgejo", middleware.OptionalToken(tokens, tokenissuer.Days(apitoken.DefaultMaxLifetimeDays), "https://registry.example.com", apitoken.ScopeAddonsSync, time.Now), h.Forgejo)
	return r
}

type webhookRequest struct {
	token, signature, event, body string
}

func (w webhookRequest) build() *http.Request {
	req := httptest.NewRequest(http.MethodPost, "https://registry.example.com/webhooks/forgejo", strings.NewReader(w.body))
	req.Header.Set("Content-Type", "application/json")
	if w.token != "" {
		req.Header.Set("Authorization", "Bearer "+w.token)
	}
	if w.signature != "" {
		req.Header.Set("X-Forgejo-Signature", w.signature)
	}
	event := w.event
	if event == "" {
		event = "push"
	}
	req.Header.Set("X-Forgejo-Event", event)
	return req
}

func TestWebhookErrors(t *testing.T) {
	const readOnly = "odp_pat_fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
	created, expires := time.Now(), time.Now().Add(time.Hour)
	tokens := fakeTokens{
		apitoken.Hash(plainToken): {Base: models.Base{CreatedAt: created}, UserID: new(uuid.New()), Scopes: []string{apitoken.ScopeAddonsSync}, ExpiresAt: &expires},
		apitoken.Hash(readOnly):   {Base: models.Base{CreatedAt: created}, UserID: new(uuid.New()), Scopes: []string{apitoken.ScopeAddonsRead}, ExpiresAt: &expires},
	}
	store := &fakeWebhookStore{}
	store.add("https://git.acme.example/acme/addons.git", uuid.New(), "odp_whs_acme")
	r := webhookRouter(tokens, store)
	body := `{"repository":{"full_name":"acme/addons"}}`

	for _, tc := range []struct {
		name   string
		req    webhookRequest
		status int
	}{
		{"no token or signature", webhookRequest{body: `{}`}, http.StatusUnauthorized},
		{"unknown token", webhookRequest{token: "odp_pat_acme", body: `{}`}, http.StatusUnauthorized},
		{"token without sync", webhookRequest{token: readOnly, body: `{}`}, http.StatusForbidden},
		{"oversized body", webhookRequest{token: plainToken, body: `{"repository":{"full_name":"acme/addons"},"pad":"` + strings.Repeat("x", maxWebhookBytes) + `"}`}, http.StatusRequestEntityTooLarge},
		{"broken json", webhookRequest{token: plainToken, body: `{"repository":`}, http.StatusBadRequest},
		{"no repository", webhookRequest{token: plainToken, body: `{}`}, http.StatusUnprocessableEntity},
		{"signature with another secret", webhookRequest{signature: sign(body, "odp_whs_other"), body: body}, http.StatusUnauthorized},
		{"signature not hex", webhookRequest{signature: "acme", body: body}, http.StatusUnauthorized},
		{"signature of no repository", webhookRequest{signature: sign(`{}`, "odp_whs_acme"), body: `{}`}, http.StatusUnauthorized},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, tc.req.build())
		if w.Code != tc.status || w.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body)
		}
		if tc.status == http.StatusUnauthorized && w.Header().Get("WWW-Authenticate") == "" {
			t.Errorf("%s: 401 without WWW-Authenticate", tc.name)
		}
	}
	if len(store.queued) != 0 {
		t.Errorf("queued %d syncs on refused requests", len(store.queued))
	}
}

func TestWebhookSignature(t *testing.T) {
	store := &fakeWebhookStore{}
	signed := store.add("https://git.acme.example/acme/addons.git", uuid.New(), "odp_whs_acme")
	store.add("https://git.acme.example/acme/addons-extra.git", uuid.New(), "odp_whs_acme")
	r := webhookRouter(fakeTokens{}, store)
	body := `{"repository":{"full_name":"acme/addons","clone_url":"https://git.acme.example/acme/addons.git"}}`

	w := httptest.NewRecorder()
	r.ServeHTTP(w, webhookRequest{signature: sign(body, "odp_whs_acme"), body: body}.build())
	if w.Code != http.StatusOK || len(store.queued) != 1 || store.queued[0].GitURL != signed.GitURL {
		t.Fatalf("%d %s, queued %+v", w.Code, w.Body, store.queued)
	}

	tampered := strings.Replace(body, "acme/addons\"", "acme/addons-extra\"", 1)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, webhookRequest{signature: sign(body, "odp_whs_acme"), body: tampered}.build())
	if w.Code != http.StatusUnauthorized {
		t.Errorf("modified body: %d %s", w.Code, w.Body)
	}

	req := webhookRequest{body: body}.build()
	req.Header.Set("X-Gitea-Signature", sign(body, "odp_whs_acme"))
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("Gitea header: %d %s", w.Code, w.Body)
	}
}

func TestValidSignature(t *testing.T) {
	body := []byte(`{"repository":{"full_name":"acme/addons"}}`)
	good := sign(string(body), "odp_whs_acme")
	for _, tc := range []struct {
		name, secret, signature string
		want                    bool
	}{
		{"valid", "odp_whs_acme", good, true},
		{"upper case hex", "odp_whs_acme", strings.ToUpper(good), true},
		{"other secret", "odp_whs_other", good, false},
		{"truncated", "odp_whs_acme", good[:62], false},
		{"not hex", "odp_whs_acme", "sha256=" + good, false},
		{"empty", "odp_whs_acme", "", false},
	} {
		if got := validSignature(body, tc.secret, tc.signature); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestWebhookTargetMatches(t *testing.T) {
	byName := func(name string) webhookTarget {
		var p forgejoPayload
		p.Repository.FullName = name
		return targetOf(p)
	}
	byURL := func(clone string) webhookTarget {
		var p forgejoPayload
		p.Repository.FullName = "acme/addons"
		p.Repository.CloneURL = clone
		return targetOf(p)
	}
	for _, tc := range []struct {
		name   string
		target webhookTarget
		gitURL string
		want   bool
	}{
		{"full name", byName("acme/addons"), "https://git.acme.example/acme/addons.git", true},
		{"full name, ssh", byName("acme/addons"), "git@git.acme.example:acme/addons.git", true},
		{"longer name", byName("acme/addons"), "https://git.acme.example/acme/addons-extra.git", false},
		{"other owner", byName("acme/addons"), "https://git.acme.example/other-acme/addons.git", false},
		{"slash only", byName("/"), "https://git.acme.example/acme/addons.git", false},
		{"empty", byName(""), "https://git.acme.example/acme/addons.git", false},
		{"url", byURL("https://git.acme.example/acme/addons.git"), "https://git.acme.example/acme/addons", true},
		{"url, host case", byURL("https://GIT.acme.example/acme/addons"), "https://git.acme.example/acme/addons.git", true},
		{"url, other host", byURL("https://git.other.example/acme/addons.git"), "https://git.acme.example/acme/addons.git", false},
		{"url, longer name", byURL("https://git.acme.example/acme/addons.git"), "https://git.acme.example/acme/addons-extra.git", false},
	} {
		if got := tc.target.matches(tc.gitURL); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestWebhookRateLimit(t *testing.T) {
	owner := uuid.New()
	created, expires := time.Now(), time.Now().Add(time.Hour)
	tokens := fakeTokens{apitoken.Hash(plainToken): {Base: models.Base{CreatedAt: created}, UserID: &owner, Scopes: []string{apitoken.ScopeAddonsSync}, ExpiresAt: &expires}}
	r := webhookRouter(tokens, &fakeWebhookStore{})
	for i := range webhookBurst {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, webhookRequest{token: plainToken, body: `{"repository":{"full_name":"acme/addons"}}`}.build())
		if w.Code != http.StatusOK {
			t.Fatalf("request %d: %d %s", i+1, w.Code, w.Body)
		}
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, webhookRequest{token: plainToken, body: `{"repository":{"full_name":"acme/addons"}}`}.build())
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Errorf("after the burst: %d %s", w.Code, w.Body)
	}
}
