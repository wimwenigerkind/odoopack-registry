//go:build integration

package router

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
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
		{"same name", http.MethodPost, "/api/v1/groups", `{"name":"acme"}`, admin, 409, `{"error":"a group of this name exists"}`},
		{"no name", http.MethodPost, "/api/v1/groups", `{}`, admin, 422, `{"error":"name is required"}`},
		{"add member", http.MethodPost, groupPath + "/members", `{"user_id":"` + member.ID.String() + `"}`, admin, 204, ""},
		{"user id no uuid", http.MethodPost, groupPath + "/members", `{"user_id":"acme"}`, admin, 400, `{"error":"the request body has an invalid value"}`},
		{"unknown group", http.MethodGet, "/api/v1/groups/" + uuid.NewString(), "", admin, 404, `{"error":"group not found"}`},
		{"not an admin", http.MethodGet, "/api/v1/groups", "", memberCookie, 403, `{"error":"admin required"}`},
		{"signed out", http.MethodGet, "/api/v1/groups", "", nil, 401, `{"error":"not authenticated"}`},
	} {
		w := e.do(tc.method, tc.path, tc.body, tc.cookie)
		if w.Code != tc.status || w.Body.String() != tc.want {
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
