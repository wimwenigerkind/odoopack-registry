package handler

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/pb33f/libopenapi"
	validator "github.com/pb33f/libopenapi-validator"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/middleware"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/storage"
	"github.com/wimwenigerkind/odoopack-registry/internal/tokenissuer"
	"github.com/wimwenigerkind/odoopack-registry/internal/workload"
)

// The contract test runs without Postgres: the repositories are concrete gorm
// types, so the 200 body comes from registryResponse on loaded models and the
// errors from the real Zipball validation and from problem.

const contractBaseURL = "https://registry.example.com"

// brokenStorage fails every read the way an unreachable S3 does, or reports
// every object missing when err is storage.ErrNotFound.
type brokenStorage struct{ err error }

func (s brokenStorage) Put(context.Context, string, io.Reader, storage.PutOptions) error {
	return s.err
}

func (s brokenStorage) Get(context.Context, string) (io.ReadCloser, error) { return nil, s.err }

func (s brokenStorage) Delete(context.Context, string) error { return s.err }

func contractValidator(t *testing.T) validator.Validator {
	t.Helper()
	spec, err := os.ReadFile("../../docs/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := libopenapi.NewDocument(spec)
	if err != nil {
		t.Fatal(err)
	}
	v, errs := validator.NewValidator(doc)
	if len(errs) > 0 {
		t.Fatalf("build validator: %v", errs)
	}
	if ok, verrs := v.ValidateDocument(); !ok {
		for _, e := range verrs {
			t.Error(e)
		}
		t.FailNow()
	}
	return v
}

func healthCheckAddon() *models.Addon {
	addon := &models.Addon{
		Name: "acme/health-check",
		Versions: []models.AddonVersion{
			{
				Version:     "19.0.1.0.0",
				Status:      models.StatusReady,
				RefValue:    "6b6c390a387c81ee604b602e49ca6c35646cc619",
				ContentHash: "sha256:ece96e65881389c3ef6538ea26b9d7149e8e0af042c828d17283c6b76c633543",
				Depends:     []string{"base", "acme_essentials", "acme_warranty"},
			},
			{
				Version:     "dev-main",
				Status:      models.StatusReady,
				RefValue:    "e83c5163316f89bfbde7d9ab23ca2e25604af290e83c5163316f89bfbde7d9ab",
				ContentHash: "sha256:2c26b46b68ffc68ff99b453c1d30413413422d706483bfa0f98a5e886266e7ae",
			},
			{Version: "19.0.1.1.0", Status: models.StatusBuilding, RefValue: "0d1f2b3c4a5e6f708192a3b4c5d6e7f809182736"},
		},
	}
	addon.ID = uuid.MustParse("f1740dd9-ca0e-42fd-a63b-b553d3fd3882")
	visible := []models.Addon{{Name: "acme/essentials"}}
	resolveDepends(addon.Versions, visible)
	return addon
}

func TestRegistryContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	v := contractValidator(t)

	healthCheck := healthCheckAddon()
	unbuilt := &models.Addon{Name: "essentials"}
	byName := map[string]*models.Addon{healthCheck.Name: healthCheck, unbuilt.Name: unbuilt}
	for _, addon := range byName {
		if err := registryResponse(addon, contractBaseURL).Validate(); err != nil {
			t.Errorf("registryResponse(%q).Validate(): %v", addon.Name, err)
		}
	}

	r := gin.New()
	r.Use(middleware.RequestID(), problem.Handler(slog.New(slog.DiscardHandler)))
	r.GET("/registry/v1/addons/*name", func(c *gin.Context) {
		addon, ok := byName[c.Param("name")[1:]]
		if !ok {
			c.Error(problem.New(problem.NotFound, "addon not found"))
			return
		}
		c.JSON(http.StatusOK, registryResponse(addon, contractBaseURL))
	})
	// The zipball route is the real handler for the checks it makes before it
	// needs the database; the rest are the problems it answers further on.
	zipball := (&RegistryHandler{}).Zipball
	storageDown := &RegistryHandler{storage: brokenStorage{errors.New("dial tcp: connection refused")}}
	const valid = "f1740dd9-ca0e-42fd-a63b-b553d3fd3882"
	r.GET("/registry/v1/zipball/:addon_id/:reference", func(c *gin.Context) {
		switch c.Param("addon_id") + "/" + c.Param("reference") {
		case valid + "/6b6c390a387c81ee604b602e49ca6c35646cc619":
			c.Error(problem.New(problem.NotFound, "reference not found"))
		case valid + "/0d1f2b3c4a5e6f708192a3b4c5d6e7f809182736":
			c.Error(problem.New(problem.Conflict, "version not ready: building"))
		case valid + "/deadbeef":
			c.Error(problem.New(problem.InternalError, "internal error"))
		case valid + "/ece96e65881389c3ef6538ea26b9d7149e8e0af042c828d17283c6b76c633543":
			if _, err := storageDown.get(c, "packages/acme_health_check.zip"); err != nil {
				c.Error(err)
			}
		default:
			zipball(c)
		}
	})

	tests := []struct {
		name   string
		path   string
		status int
	}{
		{"addon with vendor and depends", "/registry/v1/addons/acme/health-check", http.StatusOK},
		{"addon without vendor or ready versions", "/registry/v1/addons/essentials", http.StatusOK},
		{"unknown addon", "/registry/v1/addons/acme/missing", http.StatusNotFound},
		{"zipball invalid addon id", "/registry/v1/zipball/not-a-uuid/6b6c390a387c81ee604b602e49ca6c35646cc619", http.StatusBadRequest},
		{"zipball invalid reference", "/registry/v1/zipball/" + valid + "/abc", http.StatusBadRequest},
		{"zipball unknown reference", "/registry/v1/zipball/" + valid + "/6b6c390a387c81ee604b602e49ca6c35646cc619", http.StatusNotFound},
		{"zipball version not ready", "/registry/v1/zipball/" + valid + "/0d1f2b3c4a5e6f708192a3b4c5d6e7f809182736", http.StatusConflict},
		{"zipball internal error", "/registry/v1/zipball/" + valid + "/deadbeef", http.StatusInternalServerError},
		{"zipball storage unavailable", "/registry/v1/zipball/" + valid + "/ece96e65881389c3ef6538ea26b9d7149e8e0af042c828d17283c6b76c633543", http.StatusServiceUnavailable},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, contractBaseURL+tc.path, nil)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.status, rec.Body)
			}
			if rec.Code == http.StatusServiceUnavailable && rec.Header().Get("Retry-After") == "" {
				t.Error("503 without Retry-After")
			}
			if ok, errs := v.ValidateHttpResponse(req, rec.Result()); !ok {
				for _, e := range errs {
					t.Errorf("%s\n%v", e, e.SchemaValidationErrors)
				}
				t.Logf("body: %s", rec.Body)
			}
		})
	}
}

