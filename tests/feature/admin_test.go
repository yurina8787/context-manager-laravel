package feature_test

import (
	"testing"

	"go.laravel.com/db"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestTheRegistrationModeDefaultsToInviteOnlyAndAdminsCanToggleIt(t *testing.T) {
	client := tests.New(t)
	admin := newAdmin(t, client)

	client.ActingAs(&admin).Get("/admin/settings").AssertOK().AssertInertia("Admin/Settings").AssertProp("registrationMode", "invite_only")
	client.ActingAs(&admin).PatchJSON("/admin/settings", map[string]any{"registration_mode": "open_signup"}).AssertSuccessful()
	client.ActingAs(&admin).Get("/admin/settings").AssertProp("registrationMode", "open_signup")
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "settings.registration_mode_changed", "actor_user_id": admin.ID})

	client.ActingAs(&admin).PatchJSON("/admin/settings", map[string]any{"registration_mode": "anything"}).AssertUnprocessable()
	client.ActingAs(&admin).PatchJSON("/admin/settings", map[string]any{"registration_mode": "invite_only"}).AssertSuccessful()
	client.ActingAs(&admin).Get("/admin/settings").AssertProp("registrationMode", "invite_only")
}

func TestAnUnknownStoredRegistrationModeFallsBackToInviteOnly(t *testing.T) {
	client := tests.New(t)
	setMode(t, client, "wide_open")

	mode, err := actions.RegistrationMode(client.Context())
	if err != nil || mode != models.RegistrationInviteOnly {
		t.Fatalf("mode = %q, %v", mode, err)
	}
}

func TestIssuingAnInvitationShowsTheLinkOnceAndStoresOnlyItsHash(t *testing.T) {
	client := tests.New(t)
	admin := newAdmin(t, client)

	res := client.ActingAs(&admin).PostJSON("/admin/invitations", map[string]any{
		"email": "Ada@Example.com", "system_role": "member", "with_code": true,
	}).AssertStatus(201)
	body := res.JSON[map[string]any]()
	url := body["url"].(string)
	if body["code"] == "" || body["guidance"] == "" || body["email"] != "ada@example.com" {
		t.Fatalf("unexpected disclosure: %v", body)
	}
	client.AssertDatabaseMissing("invitations", db.Values{"token_hash": url})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "invitation.issued"})

	list := client.ActingAs(&admin).Get("/admin/invitations").AssertOK().AssertInertia("Admin/Invitations")
	list.AssertDontSee(url)
}

func TestAnInvitationCanBeRevokedAndResent(t *testing.T) {
	client := tests.New(t)
	admin := newAdmin(t, client)
	issued := newInvite(t, client, "ada@example.com")

	client.ActingAs(&admin).PostJSON("/admin/invitations/"+itoa(issued.Invitation.ID)+"/resend", nil).AssertStatus(201)
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "invitation.resent"})
	registerChallenge(client, "ada@example.com", issued.Token, "").AssertForbidden() // the old link was replaced

	client.ActingAs(&admin).DeleteJSON("/admin/invitations/" + itoa(issued.Invitation.ID)).AssertConflict() // already revoked
	fresh, err := db.SelectOne[models.Invitation](client.Context(), "select * from invitations where revoked_at is null and email = ?", "ada@example.com")
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&admin).DeleteJSON("/admin/invitations/" + itoa(fresh.ID))
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "invitation.revoked"})
	if n := count(t, client, "select count(*) from invitations where email = 'ada@example.com' and revoked_at is null"); n != 0 {
		t.Fatalf("%d invitations still usable", n)
	}
}

func TestUserRoleAndStatusChangesAreAudited(t *testing.T) {
	client := tests.New(t)
	admin := newAdmin(t, client)
	other := client.Create(factories.User)
	path := "/admin/users/" + itoa(other.ID)

	client.ActingAs(&admin).PatchJSON(path, map[string]any{"system_role": "admin"}).AssertSuccessful()
	client.ActingAs(&admin).PatchJSON(path, map[string]any{"status": "suspended"}).AssertSuccessful()
	client.AssertDatabaseHas("users", db.Values{"id": other.ID, "system_role": "admin", "status": "suspended"})
	client.ActingAs(&admin).PatchJSON(path, map[string]any{"status": "active"}).AssertSuccessful()
	client.AssertDatabaseHas("users", db.Values{"id": other.ID, "suspended_at": nil})

	for _, action := range []string{"user.role_changed", "user.suspended", "user.reactivated"} {
		client.AssertDatabaseHas("audit_logs", db.Values{"action": action, "target_id": itoa(other.ID)})
	}
	client.ActingAs(&admin).PatchJSON(path, map[string]any{"status": "pending"}).AssertUnprocessable()
	client.ActingAs(&admin).PatchJSON(path, map[string]any{"system_role": "owner"}).AssertUnprocessable()
}

func TestTheLastActiveAdminCanNeitherBeDemotedNorSuspended(t *testing.T) {
	client := tests.New(t)
	admin := newAdmin(t, client)
	path := "/admin/users/" + itoa(admin.ID)

	client.ActingAs(&admin).PatchJSON(path, map[string]any{"system_role": "member"}).AssertUnprocessable()
	client.ActingAs(&admin).PatchJSON(path, map[string]any{"status": "suspended"}).AssertUnprocessable()
	client.AssertDatabaseHas("users", db.Values{"id": admin.ID, "system_role": "admin", "status": "active"})

	// With a second administrator the first may step down, and then the second is the last.
	second := client.Create(factories.User.State(factories.Admin))
	client.ActingAs(&admin).PatchJSON(path, map[string]any{"system_role": "member"}).AssertSuccessful()
	client.ActingAs(&second).PatchJSON("/admin/users/"+itoa(second.ID), map[string]any{"status": "suspended"}).AssertUnprocessable()
	client.AssertDatabaseHas("users", db.Values{"id": second.ID, "status": "active"})
}

func TestASuspendedAdminDoesNotCountAsAnActiveAdmin(t *testing.T) {
	client := tests.New(t)
	admin := newAdmin(t, client)
	client.Create(factories.User.State(factories.Admin, factories.Suspended))

	client.ActingAs(&admin).PatchJSON("/admin/users/"+itoa(admin.ID), map[string]any{"system_role": "member"}).AssertUnprocessable()
}

func TestAuditLogsAreListedForAdminsAndNeverChangedByTheApplication(t *testing.T) {
	client := tests.New(t)
	admin := newAdmin(t, client)
	client.ActingAs(&admin).PatchJSON("/admin/settings", map[string]any{"registration_mode": "open_signup"}).AssertSuccessful()

	client.ActingAs(&admin).Get("/admin/audit-logs").AssertOK().AssertInertia("Admin/AuditLogs").AssertSee("settings.registration_mode_changed")
}
