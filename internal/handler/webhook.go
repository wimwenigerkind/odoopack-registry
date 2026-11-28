package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/middleware"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/validate"
	"github.com/wimwenigerkind/odoopack-registry/internal/worker"
)

// The parts of the repositories and the queue the webhook needs, so the
// contract test can run it without Postgres.
type (
	webhookRepos interface {
		ListByGitURLContaining(paths []string) ([]models.Repo, error)
	}
	webhookSecrets interface {
		Open(repo *models.Repo) (string, error)
	}
	webhookAddons interface {
		ListByRepos(repoIDs []uuid.UUID) ([]models.Addon, error)
		ListByServiceAccountAndRepos(serviceAccountID uuid.UUID, repoIDs []uuid.UUID) ([]models.Addon, error)
	}
	syncQueue interface {
		Enqueue(job worker.SyncJob) error
	}
)

type WebhookHandler struct {
	repos   webhookRepos
	secrets webhookSecrets
	addons  webhookAddons
	queue   syncQueue
	limiter *limiter[string]
	realm   string
}

// maxWebhookBytes bounds the push payload. Only the repository is read, and a
// push event with its commit list stays far below 1 MiB.
const maxWebhookBytes = 1 << 20

func NewWebhookHandler(repos webhookRepos, secrets webhookSecrets, addons webhookAddons, queue syncQueue, realm string, now func() time.Time) *WebhookHandler {
	return &WebhookHandler{
		repos:   repos,
		secrets: secrets,
		addons:  addons,
		queue:   queue,
		limiter: newLimiter[string](webhookBurst, webhookRefill, now),
		realm:   realm,
	}
}

type forgejoPayload struct {
	Repository struct {
		FullName string `json:"full_name"`
		CloneURL string `json:"clone_url"`
		HTMLURL  string `json:"html_url"`
		SSHURL   string `json:"ssh_url"`
	} `json:"repository"`
}

// webhookTarget is the repository a payload names: by its URLs when it has
// any, else by its full name alone.
type webhookTarget struct {
	locations []validate.RepoLocation
	path      string
}

func targetOf(p forgejoPayload) webhookTarget {
	var t webhookTarget
	for _, raw := range []string{p.Repository.CloneURL, p.Repository.HTMLURL, p.Repository.SSHURL} {
		if loc, ok := validate.ParseRepoLocation(raw); ok && !slices.Contains(t.locations, loc) {
			t.locations = append(t.locations, loc)
		}
	}
	if len(t.locations) == 0 {
		t.path, _ = validate.RepoPath(p.Repository.FullName)
	}
	return t
}

func (t webhookTarget) empty() bool {
	return len(t.locations) == 0 && t.path == ""
}

func (t webhookTarget) paths() []string {
	if t.path != "" {
		return []string{t.path}
	}
	var paths []string
	for _, loc := range t.locations {
		if !slices.Contains(paths, loc.Path) {
			paths = append(paths, loc.Path)
		}
	}
	return paths
}

func (t webhookTarget) matches(gitURL string) bool {
	loc, ok := validate.ParseRepoLocation(gitURL)
	if !ok {
		return false
	}
	if len(t.locations) > 0 {
		return slices.Contains(t.locations, loc)
	}
	return t.path != "" && loc.Path == t.path
}