func TestRegistryResponseLeavesOutVersionsOutsideTheContract(t *testing.T) {
	addon := healthCheckAddon()
	legacy := addon.Versions[0]
	legacy.Version = "1.2.3"
	addon.Versions = append(addon.Versions, legacy)

	resp := registryResponse(addon, contractBaseURL)
	if err := resp.Validate(); err != nil {
		t.Fatalf("response breaks the contract: %v", err)
	}
	for _, v := range resp.Versions {
		if v.Version == "1.2.3" {
			t.Fatalf("version %q is outside the contract but was listed", v.Version)
		}
	}
	if len(resp.Versions) != 2 {
		t.Fatalf("got %d versions, want the 2 valid ready ones", len(resp.Versions))
	}
}

type contractTokens struct {
	token *models.APIToken
	err   error
}

func (f contractTokens) GetActiveByHash(string) (*models.APIToken, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.token != nil {
		return f.token, nil
	}
	return nil, repository.ErrNotFound
}

func (contractTokens) TouchLastUsed(uuid.UUID, time.Time) error { return nil }

// TestRegistryAuthContract runs the real authentication middleware in front of
// the registry routes and checks its answers against docs/openapi.yaml.
func TestRegistryAuthContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	v := contractValidator(t)
	never := func(c *gin.Context) { t.Errorf("handler ran for %s", c.Request.URL) }
	expires := time.Now().Add(time.Hour)
	syncOnly := &models.APIToken{Base: models.Base{CreatedAt: time.Now()}, UserID: new(uuid.New()), Scopes: []string{"addons:sync"}, ExpiresAt: &expires}

	tests := []struct {
		name   string
		tokens middleware.TokenStore
		mode   config.Mode
		token  string
		path   string
		status int
	}{
		{"private without token", contractTokens{}, "private", "", "/registry/v1/addons/acme/health-check", http.StatusUnauthorized},
		{"unknown token", contractTokens{}, "public", "odp_unknown", "/registry/v1/addons/essentials", http.StatusUnauthorized},
		{"unknown token on zipball", contractTokens{}, "public", "odp_unknown", "/registry/v1/zipball/f1740dd9-ca0e-42fd-a63b-b553d3fd3882/6b6c390a387c81ee604b602e49ca6c35646cc619", http.StatusUnauthorized},
		{"token without the read scope", contractTokens{token: syncOnly}, "public", "odp_pat_sync", "/registry/v1/addons/acme/health-check", http.StatusForbidden},
		{"token lookup fails", contractTokens{err: errors.New("connection refused")}, "public", "odp_any", "/registry/v1/addons/acme/health-check", http.StatusServiceUnavailable},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			auth := middleware.RegistryAuth(tc.tokens, tokenissuer.Days(apitoken.DefaultMaxLifetimeDays), tc.mode, contractBaseURL, time.Now)
			r.GET("/registry/v1/addons/*name", auth, never)
			r.GET("/registry/v1/zipball/:addon_id/:reference", auth, never)
			req := httptest.NewRequest(http.MethodGet, contractBaseURL+tc.path, nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.status, rec.Body)
			}
			if ok, errs := v.ValidateHttpResponse(req, rec.Result()); !ok {
				for _, e := range errs {
					t.Errorf("%s\n%v", e, e.SchemaValidationErrors)
				}
				t.Logf("body: %s", rec.Body)
			}
		})
	}
}

