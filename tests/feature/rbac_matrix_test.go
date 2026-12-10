package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/policies"
	"app/tests"
)

const ok = 200 // any 2xx

var actors = []string{"guest", "pending", "suspended", "non-member", "viewer", "editor", "owner", "admin"}

type world struct {
	client  *laraveltest.Client
	project models.Project
	users   map[string]*models.User
	locked  map[string]*laraveltest.Client
	// target objects the operations act on
	member     models.ProjectMember
	invitation models.Invitation
	victim     models.User
	passkeyID  int64
}

// newWorld builds one project with a member of every role. Pending and suspended users are real
// accounts that signed in with a passkey and were then locked out, because that is the only way
// such a user can hold a session.
func newWorld(t *testing.T) *world {
	t.Helper()
	client := tests.New(t)
	w := &world{client: client, users: map[string]*models.User{}, locked: map[string]*laraveltest.Client{}}

	owner := client.Create(factories.User)
	w.users["owner"] = &owner
	w.users["editor"] = ptr(client.Create(factories.User))
	w.users["viewer"] = ptr(client.Create(factories.User))
	w.users["non-member"] = ptr(client.Create(factories.User))
	w.users["admin"] = ptr(client.Create(factories.User.State(factories.Admin)))
	w.victim = client.Create(factories.User)

	project, err := actions.CreateProject(client.Context(), &owner, actions.ProjectInput{Name: "Atlas"})
	if err != nil {
		t.Fatal(err)
	}
	w.project = project
	for role, user := range map[string]*models.User{"editor": w.users["editor"], "viewer": w.users["viewer"]} {
		if _, err := actions.AddProjectMember(client.Context(), &owner, &project, actions.MemberInput{Email: user.Email, Role: role}); err != nil {
			t.Fatal(err)
		}
	}
	w.member, _ = firstMember(t, client, w.users["viewer"].ID)

	issued := newInvite(t, client, "someone@example.com")
	w.invitation = issued.Invitation

	for _, status := range []string{models.StatusPending, models.StatusSuspended} {
		browser, _ := registeredUser(t, client, status+"@example.com")
		exec(t, client, "update users set status = ?, suspended_at = ? where email = ?", status, time.Now().UTC(), status+"@example.com")
		w.locked[status] = browser
	}
	w.passkeyID = count(t, client, "select min(id) from passkeys")

	return w
}

func ptr[T any](v T) *T { return &v }

func firstMember(t *testing.T, client *laraveltest.Client, userID int64) (models.ProjectMember, error) {
	t.Helper()
	members, err := modelMembers(client, userID)
	if err != nil || len(members) == 0 {
		t.Fatalf("member not found: %v", err)
	}

	return members[0], nil
}

// as returns a client acting as the named actor.
func (w *world) as(actor string) *laraveltest.Client {
	switch actor {
	case "guest":
		return w.client.NewBrowser()
	case "pending", "suspended":
		return w.locked[actor]
	default:
		return w.client.NewBrowser().ActingAs(w.users[actor])
	}
}

type operation struct {
	name string
	do   func(c *laraveltest.Client, w *world) *webtest.Response
	want map[string]int
}

func wants(guest, nonMember, viewer, editor, owner, admin int) map[string]int {
	return map[string]int{
		"guest": guest, "pending": guest, "suspended": guest,
		"non-member": nonMember, "viewer": viewer, "editor": editor, "owner": owner, "admin": admin,
	}
}

