package feature_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"

	"app/actions"
	"app/database/migrations"
	"app/models"
	"app/services"
)

// openFileDB opens an independent file-backed SQLite database with every migration applied.
// Unlike the per-test transaction RefreshDatabase uses, its connections truly run concurrently.
func openFileDB(t *testing.T) context.Context {
	t.Helper()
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
