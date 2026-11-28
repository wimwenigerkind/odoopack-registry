package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const testManifest = "{'name': 'Test Addon', 'version': '17.0.1.0.0', 'depends': ['base']}\n"

// commitRepo creates a repository whose single commit holds files, where a
// value starting with "->" becomes a symlink to the rest of the value.
func commitRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if target, ok := strings.CutPrefix(content, "->"); ok {
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false",
			"commit", "-q", "-m", "init"},
	} {
		if err := runGit(context.Background(), dir, nil, args...); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestReadMetadataSkipsSymlinks(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte("DATABASE_URL=postgres://leak"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := commitRepo(t, map[string]string{
		"README.md":       "->" + secret,
		"__manifest__.py": "->" + secret,
	})

	if got := readReadme(context.Background(), dir, "main", ""); got != "" {
		t.Errorf("readme = %q, want empty", got)
	}
	if got := readManifest(context.Background(), dir, "main", ""); got != nil {
		t.Errorf("manifest = %+v, want nil", got)
	}
}

func TestReadReadme(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		subpath string
		want    string
	}{
		{
			name:  "regular",
			files: map[string]string{"README.md": "# Hello\n"},
			want:  "# Hello\n",
		},
		{
			name:  "lowercase",
			files: map[string]string{"readme.md": "# lower\n"},
			want:  "# lower\n",
		},
		{
			name:  "oversized",
			files: map[string]string{"README.md": strings.Repeat("a", maxMetadataBytes+1)},
			want:  "",
		},
		{
			name: "subpath",
			files: map[string]string{
				"README.md":       "# root\n",
				"addon/README.md": "# addon\n",
			},
			subpath: "/addon/",
			want:    "# addon\n",
		},
		{
			name:  "missing",
			files: map[string]string{"other.txt": "x"},
			want:  "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := commitRepo(t, tt.files)
			if got := readReadme(context.Background(), dir, "main", tt.subpath); got != tt.want {
				t.Errorf("readme = %.40q, want %.40q", got, tt.want)
			}
		})
	}
}

func TestReadManifest(t *testing.T) {
	dir := commitRepo(t, map[string]string{"addon/__manifest__.py": testManifest})

	m := readManifest(context.Background(), dir, "main", "addon")
	if m == nil {
		t.Fatal("manifest = nil, want parsed manifest")
	}
	if m.Name != "Test Addon" {
		t.Errorf("name = %q, want %q", m.Name, "Test Addon")
	}
}

func revParse(t *testing.T, dir, rev string) string {
	t.Helper()
	out, err := outputGit(context.Background(), dir, nil, "rev-parse", rev)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// commitReadme commits a new README on the checked out branch and returns the
// commit.
func commitReadme(t *testing.T, dir, content string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"add", "-A"},
		{"-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false",
			"commit", "-q", "-m", content},
	} {
		if err := runGit(context.Background(), dir, nil, args...); err != nil {
			t.Fatal(err)
		}
	}
	return revParse(t, dir, "HEAD")
}

// protocolV0 makes the client speak protocol v0, where the server refuses a
// commit that no ref advertises, so CloneAndZip has to fall back to the ref.
var protocolV0 = []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=protocol.version", "GIT_CONFIG_VALUE_0=0"}

func TestCloneAndZipArchivesTheListedCommit(t *testing.T) {
	dir := commitRepo(t, map[string]string{"README.md": "listed"})
	url, env := serveRepo(t, dir)

	refs, err := LsRemote(context.Background(), url, env)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 || refs[0].FullName() != "refs/heads/main" {
		t.Fatalf("refs = %+v, want main", refs)
	}
	listed := refs[0].SHA
	commitReadme(t, dir, "pushed after the listing")

	res, err := CloneAndZip(context.Background(), url, env, "refs/heads/main", listed, "acme", "", testLimits)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(res.ZipPath)
	if res.Readme != "listed" {
		t.Errorf("readme = %q, want the listed commit", res.Readme)
	}

	_, err = CloneAndZip(context.Background(), url, append(env, protocolV0...), "refs/heads/main", listed, "acme", "", testLimits)
	if !errors.Is(err, ErrRefMoved) {
		t.Errorf("without fetching by commit: err = %v, want ErrRefMoved", err)
	}
}

// A branch and a tag of one name are different versions (dev-<name> and
// <name>); each builds from its own commit, also when the commit has to be
// fetched by its ref.
func TestCloneAndZipKeepsBranchAndTagApart(t *testing.T) {
	dir := commitRepo(t, map[string]string{"README.md": "tag"})
	tagSHA := revParse(t, dir, "HEAD")
	for _, args := range [][]string{{"tag", "19.0.1.0.0"}, {"checkout", "-q", "-b", "19.0.1.0.0"}} {
		if err := runGit(context.Background(), dir, nil, args...); err != nil {
			t.Fatal(err)
		}
	}
	branchSHA := commitReadme(t, dir, "branch")
	url, env := serveRepo(t, dir)

	for _, tc := range []struct{ ref, sha, want string }{
		{"refs/tags/19.0.1.0.0", tagSHA, "tag"},
		{"refs/heads/19.0.1.0.0", branchSHA, "branch"},
	} {
		for name, env := range map[string][]string{"v2": env, "v0": append(slices.Clone(env), protocolV0...)} {
			res, err := CloneAndZip(context.Background(), url, env, tc.ref, tc.sha, "acme", "", testLimits)
			if err != nil {
				t.Fatalf("%s %s: %v", name, tc.ref, err)
			}
			_ = os.Remove(res.ZipPath)
			if res.Readme != tc.want {
				t.Errorf("%s %s: readme = %q, want %q", name, tc.ref, res.Readme, tc.want)
			}
		}
	}
}
