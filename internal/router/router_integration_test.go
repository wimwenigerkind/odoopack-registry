//go:build integration

package router

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"gorm.io/gorm"
)

func TestGroupFlow(t *testing.T) {
	e := newEnv(t, "private")
	_, admin := e.login("acme-admin", true)
	member, memberCookie := e.login("acme-member", false)

	w := e.do(http.MethodPost, "/api/v1/groups", `{"name":"acme"}`, admin)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	if w.Header().Get(problem.HeaderRequestID) == "" {
		t.Error("response without a request id")
	}
	var group models.Group
	if err := json.Unmarshal(w.Body.Bytes(), &group); err != nil {
		t.Fatal(err)
	}
	groupPath := "/api/v1/groups/" + group.ID.String()

	for _, tc := range []struct {
		name, method, path, body string
		cookie                   *http.Cookie
		status                   int
		want                     string
	}{
		{"same name", http.MethodPost, "/api/v1/groups", `{"name":"acme"}`, admin, 409, "a group of this name exists"},
		{"no name", http.MethodPost, "/api/v1/groups", `{}`, admin, 422, "the request has invalid fields"},
		{"add member", http.MethodPost, groupPath + "/members", `{"user_id":"` + member.ID.String() + `"}`, admin, 204, ""},
		{"user id no uuid", http.MethodPost, groupPath + "/members", `{"user_id":"acme"}`, admin, 400, "the request body has an invalid value"},
		{"unknown group", http.MethodGet, "/api/v1/groups/" + uuid.NewString(), "", admin, 404, "group not found"},
		{"not an admin", http.MethodGet, "/api/v1/groups", "", memberCookie, 403, "admin required"},
		{"signed out", http.MethodGet, "/api/v1/groups", "", nil, 401, "not authenticated"},
	} {
		w := e.do(tc.method, tc.path, tc.body, tc.cookie)
		if w.Code != tc.status || detail(t, w) != tc.want {
			t.Errorf("%s: %d %s, want %d %s", tc.name, w.Code, w.Body, tc.status, tc.want)
		}
	}

	w = e.do(http.MethodGet, groupPath+"/members", "", admin)
	var members []models.GroupMembership
	if err := json.Unmarshal(w.Body.Bytes(), &members); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	if len(members) != 1 || members[0].UserID != member.ID {
		t.Errorf("members = %+v", members)
	}
}

// A failed permission lookup is no 404, which would hide an outage as a
// missing addon.
func TestAccessLookupFailure(t *testing.T) {
	e := newEnv(t, "private")
	owner, _ := e.login("acme-owner", false)
	_, member := e.login("acme-member", false)
	repo := models.Repo{GitURL: "https://git.acme.example/acme/addons.git", OwnerID: owner.ID}
	if err := e.db.Create(&repo).Error; err != nil {
		t.Fatal(err)
	}
	addon := models.Addon{Name: "acme_sale", RepoID: repo.ID, Visibility: models.VisibilityPrivate}
	if err := e.db.Create(&addon).Error; err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/addons/" + addon.ID.String()
	if w := e.do(http.MethodGet, path, "", member); w.Code != http.StatusNotFound {
		t.Fatalf("without a grant: %d %s", w.Code, w.Body)
	}

	stmt := &gorm.Statement{DB: e.db}
	if err := stmt.Parse(&models.GroupAddonAccess{}); err != nil {
		t.Fatal(err)
	}
	if err := e.db.Exec("DROP TABLE " + stmt.Schema.Table + " CASCADE").Error; err != nil {
		t.Fatal(err)
	}
	if w := e.do(http.MethodGet, path, "", member); w.Code != http.StatusInternalServerError {
		t.Errorf("lookup failed: %d %s, want 500", w.Code, w.Body)
	}
}

// detail is the detail of a problem+json answer, or "" for any other body.
func detail(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	if w.Header().Get("Content-Type") != "application/problem+json" {
		return ""
	}
	var p struct{ Detail string }
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	return p.Detail
}

