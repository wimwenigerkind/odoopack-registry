package handler

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/wimwenigerkind/odoopack-registry/internal/models"
)

func TestAddonResponseKeepsTheAddonFlat(t *testing.T) {
	body, err := json.Marshal(addonResponse{Addon: &models.Addon{Name: "acme_essentials"}, CanWrite: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"name":"acme_essentials"`, `"can_write":true`, `"can_manage":false`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("response lacks %s: %s", want, body)
		}
	}
}

func TestRepoResponseKeepsTheRepoFlat(t *testing.T) {
	body, err := json.Marshal(repoResponse{Repo: &models.Repo{GitURL: "https://git.example.com/acme/addons.git"}, CanManage: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"git_url":"https://git.example.com/acme/addons.git"`, `"can_manage":true`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("response lacks %s: %s", want, body)
		}
	}
}