// validSignature reports whether signature is the hex HMAC-SHA256 of body
// with secret, as Forgejo and Gitea send it.
func validSignature(body []byte, secret, signature string) bool {
	got, err := hex.DecodeString(signature)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

func firstHeader(c *gin.Context, names ...string) string {
	for _, name := range names {
		if v := c.GetHeader(name); v != "" {
			return v
		}
	}
	return ""
}

// Forgejo takes a request signed with the secret of the repository it names,
// or one with a token of the addons:sync scope, which OptionalToken checked.
// A repository with a secret takes only signed requests.
func (h *WebhookHandler) Forgejo(c *gin.Context) {
	principal, bearer := middleware.CurrentPrincipal(c)
	signature := firstHeader(c, "X-Forgejo-Signature", "X-Gitea-Signature")
	if signature == "" && !bearer {
		middleware.AbortUnauthorized(c, h.realm, "", "sign the webhook with the repository's secret or send a token")
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxWebhookBytes))
	if err != nil {
		c.Error(err)
		return
	}
	var payload forgejoPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		c.Error(err)
		return
	}
	target := targetOf(payload)
	candidates, err := h.candidates(target)
	if err != nil {
		c.Error(internal(err))
		return
	}

	var (
		repos   []models.Repo
		addons  []models.Addon
		subject string
	)
	if signature != "" {
		repos, err = h.signedRepos(candidates, body, signature)
		if err != nil {
			c.Error(internal(err))
			return
		}
		if len(repos) == 0 {
			middleware.AbortUnauthorized(c, h.realm, "", "the signature does not match the secret of the repository")
			return
		}
		subject = "repo:" + repos[0].ID.String()
	} else {
		repos, addons, err = h.tokenRepos(principal, candidates)
		if err != nil {
			c.Error(internal(err))
			return
		}
		if slices.ContainsFunc(repos, func(r models.Repo) bool { return r.WebhookSecret != "" }) {
			middleware.AbortUnauthorized(c, h.realm, "", "the repository has a webhook secret, so the webhook must be signed")
			return
		}
		subject = "token:" + principal.TokenID.String()
	}

	if wait, ok := h.limiter.allow(subject); !ok {
		c.Error(tooManyRequests(c, wait))
		return
	}

	event := firstHeader(c, "X-Forgejo-Event", "X-Gitea-Event")
	if event != "push" {
		c.JSON(http.StatusAccepted, gin.H{"status": "ignored", "event": event})
		return
	}
	if signature == "" && target.empty() {
		fieldErr := problem.FieldError{Field: "repository.full_name", Code: problem.FieldRequired, Message: "is required"}
		if payload.Repository.FullName != "" {
			fieldErr = problem.FieldError{Field: "repository.full_name", Code: problem.FieldInvalidFormat, Message: "must be owner/name"}
		}
		c.Error(&problem.Error{Code: problem.ValidationFailed, Detail: "the request has invalid fields", Errors: []problem.FieldError{fieldErr}})
		return
	}

	if addons == nil {
		ids := make([]uuid.UUID, 0, len(repos))
		for _, r := range repos {
			ids = append(ids, r.ID)
		}
		if addons, err = h.addons.ListByRepos(ids); err != nil {
			c.Error(internal(err))
			return
		}
	}

	queued := h.enqueueSyncs(addons)
	slog.Info("forgejo webhook", "signed", signature != "", "principal", principal.Kind, "id", principal.ID, "repos", len(repos), "queued", queued)
	c.JSON(http.StatusOK, gin.H{"queued": queued})
}

// candidates are the repositories whose git URL is exactly the target.
func (h *WebhookHandler) candidates(target webhookTarget) ([]models.Repo, error) {
	if target.empty() {
		return nil, nil
	}
	repos, err := h.repos.ListByGitURLContaining(target.paths())
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(repos, func(r models.Repo) bool { return !target.matches(r.GitURL) }), nil
}

func (h *WebhookHandler) signedRepos(candidates []models.Repo, body []byte, signature string) ([]models.Repo, error) {
	var signed []models.Repo
	for i := range candidates {
		secret, err := h.secrets.Open(&candidates[i])
		if err != nil {
			return nil, err
		}
		if secret != "" && validSignature(body, secret, signature) {
			signed = append(signed, candidates[i])
		}
	}
	return signed, nil
}

// tokenRepos are the candidates a token may sync: those its user owns, or
// those with an addon its service account may write, with these addons.
func (h *WebhookHandler) tokenRepos(principal middleware.Principal, candidates []models.Repo) ([]models.Repo, []models.Addon, error) {
	if principal.Kind != middleware.PrincipalServiceAccount {
		return slices.DeleteFunc(candidates, func(r models.Repo) bool { return r.OwnerID != principal.ID }), nil, nil
	}
	ids := make([]uuid.UUID, 0, len(candidates))
	for _, r := range candidates {
		ids = append(ids, r.ID)
	}
	addons, err := h.addons.ListByServiceAccountAndRepos(principal.ID, ids)
	if err != nil {
		return nil, nil, err
	}
	var repos []models.Repo
	for _, r := range candidates {
		if slices.ContainsFunc(addons, func(a models.Addon) bool { return a.RepoID == r.ID }) {
			repos = append(repos, r)
		}
	}
	return repos, addons, nil
}

func (h *WebhookHandler) enqueueSyncs(addons []models.Addon) int {
	queued := 0
	for _, addon := range addons {
		if addon.Repo == nil {
			continue
		}
		if err := h.queue.Enqueue(worker.SyncJob{
			AddonID:       addon.ID,
			Name:          addon.Name,
			GitURL:        addon.Repo.GitURL,
			DefaultBranch: addon.Repo.DefaultBranch,
			Subpath:       addon.Subpath,
			Trigger:       "webhook",
			IntegrationID: addon.Repo.IntegrationID,
		}); err != nil {
			slog.Error("enqueue webhook sync", "addon", addon.ID, "err", err)
			continue
		}
		queued++
	}
	return queued
}
