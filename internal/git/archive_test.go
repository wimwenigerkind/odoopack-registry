package git

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

const testManifest = "{'name': 'Test Addon', 'version': '17.0.1.0.0', 'depends': ['base']}\n"

// runGit runs the git CLI, which the tests use to build repositories and to
// serve them the way a forge does.
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return strings.TrimSpace(string(gitOutput(t, dir, args...)))
}

func gitOutput(t *testing.T, dir string, args ...string) []byte {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, stderr.String())
	}
	return out
}

// commitRepo creates a repository whose single commit holds files, where a
// value starting with "->" becomes a symlink to the rest of the value and a
// name ending in ".sh" becomes executable.
func commitRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q", "-b", "main")
	writeFiles(t, dir, files)
	commitAll(t, dir, "init")
	return dir
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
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
		mode := os.FileMode(0o644)
		if strings.HasSuffix(name, ".sh") {
			mode = 0o755
		}
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
}

// commitAll commits everything on the checked out branch and returns the
// commit.
func commitAll(t *testing.T, dir, message string) string {
	t.Helper()
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false",
		"commit", "-q", "-m", message)
	return runGit(t, dir, "rev-parse", "HEAD")
}

func commitReadme(t *testing.T, dir, content string) string {
	t.Helper()
	writeFiles(t, dir, map[string]string{"README.md": content})
	return commitAll(t, dir, content)
}

// treeAt opens the tree at rev:subpath of the repository in dir.
func treeAt(t *testing.T, dir, rev, subpath string) (*object.Commit, *object.Tree) {
	t.Helper()
	repo, err := gogit.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := repo.ResolveRevision(plumbing.Revision(rev))
	if err != nil {
		t.Fatal(err)
	}
	commit, err := repo.CommitObject(*hash)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := subtree(commit, subpath)
	if err != nil {
		t.Fatal(err)
	}
	return commit, tree
}

// serveRepo serves the repository in dir over https through git's own smart
// http backend, the way a forge would. go-git speaks protocol v0, where the
// server sends an unadvertised commit only when allowSHA turns that on.
func serveRepo(t *testing.T, dir string, allowSHA bool) string {
	t.Helper()
	execPath := runGit(t, dir, "--exec-path")
	env := []string{"GIT_PROJECT_ROOT=" + dir, "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
	if allowSHA {
		env = append(env, "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=uploadpack.allowReachableSHA1InWant", "GIT_CONFIG_VALUE_0=true")
	}
	srv := httptest.NewTLSServer(&cgi.Handler{Path: filepath.Join(execPath, "git-http-backend"), Env: env})
	t.Cleanup(srv.Close)
	SkipRemoteCheck(t)
	TrustAnyTLS(t)
	return srv.URL + "/.git"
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

	_, tree := treeAt(t, dir, "main", "")
	if got := readReadme(tree); got != "" {
		t.Errorf("readme = %q, want empty", got)
	}
	if got := readManifest(tree, "main", ""); got != nil {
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
			_, tree := treeAt(t, dir, "main", tt.subpath)
			if got := readReadme(tree); got != tt.want {
				t.Errorf("readme = %.40q, want %.40q", got, tt.want)
			}
		})
	}
}

func TestReadManifest(t *testing.T) {
	dir := commitRepo(t, map[string]string{"addon/__manifest__.py": testManifest})

	_, tree := treeAt(t, dir, "main", "addon")
	m := readManifest(tree, "main", "addon")
	if m == nil {
		t.Fatal("manifest = nil, want parsed manifest")
	}
	if m.Name != "Test Addon" {
		t.Errorf("name = %q, want %q", m.Name, "Test Addon")
	}
}

type zipEntry struct {
	mode    os.FileMode
	content string
}

func readZip(t *testing.T, data []byte) map[string]zipEntry {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string]zipEntry{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		entries[f.Name] = zipEntry{mode: f.Mode(), content: string(content)}
	}
	return entries
}

// The archive must hold what git archive puts into it: the same paths,
// modes, links and contents, with export-ignore honored at every level.
func TestWriteArchiveMatchesGitArchive(t *testing.T) {
	dir := commitRepo(t, map[string]string{
		"addon/__manifest__.py":       testManifest,
		"addon/README.md":             "# Acme\n",
		"addon/static/logo.svg":       "<svg/>",
		"addon/tools/build.sh":        "#!/bin/sh\n",
		"addon/link.md":               "->README.md",
		"addon/.gitattributes":        "tests export-ignore\n*.bak export-ignore\n",
		"addon/tests/test_acme.py":    "pass\n",
		"addon/notes.bak":             "old",
		"addon/static/.gitattributes": "draft.svg export-ignore\n",
		"addon/static/draft.svg":      "<svg/>",
		"other/file.txt":              "outside",
	})

	for _, subpath := range []string{"", "addon"} {
		t.Run("subpath "+subpath, func(t *testing.T) {
			treeish := "main"
			if subpath != "" {
				treeish += ":" + subpath
			}
			want := readZip(t, gitOutput(t, dir, "archive", "--format=zip", "--prefix=acme/", treeish))

			commit, tree := treeAt(t, dir, "main", subpath)
			name, _, err := writeArchive(context.Background(), tree, commit.Committer.When, "acme", testLimits.Zip)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = os.Remove(name) }()
			data, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			got := readZip(t, data)

			names, gotNames := slices.Sorted(maps.Keys(want)), slices.Sorted(maps.Keys(got))
			if !slices.Equal(gotNames, names) {
				t.Fatalf("entries\n got %q\nwant %q", gotNames, names)
			}
			for n, w := range want {
				if g := got[n]; g != w {
					t.Errorf("%s: got %v %q, want %v %q", n, g.mode, g.content, w.mode, w.content)
				}
			}
		})
	}
}