func TestAuthorizationMatrixCoversEveryOperationAndRole(t *testing.T) {
	const unauth, forbidden, notFound = 401, 403, 404
	adminOnly := wants(unauth, forbidden, forbidden, forbidden, forbidden, ok)
	signedIn := wants(unauth, ok, ok, ok, ok, ok)
	members := wants(unauth, notFound, ok, ok, ok, ok)
	owners := wants(unauth, notFound, forbidden, forbidden, ok, ok)

	operations := []operation{
		{"list projects", func(c *laraveltest.Client, w *world) *webtest.Response { return c.GetJSON("/projects") }, signedIn},
		{"create project", func(c *laraveltest.Client, w *world) *webtest.Response {
			return c.PostJSON("/projects", map[string]any{"name": "Fresh"})
		}, signedIn},
		{"view project", func(c *laraveltest.Client, w *world) *webtest.Response {
			return c.GetJSON("/projects/" + w.project.Slug)
		}, members},
		{"update project", func(c *laraveltest.Client, w *world) *webtest.Response {
			return c.PatchJSON("/projects/"+w.project.Slug, map[string]any{"name": "Renamed"})
		}, owners},
		{"add project member", func(c *laraveltest.Client, w *world) *webtest.Response {
			return c.PostJSON("/projects/"+w.project.Slug+"/members", map[string]any{"email": w.victim.Email, "role": "viewer"})
		}, owners},
		{"change member role", func(c *laraveltest.Client, w *world) *webtest.Response {
			return c.PatchJSON("/projects/"+w.project.Slug+"/members/"+itoa(w.member.ID), map[string]any{"role": "editor"})
		}, owners},
		{"remove project member", func(c *laraveltest.Client, w *world) *webtest.Response {
			return c.DeleteJSON("/projects/" + w.project.Slug + "/members/" + itoa(w.member.ID))
		}, owners},
		{"list own passkeys", func(c *laraveltest.Client, w *world) *webtest.Response { return c.GetJSON("/settings/passkeys") }, signedIn},
		{"start adding a passkey", func(c *laraveltest.Client, w *world) *webtest.Response {
			return c.PostJSON("/settings/passkeys/challenge", map[string]any{"name": "Key"})
		}, signedIn},
		{"delete someone else's passkey", func(c *laraveltest.Client, w *world) *webtest.Response {
			return c.DeleteJSON("/settings/passkeys/" + itoa(w.passkeyID))
		}, wants(unauth, notFound, notFound, notFound, notFound, notFound)},
		{"read settings", func(c *laraveltest.Client, w *world) *webtest.Response { return c.GetJSON("/admin/settings") }, adminOnly},
		{"change settings", func(c *laraveltest.Client, w *world) *webtest.Response {
			return c.PatchJSON("/admin/settings", map[string]any{"registration_mode": "open_signup"})
		}, adminOnly},
		{"list invitations", func(c *laraveltest.Client, w *world) *webtest.Response { return c.GetJSON("/admin/invitations") }, adminOnly},
		{"issue invitation", func(c *laraveltest.Client, w *world) *webtest.Response {
			return c.PostJSON("/admin/invitations", map[string]any{"email": "new@example.com", "system_role": "member"})
		}, adminOnly},
		{"resend invitation", func(c *laraveltest.Client, w *world) *webtest.Response {
			return c.PostJSON("/admin/invitations/"+itoa(w.invitation.ID)+"/resend", nil)
		}, adminOnly},
		{"revoke invitation", func(c *laraveltest.Client, w *world) *webtest.Response {
			return c.DeleteJSON("/admin/invitations/" + itoa(w.invitation.ID))
		}, adminOnly},
		{"list users", func(c *laraveltest.Client, w *world) *webtest.Response { return c.GetJSON("/admin/users") }, adminOnly},
		{"approve, suspend or change a user", func(c *laraveltest.Client, w *world) *webtest.Response {
			return c.PatchJSON("/admin/users/"+itoa(w.victim.ID), map[string]any{"system_role": "member"})
		}, adminOnly},
		{"issue passkey recovery", func(c *laraveltest.Client, w *world) *webtest.Response {
			return c.PostJSON("/admin/users/"+itoa(w.victim.ID)+"/passkey-recovery", nil)
		}, wants(unauth, forbidden, forbidden, forbidden, forbidden, 201)},
		{"view audit logs", func(c *laraveltest.Client, w *world) *webtest.Response { return c.GetJSON("/admin/audit-logs") }, adminOnly},
	}

	for _, op := range operations {
		for _, actor := range actors {
			t.Run(op.name+"/"+actor, func(t *testing.T) {
				w := newWorld(t)
				res := op.do(w.as(actor), w)
				want := op.want[actor]
				if want == ok {
					if res.Status < 200 || res.Status > 299 {
						t.Fatalf("%s as %s: status %d, want 2xx\n%s", op.name, actor, res.Status, res.Body)
					}

					return
				}
				if res.Status != want {
					t.Fatalf("%s as %s: status %d, want %d\n%s", op.name, actor, res.Status, want, res.Body)
				}
			})
		}
	}
}

