package git

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	odoomanifest "github.com/wimwenigerkind/odoo-manifest"
	"github.com/wimwenigerkind/odoopack-registry/internal/validate"
)

type ArchiveResult struct {
	ZipPath     string
	ContentHash string
	SizeBytes   int64
	Readme      string
	Manifest    *odoomanifest.Manifest
}

// CloneAndZip archives sha, the commit ls-remote listed for ref, a full ref
// name such as refs/heads/main. It fetches the commit itself, so a push after
// the listing cannot change what is archived. A server that refuses to send an
// unadvertised commit gets the ref instead, and the build fails if the ref no
// longer points at sha.
func CloneAndZip(ctx context.Context, url string, creds *Credentials, ref, sha, rootDir, subpath string, limits SizeLimits) (ArchiveResult, error) {
	return cloneAndZip(ctx, "odoopack-build-*", url, sha, rootDir, subpath, limits, func(ctx context.Context, repo *gogit.Repository) error {
		return fetchListed(ctx, repo, creds, url, ref, sha)
	})
}

func CloneAndZipAtSHA(ctx context.Context, url string, creds *Credentials, sha, rootDir, subpath string, limits SizeLimits) (ArchiveResult, error) {
	return cloneAndZip(ctx, "odoopack-pinned-*", url, sha, rootDir, subpath, limits, func(ctx context.Context, repo *gogit.Repository) error {
		return fetchSHA(ctx, repo, creds, url, sha)
	})
}

// cloneAndZip fetches sha into an empty bare repository and archives it.
// Without a worktree the repository holds only compressed objects, so a small
// pack cannot expand on disk at checkout; the archive and the metadata are
// read from the object database.
func cloneAndZip(ctx context.Context, pattern, url, sha, rootDir, subpath string, limits SizeLimits, fetch func(ctx context.Context, repo *gogit.Repository) error) (ArchiveResult, error) {
	tmp, err := os.MkdirTemp("", pattern)
	if err != nil {
		return ArchiveResult{}, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	repo, err := gogit.PlainInit(filepath.Join(tmp, "src"), true)
	if err != nil {
		return ArchiveResult{}, fmt.Errorf("git init: %w", err)
	}
	if _, err := repo.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{url}}); err != nil {
		return ArchiveResult{}, fmt.Errorf("git remote add: %w", err)
	}
	if err := checkRemote(ctx, url); err != nil {
		return ArchiveResult{}, err
	}
	fetchCtx, fetchDone := watchSize(ctx, tmp, limits.Clone)
	err = fetch(fetchCtx, repo)
	if sizeErr := fetchDone(); sizeErr != nil {
		err = fmt.Errorf("git fetch %s: %w", sha, sizeErr)
	}
	if err != nil {
		return ArchiveResult{}, err
	}

	commit, err := repo.CommitObject(plumbing.NewHash(sha))
	if err != nil {
		return ArchiveResult{}, fmt.Errorf("git fetch %s: %w", sha, err)
	}
	tree, err := subtree(commit, subpath)
	if err != nil {
		return ArchiveResult{}, err
	}

	outName, size, err := writeArchive(ctx, tree, commit.Committer.When, rootDir, limits.Zip)
	if err != nil {
		return ArchiveResult{}, err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.Remove(outName)
		}
	}()

	hash, err := sha256File(outName)
	if err != nil {
		return ArchiveResult{}, err
	}

	keep = true
	return ArchiveResult{
		ZipPath:     outName,
		ContentHash: hash,
		SizeBytes:   size,
		Readme:      readReadme(tree),
		Manifest:    readManifest(tree, sha, subpath),
	}, nil
}

func subtree(commit *object.Commit, subpath string) (*object.Tree, error) {
	tree, err := commit.Tree()
	if err != nil {
		return nil, fmt.Errorf("git tree %s: %w", commit.Hash, err)
	}
	cleaned := strings.Trim(subpath, "/")
	if cleaned == "" {
		return tree, nil
	}
	sub, err := tree.Tree(cleaned)
	if err != nil {
		return nil, fmt.Errorf("git tree %s:%s: %w", commit.Hash, cleaned, err)
	}
	return sub, nil
}

// ErrRefMoved is a ref that points at another commit than the listing said.
var ErrRefMoved = errors.New("ref moved since it was listed")

// fetchedRef receives what a fetch brought, so that a fetch by ref can be
// compared with the listed commit.
const fetchedRef = "refs/odoopack/fetched"

