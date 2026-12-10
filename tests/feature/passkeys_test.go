package feature_test

import (
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/passkeys"
	"app/tests"
)

func setMode(t *testing.T, client *laraveltest.Client, mode string) {
	t.Helper()
	if _, err := db.Exec(client.Context(), "update app_settings set value = ? where name = 'registration_mode'", mode); err != nil {
		t.Fatal(err)
	}
}

func invite(t *testing.T, client *laraveltest.Client, ttl time.Duration, mutate ...string) string {
	t.Helper()
	token := passkeys.NewToken()
	now := time.Now().UTC()
	if _, err := db.Exec(client.Context(),
		"insert into invitations (token_hash, expires_at, created_at, updated_at) values (?, ?, ?, ?)",
		passkeys.HashToken(token), now.Add(ttl), now, now); err != nil {
		t.Fatal(err)
	}
	for _, q := range mutate {
		if _, err := db.Exec(client.Context(), q+" where token_hash = ?", passkeys.HashToken(token)); err != nil {
			t.Fatal(err)
		}
	}

	return token
}

func registerChallenge(client *laraveltest.Client, email, token string) *webtest.Response {
	return client.PostJSON("/passkeys/register/challenge", map[string]any{"name": "Ada", "email": email, "invite_token": token})
}

func register(t *testing.T, client *laraveltest.Client, key *softKey, email, token string) *webtest.Response {
	t.Helper()
	ch := registerChallenge(client, email, token).AssertOK()

	return client.PostJSON("/passkeys/register/verify", key.create(t, ch.JSON[map[string]any]()))
}

func login(t *testing.T, client *laraveltest.Client, key *softKey) *webtest.Response {
	t.Helper()
	ch := client.PostJSON("/passkeys/login/challenge", nil).AssertOK()

	return client.PostJSON("/passkeys/login/verify", key.get(t, ch.JSON[map[string]any]()))
}

func count(t *testing.T, client *laraveltest.Client, query string, args ...any) int64 {
	t.Helper()
	n, err := db.SelectOne[int64](client.Context(), query, args...)
	if err != nil {
		t.Fatal(err)
	}

	return n
}

func TestRegisteringWithAnInviteCreatesTheUserAndSignsThemIn(t *testing.T) {
	client := tests.New(t)
	token := invite(t, client, time.Hour)
	key := newSoftKey(t)

	register(t, client, key, "ada@example.com", token).AssertOK().AssertJSON(map[string]string{"redirect": "/dashboard"}).AssertAuthenticated()

	client.AssertDatabaseCount("users", 1).AssertDatabaseCount("passkeys", 1)
	client.AssertDatabaseHas("invitations", db.Values{"token_hash": passkeys.HashToken(token)})
	client.AssertDatabaseMissing("invitations", db.Values{"token_hash": token})
	if n := count(t, client, "select count(*) from invitations where used_at is not null and used_by_user_id is not null"); n != 1 {
		t.Fatalf("invitation should be consumed, got %d", n)
	}
	client.AssertDatabaseHas("audit_logs", db.Values{"event": "passkey.registered"})
	client.Get("/dashboard").AssertOK().AssertInertia("Dashboard").AssertProp("user.email", "ada@example.com")
}

func TestARegisteredUserCanLogInWithTheirPasskey(t *testing.T) {
	client := tests.New(t)
	key := newSoftKey(t)
	register(t, client, key, "ada@example.com", invite(t, client, time.Hour)).AssertOK()

	browser := client.NewBrowser()
	browser.Get("/dashboard").AssertRedirect("/login")
	login(t, browser, key).AssertOK().AssertAuthenticated()
	browser.Get("/dashboard").AssertOK().AssertInertia("Dashboard")
	browser.AssertDatabaseHas("audit_logs", db.Values{"event": "passkey.login"})

	if n := count(t, client, "select sign_count from passkeys"); n != 1 {
		t.Fatalf("sign_count should follow the authenticator, got %d", n)
	}
}