// TestWebhookContract runs the real webhook handler and token middleware on
// fake repositories and checks the answers against docs/openapi.yaml.
func TestWebhookContract(t *testing.T) {
	v := contractValidator(t)
	owner := uuid.New()
	created, expires := time.Now(), time.Now().Add(time.Hour)
	tokens := fakeTokens{apitoken.Hash(plainToken): {Base: models.Base{CreatedAt: created}, UserID: &owner, Scopes: []string{apitoken.ScopeAddonsSync}, ExpiresAt: &expires}}
	store := &fakeWebhookStore{}
	store.add("https://git.acme.example/acme/addons.git", uuid.New(), "odp_whs_acme")
	store.add("https://git.acme.example/acme/tools.git", owner, "")
	r := webhookRouter(tokens, store)
	push := `{"ref":"refs/heads/main","repository":{"full_name":"acme/addons","clone_url":"https://git.acme.example/acme/addons.git"}}`
	tools := `{"repository":{"full_name":"acme/tools"}}`

	tests := []struct {
		name   string
		req    webhookRequest
		status int
	}{
		{"signed push", webhookRequest{signature: sign(push, "odp_whs_acme"), body: push}, http.StatusOK},
		{"push with a token", webhookRequest{token: plainToken, body: tools}, http.StatusOK},
		{"ignored event", webhookRequest{signature: sign(push, "odp_whs_acme"), event: "issues", body: push}, http.StatusAccepted},
		{"missing auth", webhookRequest{body: push}, http.StatusUnauthorized},
		{"bad signature", webhookRequest{signature: sign(push, "odp_whs_other"), body: push}, http.StatusUnauthorized},
		{"token for the repository of another owner", webhookRequest{token: plainToken, body: push}, http.StatusOK},
		{"broken json", webhookRequest{token: plainToken, body: `{"repository":`}, http.StatusBadRequest},
		{"no repository", webhookRequest{token: plainToken, body: `{}`}, http.StatusUnprocessableEntity},
		{"oversized payload", webhookRequest{token: plainToken, body: `{"pad":"` + strings.Repeat("x", maxWebhookBytes) + `"}`}, http.StatusRequestEntityTooLarge},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := tc.req.build()
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.status, rec.Body)
			}
			if ok, errs := v.ValidateHttpResponse(req, rec.Result()); !ok {
				for _, e := range errs {
					t.Errorf("%s\n%v", e, e.SchemaValidationErrors)
				}
				t.Logf("body: %s", rec.Body)
			}
		})
	}
}

