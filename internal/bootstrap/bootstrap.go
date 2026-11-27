package bootstrap

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/crypto"
	"github.com/wimwenigerkind/odoopack-registry/internal/storage"
)

func Fatal(msg string, err error) {
	slog.Error(msg, "err", err)
	os.Exit(1)
}

func Storage(cfg config.Storage) (storage.Storage, error) {
	switch cfg.Driver {
	case "local":
		return storage.NewLocalStorage(cfg.Local.Root)
	case "s3":
		return storage.NewS3Storage(storage.S3Config{
			Endpoint:        cfg.S3.Endpoint,
			Region:          cfg.S3.Region,
			Bucket:          cfg.S3.Bucket,
			AccessKeyID:     cfg.S3.AccessKeyID,
			SecretAccessKey: cfg.S3.SecretAccessKey,
			UseSSL:          cfg.S3.UseSSL,
			UsePathStyle:    cfg.S3.UsePathStyle,
			Prefix:          cfg.S3.Prefix,
			PresignTTL:      cfg.S3.PresignTTL,
		})
	default:
		return nil, fmt.Errorf("unsupported storage driver %q", cfg.Driver)
	}
}

// sessionStore reads session.store and refuses the memory store outside
// dev_mode: it loses every session on a restart, and with more than one
// replica neither sessions nor login states reach the pod that needs them.
func sessionStore(cfg *config.Config) (string, error) {
	kind := cfg.Session.Store
	if kind == "memory" && !cfg.DevMode {
		return "", fmt.Errorf("session.store %q is for local development only: use %q, or set dev_mode to true", kind, "redis")
	}
	return kind, nil
}

func SessionStore(cfg *config.Config) (auth.SessionStore, error) {
	kind, err := sessionStore(cfg)
	if err != nil {
		return nil, err
	}
	switch kind {
	case "memory":
		return auth.NewMemorySessionStore(), nil
	case "redis":
		return auth.NewRedisSessionStore(cfg.Redis.URL)
	default:
		return nil, fmt.Errorf("unsupported session store %q", kind)
	}
}

func StateStore(cfg *config.Config) (auth.StateStore, error) {
	kind, err := sessionStore(cfg)
	if err != nil {
		return nil, err
	}
	switch kind {
	case "memory":
		return auth.NewMemoryStateStore(), nil
	case "redis":
		return auth.NewRedisStateStore(cfg.Redis.URL)
	default:
		return nil, fmt.Errorf("unsupported session store %q", kind)
	}
}

// IntegrationCipher builds the cipher for integration tokens from
// integrations.encryption_key. The key is required as soon as a provider
// allows git integration; without one it is optional and the cipher is nil.
// A key that is set but invalid is always an error.
func IntegrationCipher(cfg *config.Config) (*crypto.Cipher, error) {
	encoded := cfg.Integrations.EncryptionKey
	if encoded == "" {
		if auth.GitIntegrationConfigured(cfg.Auth.Providers) {
			return nil, fmt.Errorf("integrations.encryption_key is required when a provider allows git integration")
		}
		return nil, nil
	}
	key, err := crypto.ParseKey(encoded)
	if err != nil {
		return nil, fmt.Errorf("integrations.encryption_key: %w", err)
	}
	return crypto.NewCipher(key)
}
