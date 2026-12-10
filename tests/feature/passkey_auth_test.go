package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/db"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestRegisteringWithAnInviteCreatesTheUserAndSignsThemIn(t *testing.T) {
	client := tests.New(t)
	issued := newInvite(t, client, "ada@example.com")
	key := newSoftKey(t)

	register(t, client, key, "ada@example.com", issued.Token).AssertOK().AssertJSON(map[string]any{"pending": false, "redirect": "/projects"}).AssertAuthenticated()

	client.AssertDatabaseHas("users", db.Values{"email": "ada@example.com", "status": "active", "system_role": "member"})
	client.AssertDatabaseCount("passkeys", 1)
	client.AssertDatabaseHas("invitations", db.Values{"token_hash": actions.HashToken(issued.Token)})
	client.AssertDatabaseMissing("invitations", db.Values{"token_hash": issued.Token})
	if n := count(t, client, "select count(*) from invitations where used_at is not null and used_by_user_id is not null"); n != 1 {
		t.Fatalf("invitation should be consumed, got %d", n)
	}
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "user.registered"})
	client.Get("/projects").AssertOK().AssertInertia("Projects/Index")
}

func TestARegisteredUserCanSignInWithTheirPasskey(t *testing.T) {
	client := tests.New(t)
	_, key := registeredUser(t, client, "ada@example.com")

	browser := client.NewBrowser()
	browser.Get("/projects").AssertRedirect("/login")
	login(t, browser, key).AssertOK().AssertAuthenticated()
	browser.Get("/projects").AssertOK()
	browser.AssertDatabaseHas("audit_logs", db.Values{"action": "passkey.login"})
	if n := count(t, client, "select sign_count from passkeys"); n != 1 {
		t.Fatalf("sign_count should follow the authenticator, got %d", n)
	}
}

func TestARolledBackSignCountIsRejectedAndAuditedEvenThoughTheRequestFails(t *testing.T) {
	client := tests.New(t)
	_, key := registeredUser(t, client, "ada@example.com")

	login(t, client.NewBrowser(), key).AssertOK() // counter 2 (registration used 0, login 1)
	login(t, client.NewBrowser(), key).AssertOK()

	key.counter = 1 // restored from a backup: lower than the stored value
	login(t, client.NewBrowser(), key).AssertForbidden().AssertGuest()
	if n := count(t, client, "select count(*) from audit_logs where action = 'passkey.clone_detected'"); n != 1 {
		t.Fatalf("clone_detected rows = %d", n)
	}
	stored := count(t, client, "select sign_count from passkeys")

	key.counter = uint32(stored) - 1 // the next assertion repeats the stored value
	login(t, client.NewBrowser(), key).AssertForbidden()
	key.counter = uint32(stored)
	login(t, client.NewBrowser(), key).AssertOK() // moves forward again
}

func TestAnAuthenticatorThatAlwaysReportsZeroIsAllowed(t *testing.T) {
	client := tests.New(t)
	key := newSoftKey(t)
	key.alwaysZero = true
	register(t, client, key, "ada@example.com", newInvite(t, client, "ada@example.com").Token).AssertOK()

	for range 3 {
		login(t, client.NewBrowser(), key).AssertOK().AssertAuthenticated()
	}
	if n := count(t, client, "select sign_count from passkeys"); n != 0 {
		t.Fatalf("sign_count = %d", n)
	}
}

func TestAChallengeCanOnlyBeUsedOnceEvenForAZeroCountPasskey(t *testing.T) {
	client := tests.New(t)
	key := newSoftKey(t)
	key.alwaysZero = true
	register(t, client, key, "ada@example.com", newInvite(t, client, "ada@example.com").Token).AssertOK()

	ch := client.NewBrowser().PostJSON("/passkeys/login/challenge", nil).AssertOK()
	assertion := key.get(t, ch.JSON[map[string]any]())
	login := client.NewBrowser()
	login.PostJSON("/passkeys/login/verify", assertion).AssertOK().AssertAuthenticated()

	// An attacker who captured the response replays it, from the same or another browser.
	login.PostJSON("/passkeys/login/verify", assertion).AssertBadRequest()
	client.NewBrowser().PostJSON("/passkeys/login/verify", assertion).AssertBadRequest().AssertGuest()
	if n := count(t, client, "select count(*) from webauthn_challenges"); n != 0 {
		t.Fatalf("a used challenge must not remain, got %d", n)
	}
}

func TestAnExpiredChallengeIsRejected(t *testing.T) {
	client := tests.New(t)
	key := newSoftKey(t)
	register(t, client, key, "ada@example.com", newInvite(t, client, "ada@example.com").Token).AssertOK()

	browser := client.NewBrowser()
	ch := browser.PostJSON("/passkeys/login/challenge", nil).AssertOK()
	exec(t, client, "update webauthn_challenges set expires_at = ?", time.Now().UTC().Add(-time.Minute))
	browser.PostJSON("/passkeys/login/verify", key.get(t, ch.JSON[map[string]any]())).AssertBadRequest().AssertGuest()
}