// TestOAuthContract runs the real /oauth handlers for the answers they give
// before they need the database and checks them against docs/openapi.yaml.
// The answers that need it are checked in the router's integration tests.
func TestOAuthContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	v := contractValidator(t)
	devices := NewDeviceHandler(nil, nil, contractBaseURL, time.Now)
	verifier := workload.NewVerifier([]config.WorkloadIdentityProvider{{Name: "acme-ci", Issuer: "https://ci.acme.example"}}, contractBaseURL, nil)
	workloads := NewWorkloadIdentityHandler(nil, nil, nil, nil, verifier, time.Now)
	r := gin.New()
	r.Use(middleware.RequestID(), problem.Handler(slog.New(slog.DiscardHandler)))
	r.POST("/oauth/device/code", devices.Code)
	r.POST("/oauth/token", OAuthToken(devices, workloads))

	const deviceGrant = "urn:ietf:params:oauth:grant-type:device_code"
	// The wrong token type is refused before the database is needed.
	refusedExchange := url.Values{
		"grant_type":                 {tokenExchangeGrantType},
		"workload_identity_provider": {"acme-ci"},
		"service_account":            {"acme-ci"},
		"subject_token_type":         {accessTokenType},
		"subject_token":              {"eyJhbGciOiJSUzI1NiJ9.e30.c2ln"},
	}
	tests := []struct {
		name   string
		path   string
		form   url.Values
		status int
		error  string
	}{
		{"device code for an unknown client", "/oauth/device/code", url.Values{"client_id": {"acme"}}, http.StatusBadRequest, "invalid_client"},
		{"device code for an unknown scope", "/oauth/device/code", url.Values{"client_id": {deviceClientID}, "scope": {"addons:write"}}, http.StatusBadRequest, "invalid_scope"},
		{"token without a grant", "/oauth/token", url.Values{"client_id": {deviceClientID}}, http.StatusBadRequest, "invalid_request"},
		{"token of another grant", "/oauth/token", url.Values{"grant_type": {"client_credentials"}}, http.StatusBadRequest, "unsupported_grant_type"},
		{"device grant for an unknown client", "/oauth/token", url.Values{"grant_type": {deviceGrant}, "client_id": {"acme"}, "device_code": {"acme"}}, http.StatusBadRequest, "invalid_client"},
		{"device grant without a device code", "/oauth/token", url.Values{"grant_type": {deviceGrant}, "client_id": {deviceClientID}}, http.StatusBadRequest, "invalid_request"},
		{"token exchange refused", "/oauth/token", refusedExchange, http.StatusBadRequest, "invalid_request"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, contractBaseURL+tc.path, strings.NewReader(tc.form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), `"error":"`+tc.error+`"`) {
				t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.error)
			}
			if ok, errs := v.ValidateHttpResponse(req, rec.Result()); !ok {
				for _, e := range errs {
					t.Errorf("%s\n%v", e, e.SchemaValidationErrors)
				}
				t.Logf("body: %s", rec.Body)
			}
		})
	}
}
