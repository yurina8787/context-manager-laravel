package feature_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"

	"app/actions"
	"app/database/migrations"
	"app/models"
	"app/services"
)

// openFileDB opens an independent database with every migration applied so concurrent connections
// commit for real (unlike laraveltest.RefreshDatabase's per-test rollback transaction).
// When DATABASE_URL points at PostgreSQL (as in CI's go-postgres job), it creates and drops an
// isolated temporary database so row locks and foreign-key locks are exercised on PostgreSQL too.
func openFileDB(t *testing.T) context.Context {
	t.Helper()
	rawURL := os.Getenv("DATABASE_URL")
	if strings.HasPrefix(rawURL, "postgres://") || strings.HasPrefix(rawURL, "postgresql://") {
		return openTempPostgresDB(t, rawURL)
	}

	conn, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "race.sqlite"), MaxConnections: 16}, sqlite.Driver)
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

func openTempPostgresDB(t *testing.T, baseURL string) context.Context {
	t.Helper()
	parsed, err := url.Parse(baseURL)
	if err != nil {
		t.Fatal(err)
	}

	var suffix [6]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatal(err)
	}
	dbName := "race_test_" + hex.EncodeToString(suffix[:])

	adminConn, err := db.Open(db.Config{URL: baseURL, MaxConnections: 2}, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	adminCtx := adminConn.Context(context.Background())
	if _, err := db.Exec(adminCtx, "create database "+dbName); err != nil {
		_ = adminConn.Close()
		t.Fatal(err)
	}

	tempURL := *parsed
	tempURL.Path = "/" + dbName
	conn, err := db.Open(db.Config{URL: tempURL.String(), MaxConnections: 16}, postgres.Driver)
	if err != nil {
		_, _ = db.Exec(adminCtx, "drop database if exists "+dbName+" with (force)")
		_ = adminConn.Close()
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = conn.Close()
		_, _ = db.Exec(adminCtx, "drop database if exists "+dbName+" with (force)")
		_ = adminConn.Close()
	})

	ctx := conn.Context(context.Background())
	if _, err := (db.Migrator{DB: conn, Migrations: migrations.All}).Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	return ctx
}

func isPostgresTestEnv() bool {
	rawURL := os.Getenv("DATABASE_URL")

	return strings.HasPrefix(rawURL, "postgres://") || strings.HasPrefix(rawURL, "postgresql://")
}

func createUser(ctx context.Context, t *testing.T, email string, admin bool) models.User {
	t.Helper()
	user := models.User{Name: email, Email: email, SystemRole: models.RoleMember, Status: models.StatusActive}
	if admin {
		user.SystemRole = models.RoleAdmin
	}
	if err := model.Create(ctx, &user); err != nil {
		t.Fatal(err)
	}

	return user
}