func TestInviteOnlyRejectsTheChallengeWithoutAValidInvite(t *testing.T) {
	client := tests.New(t)
	expired := newInvite(t, client, "ada@example.com")
	exec(t, client, "update invitations set expires_at = ? where id = ?", time.Now().UTC().Add(-time.Minute), expired.Invitation.ID)
	revoked := newInvite(t, client, "ada@example.com")
	exec(t, client, "update invitations set revoked_at = ? where id = ?", time.Now().UTC(), revoked.Invitation.ID)
	used := newInvite(t, client, "ada@example.com")
	exec(t, client, "update invitations set used_at = ? where id = ?", time.Now().UTC(), used.Invitation.ID)

	for name, token := range map[string]string{"missing": "", "unknown": "nope", "expired": expired.Token, "revoked": revoked.Token, "used": used.Token} {
		t.Run(name, func(t *testing.T) {
			registerChallenge(client.NewBrowser(), "ada@example.com", token, "").AssertForbidden()
		})
	}
	client.AssertDatabaseCount("users", 3) // only the three admins that issued invites
	client.AssertDatabaseCount("webauthn_challenges", 0)
}

func TestAnInviteBoundToAnEmailRejectsOthers(t *testing.T) {
	client := tests.New(t)
	issued := newInvite(t, client, "bob@example.com")

	registerChallenge(client, "ada@example.com", issued.Token, "").AssertForbidden()
	registerChallenge(client, "bob@example.com", issued.Token, "").AssertOK()
}

func TestOpenSignupCreatesAPendingMemberWhoIsNotSignedIn(t *testing.T) {
	client := tests.New(t)
	setMode(t, client, models.RegistrationOpenSignup)
	key := newSoftKey(t)

	register(t, client, key, "ada@example.com", "").AssertOK().AssertJSON(map[string]any{"pending": true, "redirect": "/login?status=pending"}).AssertGuest()

	client.AssertDatabaseHas("users", db.Values{"email": "ada@example.com", "status": "pending", "system_role": "member"})
	login(t, client.NewBrowser(), key).AssertUnauthorized().AssertGuest()
}

func TestAdminApprovalMakesAPendingUserAbleToSignIn(t *testing.T) {
	client := tests.New(t)
	setMode(t, client, models.RegistrationOpenSignup)
	key := newSoftKey(t)
	register(t, client, key, "ada@example.com", "").AssertOK()
	pending, err := db.SelectOne[models.User](client.Context(), "select * from users where email = ?", "ada@example.com")
	if err != nil {
		t.Fatal(err)
	}

	admin := newAdmin(t, client)
	client.ActingAs(&admin).PatchJSON("/admin/users/"+itoa(pending.ID), map[string]any{"status": "active"}).AssertOK()
	login(t, client.NewBrowser(), key).AssertOK().AssertAuthenticated()
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "user.approved"})
}

func TestUsersWhoAreNotActiveAreLockedOutOfEveryRoute(t *testing.T) {
	for _, status := range []string{models.StatusPending, models.StatusSuspended} {
		t.Run(status, func(t *testing.T) {
			client := tests.New(t)
			browser, _ := registeredUser(t, client, "ada@example.com")
			browser.Get("/projects").AssertOK()

			exec(t, client, "update users set status = ?, suspended_at = ? where email = ?", status, time.Now().UTC(), "ada@example.com")

			browser.GetJSON("/projects").AssertUnauthorized()
			browser.Get("/projects").AssertRedirect("/login")
			browser.GetJSON("/settings/passkeys").AssertUnauthorized()
			browser.PostJSON("/projects", map[string]any{"name": "Nope"}).AssertUnauthorized()
		})
	}
}

func TestThePendingAndSuspendedAreInvisibleToTheUserProvider(t *testing.T) {
	client := tests.New(t)
	active := client.Create(factories.User)
	pending := client.Create(factories.User.State(factories.Pending))
	suspended := client.Create(factories.User.State(factories.Suspended))

	users := models.Users{}
	for name, tc := range map[string]struct {
		user  models.User
		found bool
	}{"active": {active, true}, "pending": {pending, false}, "suspended": {suspended, false}} {
		byID, err := users.Find(client.Context(), itoa(tc.user.ID))
		if err != nil || (byID != nil) != tc.found {
			t.Errorf("%s: Find = %v, %v; want found=%v", name, byID, err, tc.found)
		}
		byEmail, err := users.FindForLogin(client.Context(), tc.user.Email)
		if err != nil || (byEmail != nil) != tc.found {
			t.Errorf("%s: FindForLogin = %v, %v; want found=%v", name, byEmail, err, tc.found)
		}
	}
}

