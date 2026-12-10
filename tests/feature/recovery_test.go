package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestAnAdminIssuesAOneTimeRecoveryLinkThatReplacesTheOldPasskeys(t *testing.T) {
	client := tests.New(t)
	oldBrowser, oldKey := registeredUser(t, client, "ada@example.com")
	oldBrowser.Get("/projects").AssertOK()
	admin := newAdmin(t, client)
	ada, err := db.SelectOne[models.User](client.Context(), "select * from users where email = ?", "ada@example.com")
	if err != nil {
		t.Fatal(err)
	}

	res := client.ActingAs(&admin).PostJSON("/admin/users/"+itoa(ada.ID)+"/passkey-recovery", nil).AssertStatus(201)
	link := res.JSON[map[string]any]()
	url := link["url"].(string)
	token := url[strings.Index(url, "token=")+len("token="):]
	if !strings.Contains(link["guidance"].(string), url) {
		t.Fatalf("guidance should carry the link: %v", link["guidance"])
	}
	client.AssertDatabaseHas("passkey_recovery_tokens", db.Values{"token_hash": actions.HashToken(token)})
	client.AssertDatabaseMissing("passkey_recovery_tokens", db.Values{"token_hash": token})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "passkey_recovery.issued"})

	newKey := newSoftKey(t)
	browser := client.NewBrowser()
	browser.Get("/recover?token="+token).AssertOK().AssertInertia("Passkeys/Recover").AssertProp("valid", true)
	ch := browser.PostJSON("/passkeys/recover/challenge", map[string]any{"token": token}).AssertOK()
	response := newKey.create(t, ch.JSON[map[string]any]())
	browser.PostJSON("/passkeys/recover/verify", response).AssertOK().AssertAuthenticated()
	browser.Get("/projects").AssertOK()
	// Prior sessions on other/stolen devices must be invalidated immediately after recovery.
	oldBrowser.Get("/projects").AssertRedirect("/login")

	client.AssertDatabaseCount("passkeys", 1)
	login(t, client.NewBrowser(), newKey).AssertOK()
	login(t, client.NewBrowser(), oldKey).AssertUnauthorized()
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "passkey_recovery.completed"})

	// The link is single use.
	client.NewBrowser().PostJSON("/passkeys/recover/challenge", map[string]any{"token": token}).AssertForbidden()
	client.NewBrowser().Get("/recover?token="+token).AssertInertia("Passkeys/Recover").AssertProp("valid", false)
}

func TestARecoveryLinkExpiresAfterThirtyMinutes(t *testing.T) {
	client := tests.New(t)
	registeredUser(t, client, "ada@example.com")
	ada, _ := db.SelectOne[models.User](client.Context(), "select * from users where email = ?", "ada@example.com")
	issued, err := actions.IssueRecovery(client.Context(), nil, ada)
	if err != nil {
		t.Fatal(err)
	}
	if got := time.Until(issued.ExpiresAt); got > 30*time.Minute || got < 29*time.Minute {
		t.Fatalf("expires in %s", got)
	}

	exec(t, client, "update passkey_recovery_tokens set expires_at = ?", time.Now().UTC().Add(-time.Second))
	client.PostJSON("/passkeys/recover/challenge", map[string]any{"token": issued.Token}).AssertForbidden()
}

func TestAnExpiredRecoveryLinkCannotBeCompletedAfterTheChallengeStarted(t *testing.T) {
	client := tests.New(t)
	registeredUser(t, client, "ada@example.com")
	ada, _ := db.SelectOne[models.User](client.Context(), "select * from users where email = ?", "ada@example.com")
	issued, _ := actions.IssueRecovery(client.Context(), nil, ada)
	ch := client.PostJSON("/passkeys/recover/challenge", map[string]any{"token": issued.Token}).AssertOK()

	exec(t, client, "update passkey_recovery_tokens set expires_at = ?", time.Now().UTC().Add(-time.Second))
	client.PostJSON("/passkeys/recover/verify", newSoftKey(t).create(t, ch.JSON[map[string]any]())).AssertConflict().AssertGuest()
	client.AssertDatabaseCount("passkeys", 1)
}

func TestIssuingANewRecoveryLinkRevokesTheOldOne(t *testing.T) {
	client := tests.New(t)
	registeredUser(t, client, "ada@example.com")
	ada, _ := db.SelectOne[models.User](client.Context(), "select * from users where email = ?", "ada@example.com")
	first, _ := actions.IssueRecovery(client.Context(), nil, ada)
	second, _ := actions.IssueRecovery(client.Context(), nil, ada)

	client.PostJSON("/passkeys/recover/challenge", map[string]any{"token": first.Token}).AssertForbidden()
	client.PostJSON("/passkeys/recover/challenge", map[string]any{"token": second.Token}).AssertOK()
}

func TestRecoveryIsOnlyForActiveUsers(t *testing.T) {
	client := tests.New(t)
	admin := newAdmin(t, client)
	suspended := client.Create(factories.User.State(factories.Suspended))

	client.ActingAs(&admin).PostJSON("/admin/users/"+itoa(suspended.ID)+"/passkey-recovery", nil).AssertUnprocessable()
}
