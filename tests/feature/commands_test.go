package feature_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func queryOf(t *testing.T, output, key string) string {
	t.Helper()
	line := strings.TrimSpace(output)
	u, err := url.Parse(line)
	if err != nil || u.Query().Get(key) == "" {
		t.Fatalf("no %s in %q", key, output)
	}

	return u.Query().Get(key)
}

func TestAdminBootstrapIssuesAFirstAdminInviteOnlyWhileThereIsNoAdmin(t *testing.T) {
	client := tests.New(t)

	res := client.Command("admin:bootstrap --email Root@Example.com").AssertSuccessful()
	token := queryOf(t, res.Stdout, "invite")
	client.AssertDatabaseHas("invitations", db.Values{"email": "root@example.com", "system_role": "admin", "token_hash": actions.HashToken(token), "invited_by_user_id": nil})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "admin.bootstrap_issued", "actor_user_id": nil})
	invitation, _ := db.SelectOne[models.Invitation](client.Context(), "select * from invitations")
	if remaining := time.Until(invitation.ExpiresAt); remaining > 25*time.Hour || remaining < 23*time.Hour {
		t.Fatalf("a bootstrap invitation should live a day, got %s", remaining)
	}

	// The invitation registers the first administrator.
	browser := client.NewBrowser()
	register(t, browser, newSoftKey(t), "root@example.com", token).AssertOK().AssertAuthenticated()
	client.AssertDatabaseHas("users", db.Values{"email": "root@example.com", "system_role": "admin", "status": "active"})

	// Now an administrator exists, so the command refuses.
	client.Command("admin:bootstrap --email other@example.com").AssertFailed().AssertErrorOutputContains("administrator already exists")
	client.AssertDatabaseCount("invitations", 1)
}

func TestAdminBootstrapSucceedsAgainWhenOnlySuspendedAdminsRemain(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.User.State(factories.Admin, factories.Suspended))

	client.Command("admin:bootstrap --email root@example.com").AssertSuccessful()
}

func TestAdminBootstrapNeedsAnEmailAndAFreshAddress(t *testing.T) {
	client := tests.New(t)
	client.Command("admin:bootstrap").AssertFailed().AssertErrorOutputContains("--email")
	client.Create(factories.User, func(u *models.User) { u.Email = "taken@example.com" })
	client.Command("admin:bootstrap --email taken@example.com").AssertFailed()
	client.AssertDatabaseCount("invitations", 0)
}

func TestOnlyTheNewestBootstrapLinkWorks(t *testing.T) {
	client := tests.New(t)
	first := queryOf(t, client.Command("admin:bootstrap --email root@example.com").AssertSuccessful().Stdout, "invite")
	second := queryOf(t, client.Command("admin:bootstrap --email root@example.com").AssertSuccessful().Stdout, "invite")

	registerChallenge(client, "root@example.com", first, "").AssertForbidden()
	registerChallenge(client, "root@example.com", second, "").AssertOK()
}

func TestAdminRecoverLetsALockedOutSoleAdminBackIn(t *testing.T) {
	client := tests.New(t)
	root := client.NewBrowser()
	oldKey := newSoftKey(t)
	token := queryOf(t, client.Command("admin:bootstrap --email root@example.com").AssertSuccessful().Stdout, "invite")
	register(t, root, oldKey, "root@example.com", token).AssertOK()

	res := client.Command("admin:recover --email root@example.com").AssertSuccessful()
	recoveryToken := queryOf(t, res.Stdout, "token")
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "passkey_recovery.issued", "actor_user_id": nil})

	newKey := newSoftKey(t)
	browser := client.NewBrowser()
	ch := browser.PostJSON("/passkeys/recover/challenge", map[string]any{"token": recoveryToken}).AssertOK()
	browser.PostJSON("/passkeys/recover/verify", newKey.create(t, ch.JSON[map[string]any]())).AssertOK().AssertAuthenticated()
	login(t, client.NewBrowser(), newKey).AssertOK()
	login(t, client.NewBrowser(), oldKey).AssertUnauthorized()
}

func TestAdminRecoverRefusesUnknownAndInactiveUsers(t *testing.T) {
	client := tests.New(t)
	suspended := client.Create(factories.User.State(factories.Suspended))

	client.Command("admin:recover --email nobody@example.com").AssertFailed()
	client.Command("admin:recover --email " + suspended.Email).AssertFailed()
	client.Command("admin:recover").AssertFailed().AssertErrorOutputContains("--email")
	client.AssertDatabaseCount("passkey_recovery_tokens", 0)
}