func TestOnlyOneOfSixteenConcurrentCallsConsumesAnInvitation(t *testing.T) {
	ctx := openFileDB(t)
	admin := createUser(ctx, t, "admin@example.com", true)
	issued, err := actions.IssueInvitation(ctx, &admin, actions.InviteInput{Email: "ada@example.com", SystemRole: models.RoleMember})
	if err != nil {
		t.Fatal(err)
	}
	users := make([]models.User, 16)
	for i := range users {
		users[i] = createUser(ctx, t, "user"+itoa(int64(i))+"@example.com", false)
	}

	var won, lost atomic.Int32
	var wg sync.WaitGroup
	for _, user := range users {
		wg.Go(func() {
			switch err := actions.ConsumeInvitation(ctx, issued.Invitation.ID, user.ID); {
			case err == nil:
				won.Add(1)
			case errors.Is(err, actions.ErrInviteUnavailable):
				lost.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
	wg.Wait()

	if won.Load() != 1 || lost.Load() != 15 {
		t.Fatalf("won=%d lost=%d, want 1 and 15", won.Load(), lost.Load())
	}
}

func TestOnlyOneOfSixteenConcurrentReplaysOfALoginResponseSucceeds(t *testing.T) {
	ctx := openFileDB(t)
	wa := services.New(config.NewEnv(map[string]string{"APP_ENV": "testing"}), nil).WebAuthn
	admin := createUser(ctx, t, "admin@example.com", true)
	issued, err := actions.IssueInvitation(ctx, &admin, actions.InviteInput{Email: "ada@example.com", SystemRole: models.RoleMember})
	if err != nil {
		t.Fatal(err)
	}

	key := newSoftKey(t)
	key.alwaysZero = true // a synced passkey: its counter never moves, so only the challenge protects it
	creation, err := actions.BeginRegistration(ctx, wa, actions.Source{}, actions.RegistrationInput{Name: "Ada", Email: "ada@example.com", InviteToken: issued.Token})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actions.FinishRegistration(ctx, wa, actions.Source{}, mustJSON(t, key.create(t, toMap(t, creation)))); err != nil {
		t.Fatal(err)
	}

	assertion, err := actions.BeginLogin(ctx, wa)
	if err != nil {
		t.Fatal(err)
	}
	body := mustJSON(t, key.get(t, toMap(t, assertion)))

	var won, replayed atomic.Int32
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			switch _, err := actions.FinishLogin(ctx, wa, actions.Source{}, body); {
			case err == nil:
				won.Add(1)
			case errors.Is(err, actions.ErrChallengeUnavailable):
				replayed.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
	wg.Wait()

	if won.Load() != 1 || replayed.Load() != 15 {
		t.Fatalf("won=%d replayed=%d, want 1 and 15", won.Load(), replayed.Load())
	}
}

func TestConcurrentLastAdminDemotionLeavesAtLeastOneActiveAdmin(t *testing.T) {
	ctx := openFileDB(t)
	a := createUser(ctx, t, "admin-a@example.com", true)
	b := createUser(ctx, t, "admin-b@example.com", true)

	var succeeded atomic.Int32
	var wg sync.WaitGroup
	memberRole := models.RoleMember
	wg.Go(func() {
		if _, err := actions.UpdateUser(ctx, &a, b, actions.UserChange{SystemRole: &memberRole}); err == nil {
			succeeded.Add(1)
		}
	})
	wg.Go(func() {
		if _, err := actions.UpdateUser(ctx, &b, a, actions.UserChange{SystemRole: &memberRole}); err == nil {
			succeeded.Add(1)
		}
	})
	wg.Wait()

	if succeeded.Load() != 1 {
		t.Fatalf("succeeded=%d, want exactly 1 demotion", succeeded.Load())
	}
	remaining, err := model.Query[models.User]().
		Where("system_role", "=", models.RoleAdmin).
		Where("status", "=", models.StatusActive).
		WhereNull("suspended_at").
		Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if remaining != 1 {
		t.Fatalf("remaining active admins=%d, want 1", remaining)
	}
}

func TestConcurrentLastProjectOwnerRemovalLeavesAtLeastOneOwner(t *testing.T) {
	ctx := openFileDB(t)
	a := createUser(ctx, t, "owner-a@example.com", false)
	b := createUser(ctx, t, "owner-b@example.com", false)

	project, err := actions.CreateProject(ctx, &a, actions.ProjectInput{Name: "Race Atlas", AccentColor: "#2563eb"})
	if err != nil {
		t.Fatal(err)
	}
	memberB, err := actions.AddProjectMember(ctx, &a, &project, actions.MemberInput{Email: b.Email, Role: models.ProjectOwner})
	if err != nil {
		t.Fatal(err)
	}
	memberA, err := model.Query[models.ProjectMember]().Where("project_id", "=", project.ID).Where("user_id", "=", a.ID).First(ctx)
	if err != nil {
		t.Fatal(err)
	}

	var succeeded atomic.Int32
	var wg sync.WaitGroup
	wg.Go(func() {
		if err := actions.RemoveProjectMember(ctx, &a, &project, &memberB); err == nil {
			succeeded.Add(1)
		}
	})
	wg.Go(func() {
		if err := actions.RemoveProjectMember(ctx, &b, &project, &memberA); err == nil {
			succeeded.Add(1)
		}
	})
	wg.Wait()

	if succeeded.Load() != 1 {
		t.Fatalf("succeeded=%d, want exactly 1 owner removal", succeeded.Load())
	}
	remaining, err := model.Query[models.ProjectMember]().
		Where("project_id", "=", project.ID).
		Where("role", "=", models.ProjectOwner).
		Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if remaining != 1 {
		t.Fatalf("remaining project owners=%d, want 1", remaining)
	}
}

func registerSoftKeyUser(ctx context.Context, t *testing.T, wa services.Services, admin *models.User, email string, alwaysZero bool) (models.User, *softKey) {
	t.Helper()
	issued, err := actions.IssueInvitation(ctx, admin, actions.InviteInput{Email: email, SystemRole: models.RoleMember})
	if err != nil {
		t.Fatal(err)
	}
	key := newSoftKey(t)
	key.alwaysZero = alwaysZero
	creation, err := actions.BeginRegistration(ctx, wa.WebAuthn, actions.Source{}, actions.RegistrationInput{
		Name: email, Email: email, InviteToken: issued.Token,
	})
	if err != nil {
		t.Fatal(err)
	}
	reg, err := actions.FinishRegistration(ctx, wa.WebAuthn, actions.Source{}, mustJSON(t, key.create(t, toMap(t, creation))))
	if err != nil {
		t.Fatal(err)
	}

	return reg.User, key
}

func TestFinishAddPasskeyRejectsStaleSessionAfterRecovery(t *testing.T) {
	ctx := openFileDB(t)
	svc := services.New(config.NewEnv(map[string]string{"APP_ENV": "testing"}), nil)
	admin := createUser(ctx, t, "admin@example.com", true)
	staleUser, _ := registerSoftKeyUser(ctx, t, svc, &admin, "ada@example.com", true)

	// Old session starts adding a new passkey before recovery rotates users.password.
	addOpts, err := actions.BeginAddPasskey(ctx, svc.WebAuthn, staleUser, "Stolen device")
	if err != nil {
		t.Fatal(err)
	}
	stolenKey := newSoftKey(t)
	addBody := mustJSON(t, stolenKey.create(t, toMap(t, addOpts)))

	// Admin issues recovery and the rightful owner replaces all passkeys.
	issued, err := actions.IssueRecovery(ctx, &admin, staleUser)
	if err != nil {
		t.Fatal(err)
	}
	recovOpts, err := actions.BeginRecovery(ctx, svc.WebAuthn, actions.Source{}, issued.Token)
	if err != nil {
		t.Fatal(err)
	}
	recovKey := newSoftKey(t)
	if _, err := actions.FinishRecovery(ctx, svc.WebAuthn, actions.Source{}, mustJSON(t, recovKey.create(t, toMap(t, recovOpts)))); err != nil {
		t.Fatal(err)
	}

	// The in-flight FinishAddPasskey from the pre-recovery session must be rejected.
	if _, err := actions.FinishAddPasskey(ctx, svc.WebAuthn, actions.Source{}, staleUser, addBody); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("FinishAddPasskey after recovery = %v, want %v", err, auth.ErrUnauthenticated)
	}
	count, err := model.Query[models.Passkey]().Where("user_id", "=", staleUser.ID).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("passkey count after recovery = %d, want 1", count)
	}
}

func TestFinishAddPasskeyRejectsStaleSessionAfterSuspension(t *testing.T) {
	ctx := openFileDB(t)
	svc := services.New(config.NewEnv(map[string]string{"APP_ENV": "testing"}), nil)
	admin := createUser(ctx, t, "admin@example.com", true)
	staleUser, _ := registerSoftKeyUser(ctx, t, svc, &admin, "ada@example.com", true)

	addOpts, err := actions.BeginAddPasskey(ctx, svc.WebAuthn, staleUser, "Second device")
	if err != nil {
		t.Fatal(err)
	}
	secondKey := newSoftKey(t)
	addBody := mustJSON(t, secondKey.create(t, toMap(t, addOpts)))

	suspended := models.StatusSuspended
	if _, err := actions.UpdateUser(ctx, &admin, staleUser, actions.UserChange{Status: &suspended}); err != nil {
		t.Fatal(err)
	}

	if _, err := actions.FinishAddPasskey(ctx, svc.WebAuthn, actions.Source{}, staleUser, addBody); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("FinishAddPasskey after suspension = %v, want %v", err, auth.ErrUnauthenticated)
	}
	count, err := model.Query[models.Passkey]().Where("user_id", "=", staleUser.ID).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("passkey count after suspension = %d, want 1", count)
	}
}

func TestFinishRecoveryRejectsUserSuspendedAfterChallenge(t *testing.T) {
	ctx := openFileDB(t)
	svc := services.New(config.NewEnv(map[string]string{"APP_ENV": "testing"}), nil)
	admin := createUser(ctx, t, "admin@example.com", true)
	user, _ := registerSoftKeyUser(ctx, t, svc, &admin, "ada@example.com", false)

	issued, err := actions.IssueRecovery(ctx, &admin, user)
	if err != nil {
		t.Fatal(err)
	}
	recovOpts, err := actions.BeginRecovery(ctx, svc.WebAuthn, actions.Source{}, issued.Token)
	if err != nil {
		t.Fatal(err)
	}
	recovBody := mustJSON(t, newSoftKey(t).create(t, toMap(t, recovOpts)))

	suspended := models.StatusSuspended
	if _, err := actions.UpdateUser(ctx, &admin, user, actions.UserChange{Status: &suspended}); err != nil {
		t.Fatal(err)
	}

	if _, err := actions.FinishRecovery(ctx, svc.WebAuthn, actions.Source{}, recovBody); !errors.Is(err, actions.ErrRecoveryUnavailable) {
		t.Fatalf("FinishRecovery after suspension = %v, want %v", err, actions.ErrRecoveryUnavailable)
	}
}

func TestConcurrentSyncedPasskeyLoginAndDeleteAndSuspendStayConsistent(t *testing.T) {
	ctx := openFileDB(t)
	svc := services.New(config.NewEnv(map[string]string{"APP_ENV": "testing"}), nil)
	admin := createUser(ctx, t, "admin@example.com", true)
	user, syncKey := registerSoftKeyUser(ctx, t, svc, &admin, "ada@example.com", true)

	// Add a second passkey so DeletePasskey can remove the first synced passkey.
	addOpts, err := actions.BeginAddPasskey(ctx, svc.WebAuthn, user, "Backup")
	if err != nil {
		t.Fatal(err)
	}
	backupKey := newSoftKey(t)
	if _, err := actions.FinishAddPasskey(ctx, svc.WebAuthn, actions.Source{}, user, mustJSON(t, backupKey.create(t, toMap(t, addOpts)))); err != nil {
		t.Fatal(err)
	}

	syncPasskey, err := model.Query[models.Passkey]().Where("user_id", "=", user.ID).OrderBy("id").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assertion, err := actions.BeginLogin(ctx, svc.WebAuthn)
	if err != nil {
		t.Fatal(err)
	}
	loginBody := mustJSON(t, syncKey.get(t, toMap(t, assertion)))

	var wg sync.WaitGroup
	wg.Go(func() {
		if _, err := actions.FinishLogin(ctx, svc.WebAuthn, actions.Source{}, loginBody); err != nil && !errors.Is(err, actions.ErrSignInFailed) {
			t.Errorf("unexpected FinishLogin error: %v", err)
		}
	})
	wg.Go(func() {
		if err := actions.DeletePasskey(ctx, user, &syncPasskey); err != nil {
			t.Errorf("unexpected DeletePasskey error: %v", err)
		}
	})
	wg.Wait()

	// After deletion completes, a fresh login attempt with the deleted synced passkey must fail.
	assertion2, err := actions.BeginLogin(ctx, svc.WebAuthn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actions.FinishLogin(ctx, svc.WebAuthn, actions.Source{}, mustJSON(t, syncKey.get(t, toMap(t, assertion2)))); !errors.Is(err, actions.ErrSignInFailed) {
		t.Fatalf("login with deleted synced passkey = %v, want %v", err, actions.ErrSignInFailed)
	}

	// Concurrent login and suspension must leave the user suspended without unexpected errors.
	backupAssertion, err := actions.BeginLogin(ctx, svc.WebAuthn)
	if err != nil {
		t.Fatal(err)
	}
	backupBody := mustJSON(t, backupKey.get(t, toMap(t, backupAssertion)))
	suspended := models.StatusSuspended
	wg.Go(func() {
		if _, err := actions.FinishLogin(ctx, svc.WebAuthn, actions.Source{}, backupBody); err != nil && !errors.Is(err, actions.ErrSignInFailed) {
			t.Errorf("unexpected FinishLogin error during suspension: %v", err)
		}
	})
	wg.Go(func() {
		if _, err := actions.UpdateUser(ctx, &admin, user, actions.UserChange{Status: &suspended}); err != nil {
			t.Errorf("unexpected UpdateUser error: %v", err)
		}
	})
	wg.Wait()
}

func TestDeletePasskeyRejectsSuspendedUser(t *testing.T) {
	ctx := openFileDB(t)
	svc := services.New(config.NewEnv(map[string]string{"APP_ENV": "testing"}), nil)
	admin := createUser(ctx, t, "admin@example.com", true)
	staleUser, _ := registerSoftKeyUser(ctx, t, svc, &admin, "ada@example.com", false)

	addOpts, err := actions.BeginAddPasskey(ctx, svc.WebAuthn, staleUser, "Backup")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actions.FinishAddPasskey(ctx, svc.WebAuthn, actions.Source{}, staleUser, mustJSON(t, newSoftKey(t).create(t, toMap(t, addOpts)))); err != nil {
		t.Fatal(err)
	}
	passkey, err := model.Query[models.Passkey]().Where("user_id", "=", staleUser.ID).OrderBy("id").First(ctx)
	if err != nil {
		t.Fatal(err)
	}

	suspended := models.StatusSuspended
	if _, err := actions.UpdateUser(ctx, &admin, staleUser, actions.UserChange{Status: &suspended}); err != nil {
		t.Fatal(err)
	}

	if err := actions.DeletePasskey(ctx, staleUser, &passkey); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("DeletePasskey after suspension = %v, want %v", err, auth.ErrUnauthenticated)
	}
	count, err := model.Query[models.Passkey]().Where("user_id", "=", staleUser.ID).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("passkey count after rejected delete = %d, want 2", count)
	}
}

