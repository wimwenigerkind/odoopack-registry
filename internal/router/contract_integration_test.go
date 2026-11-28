//go:build integration

package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/pb33f/libopenapi"
	validator "github.com/pb33f/libopenapi-validator"
	"github.com/pb33f/libopenapi-validator/schema_validation"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
)

// Unknown routes, wrong methods and panics have no operation in
// docs/openapi.yaml, so their bodies are checked against its Problem schema
// on the engine production serves.
func TestRegistryFallbackContract(t *testing.T) {
	spec, err := os.ReadFile("../../docs/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := libopenapi.NewDocument(spec)
	if err != nil {
		t.Fatal(err)
	}
	model, err := doc.BuildV3Model()
	if err != nil {
		t.Fatal(err)
	}
	schema := model.Model.Components.Schemas.GetOrZero("Problem").Schema()
	validator := schema_validation.NewSchemaValidator()

	e := newEnv(t, config.ModePublic)
	// Only this test registers the route, the production routes stay as they are.
	e.engine.GET("/registry/v1/test-panic", func(*gin.Context) { panic("acme test panic") })

	for _, tc := range []struct {
		name   string
		method string
		path   string
		status int
		code   string
	}{
		{"unknown route", http.MethodGet, "/registry/v1/unknown", http.StatusNotFound, "not_found"},
		{"zipball without reference", http.MethodGet, "/registry/v1/zipball/f1740dd9-ca0e-42fd-a63b-b553d3fd3882", http.StatusNotFound, "not_found"},
		{"wrong method", http.MethodPost, "/registry/v1/addons/acme/health-check", http.StatusMethodNotAllowed, "method_not_allowed"},
		{"panic", http.MethodGet, "/registry/v1/test-panic", http.StatusInternalServerError, "internal_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			e.engine.ServeHTTP(rec, httptest.NewRequest(tc.method, testBaseURL+tc.path, nil))
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.status, rec.Body)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
				t.Errorf("Content-Type = %q, want application/problem+json", got)
			}
			if ok, errs := validator.ValidateSchemaBytes(schema, rec.Body.Bytes()); !ok {
				for _, e := range errs {
					t.Errorf("%s\n%v", e, e.SchemaValidationErrors)
				}
			}
			if !strings.Contains(rec.Body.String(), `"code":"`+tc.code+`"`) {
				t.Errorf("body = %s, want code %s", rec.Body, tc.code)
			}
		})
	}
}

// The /oauth answers that need the database, on the engine production
// serves; the others are checked in the handler's contract test.
func TestOAuthContract(t *testing.T) {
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
	issuer := newFakeIssuer(t)
	e := newEnvWith(t, config.ModePrivate, issuer.verifier())
	_, cookie := e.login("acme-dev", false)
	sa := e.serviceAccount("acme-ci")
	e.bind(sa, ciProvider, ciSubject)

	check := func(name, path string, form url.Values, status int, want string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, testBaseURL+path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		e.engine.ServeHTTP(w, req)
		if w.Code != status || !strings.Contains(w.Body.String(), want) {
			t.Fatalf("%s: %d %s, want %d with %s", name, w.Code, w.Body, status, want)
		}
		if ok, errs := v.ValidateHttpResponse(req, w.Result()); !ok {
			for _, err := range errs {
				t.Errorf("%s: %s\n%v", name, err, err.SchemaValidationErrors)
			}
			t.Logf("body: %s", w.Body)
		}
		return w
	}

	w := check("device code", "/oauth/device/code", url.Values{"client_id": {"odoopack-cli"}, "scope": {"addons:read addons:sync"}}, http.StatusOK, `"device_code":"`)
	var code deviceCode
	if err := json.Unmarshal(w.Body.Bytes(), &code); err != nil || code.DeviceCode == "" {
		t.Fatalf("device code: %v %s", err, w.Body)
	}
	poll := url.Values{
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		"client_id":   {"odoopack-cli"},
		"device_code": {code.DeviceCode},
	}
	check("pending", "/oauth/token", poll, http.StatusBadRequest, `"error":"authorization_pending"`)
	check("slow down", "/oauth/token", poll, http.StatusBadRequest, `"error":"slow_down"`)
	if w := e.do(http.MethodPost, "/api/v1/device/"+code.UserCode, `{"approve":true}`, cookie); w.Code != http.StatusNoContent {
		t.Fatalf("approve: %d %s", w.Code, w.Body)
	}
	check("device token", "/oauth/token", poll, http.StatusOK, `"access_token":"`)
	check("token exchange", "/oauth/token", exchangeForm(ciProvider, sa.Name, issuer.sign(t, issuer.claims(e.now()))), http.StatusOK, `"issued_token_type":"`)
}