func TestTokenFieldErrors(t *testing.T) {
	e := newEnv(t, "private")
	_, cookie := e.login("acme-dev", false)
	w := e.do(http.MethodPost, "/api/v1/me/tokens", `{"name":"ci","scopes":["addons:read","addons:write"],"expires_in_days":366}`, cookie)
	var body struct {
		Errors []problem.FieldError `json:"errors"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	want := []problem.FieldError{
		{Field: "scopes[1]", Code: problem.FieldNotAllowed, Message: "is not an allowed value"},
		{Field: "expires_in_days", Code: problem.FieldTooLarge, Message: "must be at most 365"},
	}
	if w.Code != http.StatusUnprocessableEntity || !slices.Equal(body.Errors, want) {
		t.Errorf("%d %s, want 422 with %+v", w.Code, w.Body, want)
	}
}

// An update answers like a read, so the client can render it as it is.
func TestUpdateAnswersTheResource(t *testing.T) {
	e := newEnv(t, "private")
	owner, cookie := e.login("acme-owner", false)
	first := models.OAuthIntegration{Provider: "github", OwnerID: owner.ID, AccountName: "acme", AccessToken: "gho_one"}
	second := models.OAuthIntegration{Provider: "github", OwnerID: owner.ID, AccountName: "acme-ci", AccessToken: "gho_two"}
	for _, it := range []*models.OAuthIntegration{&first, &second} {
		if err := e.db.Create(it).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := models.Repo{GitURL: "https://github.com/acme/addons.git", OwnerID: owner.ID, IntegrationID: &first.ID}
	if err := e.db.Create(&repo).Error; err != nil {
		t.Fatal(err)
	}
	addon := models.Addon{Name: "acme_sale", RepoID: repo.ID, Subpath: "addons/acme_sale", Visibility: models.VisibilityPrivate}
	if err := e.db.Create(&addon).Error; err != nil {
		t.Fatal(err)
	}

	w := e.do(http.MethodPatch, "/api/v1/addons/"+addon.ID.String(), `{"name":"acme_sale_extra"}`, cookie)
	var gotAddon struct {
		Name       string `json:"name"`
		Subpath    string `json:"subpath"`
		Visibility string `json:"visibility"`
		CanWrite   bool   `json:"can_write"`
		CanManage  bool   `json:"can_manage"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &gotAddon); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	// A field the body leaves out keeps its value.
	if w.Code != http.StatusOK || gotAddon.Name != "acme_sale_extra" || gotAddon.Subpath != "addons/acme_sale" ||
		gotAddon.Visibility != "private" || !gotAddon.CanWrite || !gotAddon.CanManage {
		t.Errorf("addon update: %d %s", w.Code, w.Body)
	}

	w = e.do(http.MethodPatch, "/api/v1/repos/"+repo.ID.String(), `{"integration_id":"`+second.ID.String()+`"}`, cookie)
	var gotRepo struct {
		CanManage   bool `json:"can_manage"`
		Integration struct {
			AccountName string `json:"account_name"`
		} `json:"integration"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &gotRepo); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	if w.Code != http.StatusOK || !gotRepo.CanManage || gotRepo.Integration.AccountName != "acme-ci" {
		t.Errorf("repo update: %d %s", w.Code, w.Body)
	}
}

// The foreign key from repos keeps an integration in use from being deleted;
// the answer names the repositories instead of failing with 500.
func TestDeleteIntegrationInUse(t *testing.T) {
	e := newEnv(t, "private")
	owner, cookie := e.login("acme-owner", false)
	used := models.OAuthIntegration{Provider: "github", OwnerID: owner.ID, AccountName: "acme", AccessToken: "gho_one"}
	unused := models.OAuthIntegration{Provider: "github", OwnerID: owner.ID, AccountName: "acme-ci", AccessToken: "gho_two"}
	for _, it := range []*models.OAuthIntegration{&used, &unused} {
		if err := e.db.Create(it).Error; err != nil {
			t.Fatal(err)
		}
	}
	repos := []models.Repo{
		{GitURL: "https://github.com/acme/sale.git", OwnerID: owner.ID, IntegrationID: &used.ID},
		{GitURL: "https://github.com/acme/addons.git", OwnerID: owner.ID, IntegrationID: &used.ID},
	}
	if err := e.db.Create(&repos).Error; err != nil {
		t.Fatal(err)
	}

	w := e.do(http.MethodDelete, "/api/v1/me/integrations/"+used.ID.String(), "", cookie)
	want := "the integration is used by https://github.com/acme/addons.git, https://github.com/acme/sale.git"
	if w.Code != http.StatusConflict || detail(t, w) != want {
		t.Errorf("used: %d %s, want 409 %q", w.Code, w.Body, want)
	}
	if err := e.db.First(&models.OAuthIntegration{}, "id = ?", used.ID).Error; err != nil {
		t.Errorf("used integration: %v, want it kept", err)
	}
	if w := e.do(http.MethodDelete, "/api/v1/me/integrations/"+unused.ID.String(), "", cookie); w.Code != http.StatusNoContent {
		t.Errorf("unused: %d %s, want 204", w.Code, w.Body)
	}

	if err := e.db.Model(&models.Repo{}).Where("integration_id = ?", used.ID).Update("integration_id", nil).Error; err != nil {
		t.Fatal(err)
	}
	if w := e.do(http.MethodDelete, "/api/v1/me/integrations/"+used.ID.String(), "", cookie); w.Code != http.StatusNoContent {
		t.Errorf("no longer used: %d %s, want 204", w.Code, w.Body)
	}
}

// Without the check in the repository the database refuses the delete as
// well, so a repository never loses its integration silently.
func TestReposReferenceIntegrations(t *testing.T) {
	e := newEnv(t, "private")
	owner, _ := e.login("acme-owner", false)
	it := models.OAuthIntegration{Provider: "github", OwnerID: owner.ID, AccountName: "acme", AccessToken: "gho_one"}
	if err := e.db.Create(&it).Error; err != nil {
		t.Fatal(err)
	}
	repo := models.Repo{GitURL: "https://github.com/acme/sale.git", OwnerID: owner.ID, IntegrationID: &it.ID}
	if err := e.db.Create(&repo).Error; err != nil {
		t.Fatal(err)
	}
	if err := e.db.Delete(&it).Error; !errors.Is(err, gorm.ErrForeignKeyViolated) {
		t.Errorf("raw delete: err = %v, want ErrForeignKeyViolated", err)
	}
}
