package repository

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"gorm.io/gorm"
)

type ServiceAccountRepository struct {
	db *gorm.DB
}

func NewServiceAccountRepository(db *gorm.DB) *ServiceAccountRepository {
	return &ServiceAccountRepository{db: db}
}

func (r *ServiceAccountRepository) Create(account *models.ServiceAccount) error {
	return r.db.Create(account).Error
}

func (r *ServiceAccountRepository) GetByName(name string) (*models.ServiceAccount, error) {
	var account models.ServiceAccount
	err := r.db.First(&account, "name = ?", name).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &account, nil
}

func (r *ServiceAccountRepository) GetByID(id uuid.UUID) (*models.ServiceAccount, error) {
	var account models.ServiceAccount
	err := r.db.First(&account, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &account, nil
}

// Suspend keeps the first time when the account is suspended already.
func (r *ServiceAccountRepository) Suspend(id uuid.UUID, at time.Time) error {
	return r.setSuspended(id, gorm.Expr("COALESCE(suspended_at, ?)", at))
}

func (r *ServiceAccountRepository) Resume(id uuid.UUID) error {
	return r.setSuspended(id, nil)
}

func (r *ServiceAccountRepository) setSuspended(id uuid.UUID, value any) error {
	res := r.db.Model(&models.ServiceAccount{}).Where("id = ?", id).Update("suspended_at", value)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// GroupServiceAccount is a service account as the page of a group lists it.
type GroupServiceAccount struct {
	models.ServiceAccount
	AddedAt time.Time `json:"added_at"`
}

func (r *ServiceAccountRepository) ListByGroup(groupID uuid.UUID) ([]GroupServiceAccount, error) {
	accounts := []GroupServiceAccount{}
	err := r.db.Table("service_accounts").
		Select("service_accounts.*, gsa.created_at AS added_at").
		Joins("JOIN group_service_accounts gsa ON gsa.service_account_id = service_accounts.id").
		Where("gsa.group_id = ?", groupID).
		Order("service_accounts.name").
		Scan(&accounts).Error
	return accounts, err
}

// ServiceAccountSummary is a service account as the admin pages show it.
type ServiceAccountSummary struct {
	models.ServiceAccount
	Groups     []models.Group `gorm:"-" json:"groups"`
	TokenCount int            `json:"token_count"`
	LastUsedAt *time.Time     `json:"last_used_at,omitempty"`
}

func (r *ServiceAccountRepository) ListSummaries() ([]ServiceAccountSummary, error) {
	return r.summaries(r.db)
}

func (r *ServiceAccountRepository) GetSummary(id uuid.UUID) (*ServiceAccountSummary, error) {
	summaries, err := r.summaries(r.db.Where("service_accounts.id = ?", id))
	if err != nil {
		return nil, err
	}
	if len(summaries) == 0 {
		return nil, ErrNotFound
	}
	return &summaries[0], nil
}

// summaries loads the accounts the scope selects with their tokens' totals,
// then the groups of all of them in one more query.
func (r *ServiceAccountRepository) summaries(scope *gorm.DB) ([]ServiceAccountSummary, error) {
	summaries := []ServiceAccountSummary{}
	err := scope.Table("service_accounts").
		Select("service_accounts.*, COUNT(t.id) FILTER (WHERE NOT starts_with(t.prefix, ?)) AS token_count, MAX(t.last_used_at) AS last_used_at", apitoken.WorkloadPrefix).
		Joins("LEFT JOIN api_tokens t ON t.service_account_id = service_accounts.id").
		Group("service_accounts.id").
		Order("service_accounts.name").
		Scan(&summaries).Error
	if err != nil || len(summaries) == 0 {
		return summaries, err
	}
	ids := make([]uuid.UUID, len(summaries))
	for i := range summaries {
		ids[i] = summaries[i].ID
	}
	var rows []struct {
		ServiceAccountID uuid.UUID
		models.Group
	}
	err = r.db.Table("group_service_accounts AS gsa").
		Select("gsa.service_account_id, groups.*").
		Joins("JOIN groups ON groups.id = gsa.group_id").
		Where("gsa.service_account_id IN ?", ids).
		Order("groups.name").
		Scan(&rows).Error
	byAccount := make(map[uuid.UUID][]models.Group)
	for _, row := range rows {
		byAccount[row.ServiceAccountID] = append(byAccount[row.ServiceAccountID], row.Group)
	}
	for i := range summaries {
		summaries[i].Groups = byAccount[summaries[i].ID]
		if summaries[i].Groups == nil {
			summaries[i].Groups = []models.Group{}
		}
	}
	return summaries, err
}

// Delete takes the account's tokens, group places and workload identity
// bindings with it, so that none outlives it.
func (r *ServiceAccountRepository) Delete(id uuid.UUID) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("service_account_id = ?", id).Delete(&models.APIToken{}).Error; err != nil {
			return err
		}
		if err := tx.Where("service_account_id = ?", id).Delete(&models.GroupServiceAccount{}).Error; err != nil {
			return err
		}
		if err := tx.Where("service_account_id = ?", id).Delete(&models.WorkloadIdentityBinding{}).Error; err != nil {
			return err
		}
		res := tx.Delete(&models.ServiceAccount{}, "id = ?", id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		return nil
	})
}