func TestARolledBackSignCountIsRejectedAndAudited(t *testing.T) {
	client := tests.New(t)
	key := newSoftKey(t)
	register(t, client, key, "ada@example.com", invite(t, client, time.Hour)).AssertOK()

	login(t, client.NewBrowser(), key).AssertOK() // counter 1
	login(t, client.NewBrowser(), key).AssertOK() // counter 2

	key.counter = 1 // restored from a backup: 2 > 1 is a rollback
	attacker := client.NewBrowser()
	login(t, attacker, key).AssertForbidden().AssertGuest()
	if n := count(t, client, "select count(*) from audit_logs where event = 'passkey.clone_detected'"); n != 1 {
		t.Fatalf("clone_detected rows = %d", n)
	}
	if n := count(t, client, "select sign_count from passkeys"); n != 2 {
		t.Fatalf("stored count must keep its high-water mark, got %d", n)
	}

	key.counter = 1 // the next assertion has count 2, equal to the stored value
	login(t, client.NewBrowser(), key).AssertForbidden()
	key.counter = 2
	login(t, client.NewBrowser(), key).AssertOK() // counter 3 moves forward again
}

func TestAnAuthenticatorThatAlwaysReportsZeroIsAllowed(t *testing.T) {
	client := tests.New(t)
	key := newSoftKey(t)
	key.alwaysZero = true
	register(t, client, key, "ada@example.com", invite(t, client, time.Hour)).AssertOK()

	for range 3 {
		login(t, client.NewBrowser(), key).AssertOK().AssertAuthenticated()
	}
	if n := count(t, client, "select sign_count from passkeys"); n != 0 {
		t.Fatalf("sign_count = %d", n)
	}
}

func TestInviteOnlyRejectsTheChallengeWithoutAValidInvite(t *testing.T) {
	client := tests.New(t)
	for name, token := range map[string]string{
		"missing": "",
		"unknown": "nope",
		"expired": invite(t, client, -time.Minute),
		"revoked": invite(t, client, time.Hour, "update invitations set revoked_at = CURRENT_TIMESTAMP"),
		"used":    invite(t, client, time.Hour, "update invitations set used_at = CURRENT_TIMESTAMP"),
	} {
		t.Run(name, func(t *testing.T) {
			b := client.NewBrowser()
			registerChallenge(b, "ada@example.com", token).AssertForbidden().AssertSessionMissing("passkey_register")
		})
	}
	client.AssertDatabaseCount("users", 0)
}

func TestAnInviteBoundToAnEmailRejectsOthers(t *testing.T) {
	client := tests.New(t)
	token := invite(t, client, time.Hour, "update invitations set email = 'bob@example.com'")
	registerChallenge(client, "ada@example.com", token).AssertForbidden()
	registerChallenge(client, "bob@example.com", token).AssertOK()
}

func TestOpenSignupNeedsNoInvite(t *testing.T) {
	client := tests.New(t)
	setMode(t, client, passkeys.OpenSignup)
	register(t, client, newSoftKey(t), "ada@example.com", "").AssertOK().AssertAuthenticated()
}

func TestSwitchingToInviteOnlyBetweenChallengeAndVerifyRejectsAndCreatesNoUser(t *testing.T) {
	client := tests.New(t)
	setMode(t, client, passkeys.OpenSignup)
	key := newSoftKey(t)
	ch := registerChallenge(client, "ada@example.com", "").AssertOK()

	setMode(t, client, passkeys.InviteOnly) // the admin closes registration

	client.PostJSON("/passkeys/register/verify", key.create(t, ch.JSON[map[string]any]())).AssertForbidden().AssertGuest()
	client.AssertDatabaseCount("users", 0).AssertDatabaseCount("passkeys", 0)
	client.AssertDatabaseHas("audit_logs", db.Values{"event": "passkey.register_rejected"})
}

func TestRevokingTheInviteBeforeVerifyRollsTheUserBack(t *testing.T) {
	client := tests.New(t)
	token := invite(t, client, time.Hour)
	key := newSoftKey(t)
	ch := registerChallenge(client, "ada@example.com", token).AssertOK()

	if _, err := db.Exec(client.Context(), "update invitations set revoked_at = ? where token_hash = ?", time.Now().UTC(), passkeys.HashToken(token)); err != nil {
		t.Fatal(err)
	}

	client.PostJSON("/passkeys/register/verify", key.create(t, ch.JSON[map[string]any]())).AssertConflict().AssertGuest()
	client.AssertDatabaseCount("users", 0).AssertDatabaseCount("passkeys", 0)
}

