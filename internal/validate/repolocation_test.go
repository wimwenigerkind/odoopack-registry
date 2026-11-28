package validate

import "testing"

func TestParseRepoLocation(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want RepoLocation
		ok   bool
	}{
		{"https://git.acme.example/acme/addons.git", RepoLocation{"git.acme.example", "acme/addons"}, true},
		{"https://git.acme.example/acme/addons", RepoLocation{"git.acme.example", "acme/addons"}, true},
		{"https://git.acme.example/acme/addons/", RepoLocation{"git.acme.example", "acme/addons"}, true},
		{"https://Git.Acme.Example:3000/acme/addons.git", RepoLocation{"git.acme.example", "acme/addons"}, true},
		{"http://git.acme.example/acme/addons", RepoLocation{"git.acme.example", "acme/addons"}, true},
		{"ssh://git@git.acme.example:2222/acme/addons.git", RepoLocation{"git.acme.example", "acme/addons"}, true},
		{"git@git.acme.example:acme/addons.git", RepoLocation{"git.acme.example", "acme/addons"}, true},
		{"https://git.acme.example/Acme/Addons", RepoLocation{"git.acme.example", "Acme/Addons"}, true},
		{"https://git.acme.example/acme/addons-extra.git", RepoLocation{"git.acme.example", "acme/addons-extra"}, true},
		{"https://git.acme.example/", RepoLocation{}, false},
		{"https://git.acme.example/acme", RepoLocation{}, false},
		{"https://git.acme.example//addons", RepoLocation{}, false},
		{"file:///srv/acme/addons.git", RepoLocation{}, false},
		{"acme/addons", RepoLocation{}, false},
		{"", RepoLocation{}, false},
	} {
		got, ok := ParseRepoLocation(tc.raw)
		if got != tc.want || ok != tc.ok {
			t.Errorf("ParseRepoLocation(%q) = %+v, %v, want %+v, %v", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
}

func TestRepoPath(t *testing.T) {
	for _, tc := range []struct {
		raw, want string
		ok        bool
	}{
		{"acme/addons", "acme/addons", true},
		{"/acme/addons.git/", "acme/addons", true},
		{"/", "", false},
		{"", "", false},
		{"acme", "", false},
		{"acme//addons", "", false},
	} {
		got, ok := RepoPath(tc.raw)
		if got != tc.want || ok != tc.ok {
			t.Errorf("RepoPath(%q) = %q, %v, want %q, %v", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
}