func TestSwitchingToInviteOnlyBetweenChallengeAndVerifyRejectsAndCreatesNoUser(t *testing.T) {
	client := tests.New(t)
	setMode(t, client, models.RegistrationOpenSignup)
	key := newSoftKey(t)
	ch := registerChallenge(client, "ada@example.com", "", "").AssertOK()

	setMode(t, client, models.RegistrationInviteOnly) // the admin closes registration

	client.PostJSON("/passkeys/register/verify", key.create(t, ch.JSON[map[string]any]())).AssertForbidden().AssertGuest()
	client.AssertDatabaseMissing("users", db.Values{"email": "ada@example.com"})
	client.AssertDatabaseCount("passkeys", 0)
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "registration.rejected"})
}

func TestRevokingTheInviteBeforeVerifyRollsTheUserBack(t *testing.T) {
	client := tests.New(t)
	issued := newInvite(t, client, "ada@example.com")
	key := newSoftKey(t)
	ch := registerChallenge(client, "ada@example.com", issued.Token, "").AssertOK()

	exec(t, client, "update invitations set revoked_at = ? where id = ?", time.Now().UTC(), issued.Invitation.ID)

	client.PostJSON("/passkeys/register/verify", key.create(t, ch.JSON[map[string]any]())).AssertConflict().AssertGuest()
	client.AssertDatabaseMissing("users", db.Values{"email": "ada@example.com"})
	client.AssertDatabaseCount("passkeys", 0)
}

func TestRegistrationChallengeCanOnlyBeVerifiedOnce(t *testing.T) {
	client := tests.New(t)
	issued := newInvite(t, client, "ada@example.com")
	key := newSoftKey(t)
	ch := registerChallenge(client, "ada@example.com", issued.Token, "").AssertOK()
	response := key.create(t, ch.JSON[map[string]any]())

	client.PostJSON("/passkeys/register/verify", response).AssertOK()
	client.NewBrowser().PostJSON("/passkeys/register/verify", response).AssertBadRequest()
	client.PostJSON("/passkeys/register/verify", response).AssertBadRequest()
	client.AssertDatabaseCount("passkeys", 1)
}

func TestAnInviteWithAVerificationCodeNeedsTheCode(t *testing.T) {
	client := tests.New(t)
	issued := newInvite(t, client, "ada@example.com", func(in *actions.InviteInput) { in.WithCode = true })
	if len(issued.Code) != 6 {
		t.Fatalf("code = %q", issued.Code)
	}
	client.AssertDatabaseMissing("invitations", db.Values{"verification_code_hash": issued.Code})

	registerChallenge(client, "ada@example.com", issued.Token, "").AssertForbidden()
	registerChallenge(client, "ada@example.com", issued.Token, "000000").AssertForbidden()
	registerChallenge(client, "ada@example.com", issued.Token, issued.Code).AssertOK()
}

func TestWrongVerificationCodesAreRateLimitedPerInvitation(t *testing.T) {
	client := tests.New(t)
	issued := newInvite(t, client, "ada@example.com", func(in *actions.InviteInput) { in.WithCode = true })

	for range 10 {
		registerChallenge(client, "ada@example.com", issued.Token, "999999").AssertForbidden()
	}
	registerChallenge(client, "ada@example.com", issued.Token, issued.Code).AssertStatus(429)
}

func TestAnInviteThatRequiresApprovalCreatesAPendingUser(t *testing.T) {
	client := tests.New(t)
	issued := newInvite(t, client, "ada@example.com", func(in *actions.InviteInput) { in.RequireApproval = true })
	key := newSoftKey(t)

	register(t, client, key, "ada@example.com", issued.Token).AssertOK().AssertJSON(map[string]any{"pending": true, "redirect": "/login?status=pending"}).AssertGuest()

	client.AssertDatabaseHas("users", db.Values{"email": "ada@example.com", "status": "pending"})
	if n := count(t, client, "select count(*) from invitations where used_at is not null"); n != 1 {
		t.Fatalf("the invitation is consumed even though approval is pending, got %d", n)
	}
}

func TestAnInviteCanPlaceTheUserInAProject(t *testing.T) {
	client := tests.New(t)
	admin := newAdmin(t, client)
	project, err := actions.CreateProject(client.Context(), &admin, actions.ProjectInput{Name: "Atlas"})
	if err != nil {
		t.Fatal(err)
	}
	issued, err := actions.IssueInvitation(client.Context(), &admin, actions.InviteInput{
		Email: "ada@example.com", SystemRole: models.RoleMember, ProjectID: &project.ID, ProjectRole: new(models.ProjectEditor),
	})
	if err != nil {
		t.Fatal(err)
	}

	register(t, client, newSoftKey(t), "ada@example.com", issued.Token).AssertOK()
	client.Get("/projects/atlas").AssertOK().AssertInertia("Projects/Show")
}
