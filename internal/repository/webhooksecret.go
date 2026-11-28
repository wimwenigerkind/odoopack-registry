package repository

import (
	"fmt"

	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/crypto"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"gorm.io/gorm"
)

// WebhookSecretRepository seals the webhook secret of a repository with the
// key of the integration tokens.
type WebhookSecretRepository struct {
	db     *gorm.DB
	cipher *crypto.Cipher
}

func NewWebhookSecretRepository(db *gorm.DB, cipher *crypto.Cipher) *WebhookSecretRepository {
	return &WebhookSecretRepository{db: db, cipher: cipher}
}

// WebhookSecretAAD binds a sealed secret to its repository, so a value copied
// into another row does not open.
func WebhookSecretAAD(repoID uuid.UUID) []byte {
	return []byte(repoID.String() + ":webhook_secret")
}

func (r *WebhookSecretRepository) Set(repoID uuid.UUID, plain string) error {
	if r.cipher == nil {
		return ErrNoCipher
	}
	sealed, err := r.cipher.SealString(plain, WebhookSecretAAD(repoID))
	if err != nil {
		return fmt.Errorf("seal webhook secret: %w", err)
	}
	return r.update(repoID, sealed)
}

func (r *WebhookSecretRepository) Clear(repoID uuid.UUID) error {
	return r.update(repoID, "")
}

func (r *WebhookSecretRepository) update(repoID uuid.UUID, value string) error {
	res := r.db.Model(&models.Repo{}).Where("id = ?", repoID).Update("webhook_secret", value)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// Open returns the plain secret of repo, or "" when it has none.
func (r *WebhookSecretRepository) Open(repo *models.Repo) (string, error) {
	if repo.WebhookSecret == "" {
		return "", nil
	}
	if r.cipher == nil {
		return "", ErrNoCipher
	}
	plain, err := r.cipher.OpenString(repo.WebhookSecret, WebhookSecretAAD(repo.ID))
	if err != nil {
		return "", fmt.Errorf("open webhook secret of repo %s: %w", repo.ID, err)
	}
	return plain, nil
}
