//go:build integration

package database

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/testdb"
	"gorm.io/gorm"
)

// legacyAPIToken is api_tokens as it was before tokens were hashed.
type legacyAPIToken struct {
	models.Base
	UserID     uuid.UUID `gorm:"not null;index"`
	Name       string    `gorm:"not null"`
	Token      string    `gorm:"not null;uniqueIndex"`
	LastUsedAt *time.Time
}

func (legacyAPIToken) TableName() string { return "api_tokens" }

// testDB connects to an empty schema of its own, so a test can lay out a
// legacy table before the first migration.
func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	return testdb.Open(t, Open)
}

func TestMigrateCreatesAPITokens(t *testing.T) {
	db := testDB(t)
	for run := range 2 {
		if err := Migrate(t.Context(), db, nil); err != nil {
			t.Fatalf("run %d: %v", run+1, err)
		}
	}
	for _, column := range []string{"token_hash", "prefix", "last_four", "expires_at"} {
		if !db.Migrator().HasColumn("api_tokens", column) {
			t.Errorf("column %s missing", column)
		}
	}
	if db.Migrator().HasColumn("api_tokens", "token") {
		t.Error("plain token column exists")
	}
}

func TestMigrateHashesLegacyTokens(t *testing.T) {
	db := testDB(t)
	if err := db.AutoMigrate(&legacyAPIToken{}); err != nil {
		t.Fatal(err)
	}
	const plain = "odp_fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
	legacy := legacyAPIToken{UserID: uuid.New(), Name: "acme laptop", Token: plain}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}

	for run := range 2 {
		if err := Migrate(t.Context(), db, nil); err != nil {
			t.Fatalf("run %d: %v", run+1, err)
		}
	}

	if db.Migrator().HasColumn("api_tokens", "token") {
		t.Error("plain token column still exists")
	}
	if !db.Migrator().HasIndex(&models.APIToken{}, "TokenHash") {
		t.Error("token_hash has no index")
	}
	tok, err := repository.NewAPITokenRepository(db).GetByHash(apitoken.Hash(plain))
	if err != nil {
		t.Fatalf("legacy token not found by hash: %v", err)
	}
	if tok.ID != legacy.ID || tok.Prefix != "odp_fedc" || tok.LastFour != "3210" {
		t.Errorf("migrated token = %+v", tok)
	}

	owner := uuid.New()
	fresh := models.APIToken{UserID: &owner, Name: "acme ci", TokenHash: apitoken.Hash("odp_new"), Prefix: "odp_new", LastFour: "_new"}
	if err := db.Create(&fresh).Error; err != nil {
		t.Errorf("create after migration: %v", err)
	}
	dup := fresh
	dup.ID = uuid.Nil
	if err := db.Create(&dup).Error; err == nil {
		t.Error("a second token with the same hash was accepted")
	}
	assertNotNull(t, db, "token_hash", "prefix", "last_four")
}

func assertNotNull(t *testing.T, db *gorm.DB, columns ...string) {
	t.Helper()
	types, err := db.Migrator().ColumnTypes("api_tokens")
	if err != nil {
		t.Fatal(err)
	}
	for _, ct := range types {
		for _, name := range columns {
			if ct.Name() == name {
				if nullable, ok := ct.Nullable(); !ok || nullable {
					t.Errorf("%s is nullable", name)
				}
			}
		}
	}
}

// TestMigrateLetsServiceAccountsOwnTokens migrates a table from before
// service accounts, whose user_id was NOT NULL.
func TestMigrateLetsServiceAccountsOwnTokens(t *testing.T) {
	db := testDB(t)
	if err := db.AutoMigrate(&legacyAPIToken{}); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(t.Context(), db, nil); err != nil {
		t.Fatal(err)
	}

	accountID := uuid.New()
	owned := models.APIToken{ServiceAccountID: &accountID, Name: "acme ci", TokenHash: apitoken.Hash("odp_sat_a"), Prefix: "odp_sat_a", LastFour: "_sat"}
	if err := db.Create(&owned).Error; err != nil {
		t.Fatalf("token of a service account: %v", err)
	}
	userID := uuid.New()
	for name, tok := range map[string]models.APIToken{
		"no owner":   {TokenHash: apitoken.Hash("odp_none")},
		"two owners": {UserID: &userID, ServiceAccountID: &accountID, TokenHash: apitoken.Hash("odp_both")},
	} {
		tok.Name, tok.Prefix, tok.LastFour = "acme", "odp_", "x"
		if err := db.Create(&tok).Error; err == nil {
			t.Errorf("%s: stored, want the check to refuse it", name)
		}
	}
}