func TestCloneAndZipArchivesTheListedCommit(t *testing.T) {
	dir := commitRepo(t, map[string]string{"README.md": "listed"})
	url := serveRepo(t, dir, true)

	refs, err := LsRemote(context.Background(), url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 || refs[0].FullName() != "refs/heads/main" {
		t.Fatalf("refs = %+v, want main", refs)
	}
	listed := refs[0].SHA
	commitReadme(t, dir, "pushed after the listing")

	res, err := CloneAndZip(context.Background(), url, nil, "refs/heads/main", listed, "acme", "", testLimits)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(res.ZipPath)
	if res.Readme != "listed" {
		t.Errorf("readme = %q, want the listed commit", res.Readme)
	}

	_, err = CloneAndZip(context.Background(), serveRepo(t, dir, false), nil, "refs/heads/main", listed, "acme", "", testLimits)
	if !errors.Is(err, ErrRefMoved) {
		t.Errorf("without fetching by commit: err = %v, want ErrRefMoved", err)
	}
}

// A branch and a tag of one name are different versions (dev-<name> and
// <name>); each builds from its own commit, also when the commit has to be
// fetched by its ref.
func TestCloneAndZipKeepsBranchAndTagApart(t *testing.T) {
	dir := commitRepo(t, map[string]string{"README.md": "tag"})
	tagSHA := runGit(t, dir, "rev-parse", "HEAD")
	runGit(t, dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "tag", "-a", "-m", "release", "19.0.1.0.0")
	runGit(t, dir, "checkout", "-q", "-b", "19.0.1.0.0")
	branchSHA := commitReadme(t, dir, "branch")

	for _, allowSHA := range []bool{true, false} {
		url := serveRepo(t, dir, allowSHA)
		for _, tc := range []struct{ ref, sha, want string }{
			{"refs/tags/19.0.1.0.0", tagSHA, "tag"},
			{"refs/heads/19.0.1.0.0", branchSHA, "branch"},
		} {
			res, err := CloneAndZip(context.Background(), url, nil, tc.ref, tc.sha, "acme", "", testLimits)
			if err != nil {
				t.Fatalf("allowSHA=%v %s: %v", allowSHA, tc.ref, err)
			}
			_ = os.Remove(res.ZipPath)
			if res.Readme != tc.want {
				t.Errorf("allowSHA=%v %s: readme = %q, want %q", allowSHA, tc.ref, res.Readme, tc.want)
			}
		}
	}
}

// A pinned commit that is no longer the tip of anything is fetched with the
// history of every branch and tag when the server refuses it by itself.
func TestCloneAndZipAtSHAFetchesAnOlderCommit(t *testing.T) {
	dir := commitRepo(t, map[string]string{"README.md": "old"})
	old := runGit(t, dir, "rev-parse", "HEAD")
	commitReadme(t, dir, "new")

	for _, allowSHA := range []bool{true, false} {
		res, err := CloneAndZipAtSHA(context.Background(), serveRepo(t, dir, allowSHA), nil, old, "acme", "", testLimits)
		if err != nil {
			t.Fatalf("allowSHA=%v: %v", allowSHA, err)
		}
		_ = os.Remove(res.ZipPath)
		if res.Readme != "old" {
			t.Errorf("allowSHA=%v: readme = %q, want the pinned commit", allowSHA, res.Readme)
		}
	}
}

func TestLsRemotePeelsAnnotatedTags(t *testing.T) {
	dir := commitRepo(t, map[string]string{"README.md": "x"})
	sha := runGit(t, dir, "rev-parse", "HEAD")
	runGit(t, dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "tag", "-a", "-m", "release", "17.0.1.0.0")
	runGit(t, dir, "tag", "17.0.1.0.1")

	refs, err := LsRemote(context.Background(), serveRepo(t, dir, false), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []Ref{
		{Type: RefBranch, Name: "main", SHA: sha},
		{Type: RefTag, Name: "17.0.1.0.0", SHA: sha},
		{Type: RefTag, Name: "17.0.1.0.1", SHA: sha},
	}
	if !slices.Equal(refs, want) {
		t.Errorf("refs = %+v, want %+v", refs, want)
	}
}
