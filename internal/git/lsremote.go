package git

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/storage/memory"
)

type RefType string

const (
	RefTag    RefType = "tag"
	RefBranch RefType = "branch"
)

type Ref struct {
	Type RefType
	Name string
	SHA  string
}

// FullName keeps a branch and a tag of the same name apart.
func (r Ref) FullName() string {
	if r.Type == RefBranch {
		return "refs/heads/" + r.Name
	}
	return "refs/tags/" + r.Name
}

func LsRemote(ctx context.Context, url string, creds *Credentials) ([]Ref, error) {
	if err := checkRemote(ctx, url); err != nil {
		return nil, err
	}
	remote := gogit.NewRemote(memory.NewStorage(), &config.RemoteConfig{Name: "origin", URLs: []string{url}})
	listed, err := remote.ListContext(ctx, &gogit.ListOptions{Auth: creds.authMethod(), PeelingOption: gogit.AppendPeeled})
	if errors.Is(err, transport.ErrEmptyRemoteRepository) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("git ls-remote: %w", withCause(ctx, err))
	}

	type tagEntry struct {
		direct string
		peeled string
	}
	tags := map[string]*tagEntry{}
	var refs []Ref

	for _, r := range listed {
		if r.Type() != plumbing.HashReference {
			continue
		}
		sha, ref := r.Hash().String(), r.Name().String()
		switch {
		case strings.HasPrefix(ref, "refs/heads/"):
			refs = append(refs, Ref{
				Type: RefBranch,
				Name: strings.TrimPrefix(ref, "refs/heads/"),
				SHA:  sha,
			})
		case strings.HasPrefix(ref, "refs/tags/"):
			name := strings.TrimPrefix(ref, "refs/tags/")
			if before, ok := strings.CutSuffix(name, "^{}"); ok {
				name = before
				e, ok := tags[name]
				if !ok {
					e = &tagEntry{}
					tags[name] = e
				}
				e.peeled = sha
			} else {
				e, ok := tags[name]
				if !ok {
					e = &tagEntry{}
					tags[name] = e
				}
				e.direct = sha
			}
		}
	}
	slices.SortFunc(refs, func(a, b Ref) int { return strings.Compare(a.Name, b.Name) })

	for _, name := range slices.Sorted(maps.Keys(tags)) {
		e := tags[name]
		sha := e.peeled
		if sha == "" {
			sha = e.direct
		}
		refs = append(refs, Ref{Type: RefTag, Name: name, SHA: sha})
	}
	return refs, nil
}
