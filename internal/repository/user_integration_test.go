//go:build integration

package repository_test

import (
	"errors"
	"testing"
	"time"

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

func TestDisableKeepsAnAdmin(t *testing.T) {
	db := testdb.Open(t, database.Open)
	if err := database.Migrate(t.Context(), db, nil); err != nil {
		t.Fatal(err)
	}
	first, second := models.User{Username: "acme-admin", IsAdmin: true}, models.User{Username: "acme-other-admin", IsAdmin: true}
	for _, u := range []*models.User{&first, &second} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	users := repository.NewUserRepository(db)
	at := time.Now()
	if err := users.Disable(second.ID, at); err != nil {
		t.Fatal(err)
	}
	if err := users.Disable(first.ID, at); !errors.Is(err, repository.ErrLastAdmin) {
		t.Errorf("disable the last admin: %v, want ErrLastAdmin", err)
	}
	// Disabling again keeps the first time and is no last admin case.
	if err := users.Disable(second.ID, at.Add(time.Hour)); err != nil {
		t.Errorf("disable a disabled admin again: %v", err)
	}
	if got, err := users.GetByID(second.ID); err != nil || got.DisabledAt == nil || !got.DisabledAt.Equal(at.Truncate(time.Microsecond)) {
		t.Errorf("disabled_at = %v, %v, want %v", got.DisabledAt, err, at)
	}
	if standing, err := users.Standing(second.ID); err != nil || !standing.Disabled || !standing.Admin {
		t.Errorf("standing = %+v, %v, want a disabled admin", standing, err)
	}
	if err := users.Enable(second.ID); err != nil {
		t.Fatal(err)
	}
	if err := users.Disable(first.ID, at); err != nil {
		t.Errorf("disable an admin while another is enabled again: %v", err)
	}
	for name, err := range map[string]error{
		"disable": users.Disable(uuid.New(), at),
		"enable":  users.Enable(uuid.New()),
	} {
		if !errors.Is(err, repository.ErrNotFound) {
			t.Errorf("%s an unknown user: %v, want ErrNotFound", name, err)
		}
	}
	if _, err := users.Standing(uuid.New()); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("standing of an unknown user: %v, want ErrNotFound", err)
	}
}