func TestDeletePasskeyConcurrentWithLoginAndRecoveryDoesNotDeadlock(t *testing.T) {
	ctx := openFileDB(t)
	svc := services.New(config.NewEnv(map[string]string{"APP_ENV": "testing"}), nil)
	admin := createUser(ctx, t, "admin@example.com", true)

	if isPostgresTestEnv() {
		// Widen the window between passkeys deletion and the audit_logs FK insert on users so
		// any inverted lock order triggers PostgreSQL deadlock detection (SQLSTATE 40P01).
		if _, err := db.Exec(ctx, `
			create or replace function delay_passkey_delete() returns trigger language plpgsql as $$
			begin
				perform pg_sleep(0.15);
				return old;
			end;
			$$
		`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, `
			create trigger trg_delay_passkey_delete
			before delete on passkeys
			for each row execute function delay_passkey_delete()
		`); err != nil {
			t.Fatal(err)
		}
	}

	// Case 1: DeletePasskey concurrent with FinishLogin on a hardware-counter passkey.
	user1, loginKey := registerSoftKeyUser(ctx, t, svc, &admin, "ada1@example.com", false)
	addOpts1, err := actions.BeginAddPasskey(ctx, svc.WebAuthn, user1, "To delete")
	if err != nil {
		t.Fatal(err)
	}
	pkToDelete1, err := actions.FinishAddPasskey(ctx, svc.WebAuthn, actions.Source{}, user1, mustJSON(t, newSoftKey(t).create(t, toMap(t, addOpts1))))
	if err != nil {
		t.Fatal(err)
	}
	assertion1, err := actions.BeginLogin(ctx, svc.WebAuthn)
	if err != nil {
		t.Fatal(err)
	}
	loginBody1 := mustJSON(t, loginKey.get(t, toMap(t, assertion1)))

	var wg sync.WaitGroup
	wg.Go(func() {
		if err := actions.DeletePasskey(ctx, user1, &pkToDelete1); err != nil {
			t.Errorf("DeletePasskey with concurrent FinishLogin failed: %v", err)
		}
	})
	wg.Go(func() {
		if _, err := actions.FinishLogin(ctx, svc.WebAuthn, actions.Source{}, loginBody1); err != nil {
			t.Errorf("FinishLogin with concurrent DeletePasskey failed: %v", err)
		}
	})
	wg.Wait()

	// Case 2: DeletePasskey concurrent with FinishRecovery.
	user2, _ := registerSoftKeyUser(ctx, t, svc, &admin, "ada2@example.com", false)
	addOpts2, err := actions.BeginAddPasskey(ctx, svc.WebAuthn, user2, "To delete")
	if err != nil {
		t.Fatal(err)
	}
	pkToDelete2, err := actions.FinishAddPasskey(ctx, svc.WebAuthn, actions.Source{}, user2, mustJSON(t, newSoftKey(t).create(t, toMap(t, addOpts2))))
	if err != nil {
		t.Fatal(err)
	}
	issued, err := actions.IssueRecovery(ctx, &admin, user2)
	if err != nil {
		t.Fatal(err)
	}
	recovOpts, err := actions.BeginRecovery(ctx, svc.WebAuthn, actions.Source{}, issued.Token)
	if err != nil {
		t.Fatal(err)
	}
	recovBody := mustJSON(t, newSoftKey(t).create(t, toMap(t, recovOpts)))

	wg.Go(func() {
		if err := actions.DeletePasskey(ctx, user2, &pkToDelete2); err != nil && !errors.Is(err, auth.ErrUnauthenticated) {
			t.Errorf("DeletePasskey with concurrent FinishRecovery failed: %v", err)
		}
	})
	wg.Go(func() {
		if _, err := actions.FinishRecovery(ctx, svc.WebAuthn, actions.Source{}, recovBody); err != nil {
			t.Errorf("FinishRecovery with concurrent DeletePasskey failed: %v", err)
		}
	})
	wg.Wait()
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}

	return raw
}

func toMap(t *testing.T, v any) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(mustJSON(t, v), &out); err != nil {
		t.Fatal(err)
	}

	return out
}