func TestAChallengeCanOnlyBeVerifiedOnce(t *testing.T) {
	client := tests.New(t)
	key := newSoftKey(t)
	ch := registerChallenge(client, "ada@example.com", invite(t, client, time.Hour)).AssertOK()
	response := key.create(t, ch.JSON[map[string]any]())

	client.PostJSON("/passkeys/register/verify", response).AssertOK()
	client.NewBrowser().PostJSON("/passkeys/register/verify", response).AssertBadRequest()
	client.PostJSON("/passkeys/register/verify", response).AssertBadRequest()
	client.AssertDatabaseCount("users", 1)
}

func TestOnlyOneConcurrentCallConsumesAnInvite(t *testing.T) {
	client := tests.New(t)
	token := invite(t, client, time.Hour)
	inv, err := passkeys.FindUsableInvite(client.Context(), token)
	if err != nil || inv == nil {
		t.Fatalf("invite not found: %v", err)
	}
	users := client.CreateMany(16, factories.User)

	var won, lost atomic.Int32
	var wg sync.WaitGroup
	for _, u := range users {
		wg.Go(func() {
			switch err := passkeys.ConsumeInvite(db.Concurrent(client.Context()), inv.ID, u.ID); err {
			case nil:
				won.Add(1)
			case passkeys.ErrInviteUnavailable:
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

func TestCSRFFallsBackToTheTokenWhenSecFetchSiteIsNotSameOrigin(t *testing.T) {
	client := tests.New(t)
	token := client.Get("/login").AssertOK().Cookie("XSRF-TOKEN").Value // the test client hands back the decrypted value
	if token == "" {
		t.Fatal("no XSRF-TOKEN cookie on a web response")
	}

	for _, site := range []string{"", "cross-site", "same-site"} {
		client.WithHeader("Sec-Fetch-Site", site).PostJSON("/passkeys/login/challenge", nil).
			AssertForbidden().AssertHeader("X-CSRF-Error", "token-mismatch")
	}
	client.WithHeader("Sec-Fetch-Site", "cross-site").WithHeader("X-CSRF-TOKEN", token).
		PostJSON("/passkeys/login/challenge", nil).AssertOK()
}

func TestCeremonyTimings(t *testing.T) {
	client := tests.New(t)
	setMode(t, client, passkeys.OpenSignup)
	key := newSoftKey(t)

	var regChallenge, regVerify, logChallenge, logVerify []time.Duration
	timed := func(into *[]time.Duration, f func() *webtest.Response) *webtest.Response {
		start := time.Now()
		res := f()
		*into = append(*into, time.Since(start))

		return res
	}

	ch := timed(&regChallenge, func() *webtest.Response { return registerChallenge(client, "ada@example.com", "") }).AssertOK()
	timed(&regVerify, func() *webtest.Response {
		return client.PostJSON("/passkeys/register/verify", key.create(t, ch.JSON[map[string]any]()))
	}).AssertOK()

	for range 30 {
		b := client.NewBrowser()
		lc := timed(&logChallenge, func() *webtest.Response { return b.PostJSON("/passkeys/login/challenge", nil) }).AssertOK()
		assertion := key.get(t, lc.JSON[map[string]any]())
		timed(&logVerify, func() *webtest.Response { return b.PostJSON("/passkeys/login/verify", assertion) }).AssertOK()
	}

	t.Logf("in-process (no network, in-memory sqlite, bcrypt n/a):")
	t.Logf("  register challenge: %s", summarize(regChallenge))
	t.Logf("  register verify:    %s", summarize(regVerify))
	t.Logf("  login challenge:    %s", summarize(logChallenge))
	t.Logf("  login verify:       %s", summarize(logVerify))
}

func summarize(d []time.Duration) string {
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })

	return fmt.Sprintf("n=%d min=%s p50=%s p95=%s max=%s", len(d), d[0], d[len(d)/2], d[len(d)*95/100], d[len(d)-1])
}