func fetchListed(ctx context.Context, repo *gogit.Repository, creds *Credentials, url, ref, sha string) error {
	err := fetch(ctx, repo, creds, 1, sha+":"+fetchedRef)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("git fetch %s: %w", sha, err)
	}
	if err := checkRemote(ctx, url); err != nil {
		return err
	}
	if err := fetch(ctx, repo, creds, 1, "+"+ref+":"+fetchedRef); err != nil {
		return fmt.Errorf("git fetch %s: %w", ref, err)
	}
	got, err := peeledCommit(repo, fetchedRef)
	if err != nil {
		return fmt.Errorf("git rev-parse %s: %w", ref, err)
	}
	if got != sha {
		return fmt.Errorf("%w: %s is at %s, listed at %s", ErrRefMoved, ref, got, sha)
	}
	return nil
}

func fetchSHA(ctx context.Context, repo *gogit.Repository, creds *Credentials, url, sha string) error {
	if err := fetch(ctx, repo, creds, 1, sha+":"+fetchedRef); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("git fetch %s: %w", sha, err)
		}
		if err := checkRemote(ctx, url); err != nil {
			return err
		}
		if err := fetch(ctx, repo, creds, 0, "+refs/heads/*:refs/remotes/origin/*", "+refs/tags/*:refs/tags/*"); err != nil {
			return fmt.Errorf("git fetch %s: %w", sha, err)
		}
	}
	return nil
}

func fetch(ctx context.Context, repo *gogit.Repository, creds *Credentials, depth int, refspecs ...string) error {
	specs := make([]config.RefSpec, len(refspecs))
	for i, s := range refspecs {
		specs[i] = config.RefSpec(s)
	}
	err := repo.FetchContext(ctx, &gogit.FetchOptions{
		RemoteName: "origin",
		RefSpecs:   specs,
		Depth:      depth,
		Tags:       gogit.NoTags,
		Auth:       creds.authMethod(),
	})
	if errors.Is(err, gogit.NoErrAlreadyUpToDate) {
		return nil
	}
	return withCause(ctx, err)
}

// peeledCommit resolves name to a commit, through an annotated tag if it
// points at one.
func peeledCommit(repo *gogit.Repository, name string) (string, error) {
	ref, err := repo.Reference(plumbing.ReferenceName(name), true)
	if err != nil {
		return "", err
	}
	hash := ref.Hash()
	if tag, err := repo.TagObject(hash); err == nil {
		commit, err := tag.Commit()
		if err != nil {
			return "", err
		}
		hash = commit.Hash
	}
	return hash.String(), nil
}

// withCause names why the context ended, such as the clone size limit of
// the watchdog, instead of a bare "context canceled".
func withCause(ctx context.Context, err error) error {
	if err == nil || ctx.Err() == nil {
		return err
	}
	return fmt.Errorf("%w: %w", context.Cause(ctx), err)
}

// checkRemote runs right before every clone, fetch and ls-remote. The
// transport resolves the name again on its own, so a DNS rebinding between
// this check and the connect still gets through; the egress NetworkPolicy of
// the deployment is the second line against that.
var checkRemote = validate.GitHost

// maxMetadataBytes caps the README and manifest read from a repository; a
// larger file is dropped rather than truncated.
const maxMetadataBytes = 1 << 20

func readReadme(tree *object.Tree) string {
	data := readBlob(tree, func(name string) bool {
		return strings.EqualFold(name, "README.md")
	})
	return string(data)
}

func readManifest(tree *object.Tree, commit, subpath string) *odoomanifest.Manifest {
	data := readBlob(tree, func(name string) bool {
		return name == "__manifest__.py"
	})
	if data == nil {
		return nil
	}
	m, err := odoomanifest.Parse(data)
	if err != nil {
		slog.Warn("parse manifest", "commit", commit, "subpath", subpath, "err", err)
		return nil
	}
	return &m
}

// readBlob returns the first regular file in tree whose name matches. It
// reads from the object database instead of a worktree so that a symlink in
// the repository can never point the reader at a file outside of it; symlink
// entries count as absent.
func readBlob(tree *object.Tree, match func(name string) bool) []byte {
	for _, entry := range tree.Entries {
		if !match(entry.Name) {
			continue
		}
		if entry.Mode != filemode.Regular && entry.Mode != filemode.Executable {
			continue
		}
		file, err := tree.TreeEntryFile(&entry)
		if err != nil || file.Size > maxMetadataBytes {
			return nil
		}
		return readAll(&file.Blob)
	}
	return nil
}

func readAll(blob *object.Blob) []byte {
	r, err := blob.Reader()
	if err != nil {
		return nil
	}
	defer func() { _ = r.Close() }()
	data, err := io.ReadAll(r)
	if err != nil {
		return nil
	}
	return data
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // a file in our own temp directory
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
