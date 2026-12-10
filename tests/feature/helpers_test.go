package feature_test

import (
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"app/actions"
	"app/database/factories"
	"app/models"
)

// newAdmin creates an active administrator.
func newAdmin(t *testing.T, client *laraveltest.Client) models.User {
	t.Helper()

	return client.Create(factories.User.State(factories.Admin))
}

func newInvite(t *testing.T, client *laraveltest.Client, email string, mutate ...func(*actions.InviteInput)) actions.IssuedInvitation {
	t.Helper()
	admin := newAdmin(t, client)
	input := actions.InviteInput{Email: email, SystemRole: models.RoleMember}
	for _, m := range mutate {
		m(&input)
	}
	issued, err := actions.IssueInvitation(client.Context(), &admin, input)
	if err != nil {
		t.Fatal(err)
	}

	return issued
}

func setMode(t *testing.T, client *laraveltest.Client, mode string) {
	t.Helper()
	now := time.Now().UTC()
	res, err := db.Exec(client.Context(), `update app_settings set value = ?, updated_at = ? where "key" = 'registration_mode'`, mode, now)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		exec(t, client, `insert into app_settings ("key", value, created_at, updated_at) values ('registration_mode', ?, ?, ?)`, mode, now, now)
	}
}

func exec(t *testing.T, client *laraveltest.Client, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(client.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, client *laraveltest.Client, query string, args ...any) int64 {
	t.Helper()
	n, err := db.SelectOne[int64](client.Context(), query, args...)
	if err != nil {
		t.Fatal(err)
	}

	return n
}

func registerChallenge(client *laraveltest.Client, email, token, code string) *webtest.Response {
	return client.PostJSON("/passkeys/register/challenge", map[string]any{
		"name": "Ada", "email": email, "invite_token": token, "verification_code": code,
	})
}

func register(t *testing.T, client *laraveltest.Client, key *softKey, email, token string) *webtest.Response {
	t.Helper()
	ch := registerChallenge(client, email, token, "").AssertOK()

	return client.PostJSON("/passkeys/register/verify", key.create(t, ch.JSON[map[string]any]()))
}

func login(t *testing.T, client *laraveltest.Client, key *softKey) *webtest.Response {
	t.Helper()
	ch := client.PostJSON("/passkeys/login/challenge", nil).AssertOK()

	return client.PostJSON("/passkeys/login/verify", key.get(t, ch.JSON[map[string]any]()))
}

// registeredUser walks the real invitation flow and returns the signed-in browser, the user and their key.
func registeredUser(t *testing.T, client *laraveltest.Client, email string) (*laraveltest.Client, *softKey) {
	t.Helper()
	key := newSoftKey(t)
	browser := client.NewBrowser()
	register(t, browser, key, email, newInvite(t, client, email).Token).AssertOK().AssertAuthenticated()

	return browser, key
}

func itoa(id int64) string { return strconv.FormatInt(id, 10) }

func modelMembers(client *laraveltest.Client, userID int64) ([]models.ProjectMember, error) {
	return db.Select[models.ProjectMember](client.Context(), "select * from project_members where user_id = ?", userID)
}

func webStatus(err error) int { return web.StatusOf(err) }
