package feature_test

import (
	"testing"

	"go.laravel.com/db"

	"app/tests"
)

func TestAUserCanAddAndNameASecondPasskeyAndSignInWithIt(t *testing.T) {
	client := tests.New(t)
	browser, _ := registeredUser(t, client, "ada@example.com")
	second := newSoftKey(t)

	ch := browser.PostJSON("/settings/passkeys/challenge", map[string]any{"name": "iPhone"}).AssertOK()
	browser.PostJSON("/settings/passkeys", second.create(t, ch.JSON[map[string]any]())).AssertOK()

	client.AssertDatabaseCount("passkeys", 2)
	client.AssertDatabaseHas("passkeys", db.Values{"name": "iPhone"})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "passkey.added"})
	browser.Get("/settings/passkeys").AssertOK().AssertInertia("Settings/Passkeys")
	login(t, client.NewBrowser(), second).AssertOK().AssertAuthenticated()
}

func TestAddingAPasskeyNeedsAName(t *testing.T) {
	client := tests.New(t)
	browser, _ := registeredUser(t, client, "ada@example.com")

	browser.PostJSON("/settings/passkeys/challenge", map[string]any{"name": ""}).AssertUnprocessable()
}

func TestAPasskeyCannotBeAddedWithSomeoneElsesChallenge(t *testing.T) {
	client := tests.New(t)
	ada, _ := registeredUser(t, client, "ada@example.com")
	bob, _ := registeredUser(t, client, "bob@example.com")

	ch := ada.PostJSON("/settings/passkeys/challenge", map[string]any{"name": "Evil"}).AssertOK()
	bob.PostJSON("/settings/passkeys", newSoftKey(t).create(t, ch.JSON[map[string]any]())).AssertBadRequest()
	client.AssertDatabaseCount("passkeys", 2)
}

func TestTheLastPasskeyCannotBeDeleted(t *testing.T) {
	client := tests.New(t)
	browser, _ := registeredUser(t, client, "ada@example.com")
	id := count(t, client, "select id from passkeys")

	browser.DeleteJSON("/settings/passkeys/" + itoa(id)).AssertUnprocessable()
	client.AssertDatabaseCount("passkeys", 1)
}

func TestAPasskeyCanBeDeletedWhenAnotherRemains(t *testing.T) {
	client := tests.New(t)
	browser, _ := registeredUser(t, client, "ada@example.com")
	ch := browser.PostJSON("/settings/passkeys/challenge", map[string]any{"name": "iPhone"}).AssertOK()
	browser.PostJSON("/settings/passkeys", newSoftKey(t).create(t, ch.JSON[map[string]any]())).AssertOK()
	id := count(t, client, "select min(id) from passkeys")

	browser.DeleteJSON("/settings/passkeys/" + itoa(id))

	client.AssertDatabaseCount("passkeys", 1)
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "passkey.deleted"})
	browser.DeleteJSON("/settings/passkeys/" + itoa(count(t, client, "select id from passkeys"))).AssertUnprocessable()
}

func TestOnePersonsPasskeyIsInvisibleToAnother(t *testing.T) {
	client := tests.New(t)
	ada, _ := registeredUser(t, client, "ada@example.com")
	registeredUser(t, client, "bob@example.com")
	bobs := count(t, client, "select max(id) from passkeys")

	ada.DeleteJSON("/settings/passkeys/" + itoa(bobs)).AssertNotFound()
	ada.PatchJSON("/settings/passkeys/"+itoa(bobs), map[string]any{"name": "mine now"}).AssertNotFound()
	client.AssertDatabaseCount("passkeys", 2)
}

func TestAPasskeyCanBeRenamed(t *testing.T) {
	client := tests.New(t)
	browser, _ := registeredUser(t, client, "ada@example.com")
	id := count(t, client, "select id from passkeys")

	browser.PatchJSON("/settings/passkeys/"+itoa(id), map[string]any{"name": "YubiKey"})
	client.AssertDatabaseHas("passkeys", db.Values{"name": "YubiKey"})
}
