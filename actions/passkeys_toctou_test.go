package actions

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/go-webauthn/webauthn/webauthn"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"

	"app/database/migrations"
	"app/models"
)

func openActionTestDB(t *testing.T) context.Context {
	t.Helper()
	conn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "actions.sqlite"), MaxConnections: 4}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ctx := conn.Context(context.Background())
	if _, err := (db.Migrator{DB: conn, Migrations: migrations.All}).Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	return ctx
}

func TestRecordPasskeyUseRejectsDeletedSyncedPasskey(t *testing.T) {
	ctx := openActionTestDB(t)
	user := models.User{Name: "Ada", Email: "ada@example.com", SystemRole: models.RoleMember, Status: models.StatusActive}
	if err := model.Create(ctx, &user); err != nil {
		t.Fatal(err)
	}

	cred := &webauthn.Credential{ID: []byte("synced-cred-id")}
	pk, err := storePasskey(ctx, user.ID, cred, "Synced")
	if err != nil {
		t.Fatal(err)
	}

	// Simulate DeletePasskey or FinishRecovery removing the synced passkey after validation passed.
	if _, err := db.Exec(ctx, "delete from passkeys where id = ?", pk.ID); err != nil {
		t.Fatal(err)
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		return recordPasskeyUse(ctx, cred, 0, 0)
	})
	if !errors.Is(err, errPasskeyGone) {
		t.Fatalf("recordPasskeyUse on deleted synced passkey = %v, want %v", err, errPasskeyGone)
	}
}

func TestLockActiveUserRejectsSuspendedUser(t *testing.T) {
	ctx := openActionTestDB(t)
	admin := models.User{Name: "Admin", Email: "admin@example.com", SystemRole: models.RoleAdmin, Status: models.StatusActive}
	if err := model.Create(ctx, &admin); err != nil {
		t.Fatal(err)
	}
	member := models.User{Name: "Ada", Email: "ada@example.com", SystemRole: models.RoleMember, Status: models.StatusActive}
	if err := model.Create(ctx, &member); err != nil {
		t.Fatal(err)
	}

	suspended := models.StatusSuspended
	if _, err := UpdateUser(ctx, &admin, member, UserChange{Status: &suspended}); err != nil {
		t.Fatal(err)
	}

	err := db.Transaction(ctx, func(ctx context.Context) error {
		_, err := lockActiveUser(ctx, member.ID)

		return err
	})
	if !errors.Is(err, errUserInactive) {
		t.Fatalf("lockActiveUser on suspended user = %v, want %v", err, errUserInactive)
	}
}
