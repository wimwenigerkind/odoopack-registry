//go:build integration

package router

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/pb33f/libopenapi"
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