// The policies themselves, called directly, for every role including users who are not active.
func TestPoliciesDecideForEveryRole(t *testing.T) {
	w := newWorld(t)
	pending := w.client.Create(factories.User.State(factories.Pending))
	suspended := w.client.Create(factories.User.State(factories.Suspended))
	ctx := w.client.Context()

	type check struct {
		name    string
		ability func(*models.User) error
		want    map[string]int // 0 allowed, otherwise the denial status
	}
	status := func(err error) int {
		if err == nil {
			return 0
		}
		return webStatus(err)
	}
	cases := []check{
		{"ViewProject", func(u *models.User) error { return policies.ViewProject(&w.project)(ctx, u) },
			map[string]int{"pending": 404, "suspended": 404, "non-member": 404, "viewer": 0, "editor": 0, "owner": 0, "admin": 0}},
		{"EditProjectContent", func(u *models.User) error { return policies.EditProjectContent(&w.project)(ctx, u) },
			map[string]int{"pending": 404, "suspended": 404, "non-member": 404, "viewer": 403, "editor": 0, "owner": 0, "admin": 0}},
		{"ManageProject", func(u *models.User) error { return policies.ManageProject(&w.project)(ctx, u) },
			map[string]int{"pending": 404, "suspended": 404, "non-member": 404, "viewer": 403, "editor": 403, "owner": 0, "admin": 0}},
		{"ManageProjectMembers", func(u *models.User) error { return policies.ManageProjectMembers(&w.project)(ctx, u) },
			map[string]int{"pending": 404, "suspended": 404, "non-member": 404, "viewer": 403, "editor": 403, "owner": 0, "admin": 0}},
		{"CreateProject", func(u *models.User) error { return policies.CreateProject()(ctx, u) },
			map[string]int{"pending": 403, "suspended": 403, "non-member": 0, "viewer": 0, "editor": 0, "owner": 0, "admin": 0}},
		{"ManageOwnPasskeys", func(u *models.User) error { return policies.ManageOwnPasskeys()(ctx, u) },
			map[string]int{"pending": 403, "suspended": 403, "non-member": 0, "viewer": 0, "editor": 0, "owner": 0, "admin": 0}},
	}
	for _, name := range []string{"ManageSettings", "ManageUsers", "ManageInvitations", "IssuePasskeyRecovery", "ViewAuditLogs"} {
		abilities := map[string]func() func(*models.User) error{
			"ManageSettings": func() func(*models.User) error {
				return func(u *models.User) error { return policies.ManageSettings()(ctx, u) }
			},
			"ManageUsers": func() func(*models.User) error {
				return func(u *models.User) error { return policies.ManageUsers()(ctx, u) }
			},
			"ManageInvitations": func() func(*models.User) error {
				return func(u *models.User) error { return policies.ManageInvitations()(ctx, u) }
			},
			"IssuePasskeyRecovery": func() func(*models.User) error {
				return func(u *models.User) error { return policies.IssuePasskeyRecovery()(ctx, u) }
			},
			"ViewAuditLogs": func() func(*models.User) error {
				return func(u *models.User) error { return policies.ViewAuditLogs()(ctx, u) }
			},
		}
		cases = append(cases, check{name, abilities[name](),
			map[string]int{"pending": 403, "suspended": 403, "non-member": 403, "viewer": 403, "editor": 403, "owner": 403, "admin": 0}})
	}

	users := map[string]*models.User{"pending": &pending, "suspended": &suspended}
	for name, user := range w.users {
		users[name] = user
	}
	// A pending or suspended administrator is denied everything too.
	deniedAdmin := w.client.Create(factories.User.State(factories.Admin, factories.Suspended))
	for _, tc := range cases {
		for actor, want := range tc.want {
			if got := status(tc.ability(users[actor])); got != want {
				t.Errorf("%s for %s: %d, want %d", tc.name, actor, got, want)
			}
		}
		if tc.name == "ManageUsers" && status(tc.ability(&deniedAdmin)) != 403 {
			t.Errorf("a suspended admin must be denied %s", tc.name)
		}
	}
}
