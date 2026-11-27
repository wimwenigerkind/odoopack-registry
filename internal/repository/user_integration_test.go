//go:build integration

package repository_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/wimwenigerkind/odoopack-registry/internal/database"
	"github.com/wimwenigerkind/odoopack-registry/internal/models"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/testdb"
)

func TestIsAdmin(t *testing.T) {
	db := testdb.Open(t, database.Open)
	if err := database.Migrate(t.Context(), db, nil); err != nil {
		t.Fatal(err)
	}
	admin, member := models.User{Username: "acme-admin", IsAdmin: true}, models.User{Username: "acme-member"}
	for _, u := range []*models.User{&admin, &member} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	users := repository.NewUserRepository(db)
	for _, tc := range []struct {
		name string
		id   uuid.UUID
		want bool
		err  error
	}{
		{"admin", admin.ID, true, nil},
		{"member", member.ID, false, nil},
		{"unknown", uuid.New(), false, repository.ErrNotFound},
	} {
		got, err := users.IsAdmin(tc.id)
		if got != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("%s: %v, %v", tc.name, got, err)
		}
	}
}
