//go:build integration

package worker

import (
	"context"
	"log/slog"

	"github.com/wimwenigerkind/odoopack-registry/internal/git"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
)

// SetGit lets tests outside the package build without a git server.
func (c *Consumer) SetGit(
	lsRemote func(ctx context.Context, url string, creds *git.Credentials) ([]git.Ref, error),
	cloneAndZip func(ctx context.Context, url string, creds *git.Credentials, ref git.Ref, rootDir, subpath string) (git.ArchiveResult, error),
) {
	c.lsRemote, c.cloneAndZip = lsRemote, cloneAndZip
}

func (c *Consumer) Process(ctx context.Context, job models.SyncJob) error {
	return c.process(ctx, slog.New(slog.DiscardHandler), job)
}
