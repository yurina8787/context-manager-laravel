package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/config"

	"app/database/factories"
	"app/services"
	"app/tests"
)

func TestEveryHTMLResponseRestrictsIframeNavigation(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Get("/").AssertOK().AssertHeader("Content-Security-Policy", "frame-src 'self' about:")
	client.Get("/login").AssertOK().AssertHeader("Content-Security-Policy", "frame-src 'self' about:")
	client.Get("/register").AssertOK().AssertHeader("Content-Security-Policy", "frame-src 'self' about:")
	client.ActingAs(&user).Get("/projects").AssertOK().AssertHeader("Content-Security-Policy", "frame-src 'self' about:")
	client.Get("/missing").AssertNotFound().AssertHeader("Content-Security-Policy", "frame-src 'self' about:")
}

func TestInertiaResponsesEncryptBrowserHistory(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	res := client.ActingAs(&user).Get("/projects").AssertOK()
	if !strings.Contains(res.Body, "&quot;encryptHistory&quot;:true") &&
		!strings.Contains(res.Body, `"encryptHistory":true`) {
		t.Fatalf("expected Inertia page payload to enable encryptHistory")
	}
}

func TestRegistrationChallengeDoesNotEnumerateExistingEmailsWhileInviteOnly(t *testing.T) {
	client := tests.New(t)
	existing := client.Create(factories.User)

	// Both an existing email and an unknown email receive 403 when invite-only is active.
	registerChallenge(client, existing.Email, "", "").AssertForbidden()
	registerChallenge(client, "nobody@example.com", "", "").AssertForbidden()
}

func TestJSONResponsesDoNotCarryTheHTMLPolicy(t *testing.T) {
	client := tests.New(t)
	res := client.PostJSON("/passkeys/login/challenge", nil).AssertOK()
	if got := res.Header.Get("Content-Security-Policy"); got != "" {
		t.Fatalf("JSON response carries %q", got)
	}
}

func TestTheCeremonyRoutesAreRateLimited(t *testing.T) {
	client := tests.New(t)
	for range 20 {
		client.PostJSON("/passkeys/login/challenge", nil).AssertOK()
	}
	client.PostJSON("/passkeys/login/challenge", nil).AssertStatus(429)
}

func TestRegistrationRoutesAreRateLimitedSeparately(t *testing.T) {
	client := tests.New(t)
	for range 10 {
		registerChallenge(client, "ada@example.com", "nope", "").AssertForbidden()
	}
	registerChallenge(client, "ada@example.com", "nope", "").AssertStatus(429)
	client.PostJSON("/passkeys/login/challenge", nil).AssertOK() // another bucket
}

func env(vars map[string]string) *config.Env {
	base := map[string]string{
		"APP_ENV": "production", "SESSION_DRIVER": "database",
		"WEBAUTHN_RP_ID": "atlas.example.com", "WEBAUTHN_RP_ORIGINS": "https://atlas.example.com", "WEBAUTHN_RP_NAME": "Atlas",
	}
	for k, v := range vars {
		if v == "" {
			delete(base, k)
		} else {
			base[k] = v
		}
	}

	return config.NewEnv(base)
}

func panicMessage(t *testing.T, e *config.Env) (message string) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			message = strings.ToLower(toString(r))
		}
	}()
	services.New(e, nil)

	return ""
}

func toString(v any) string {
	switch v := v.(type) {
	case error:
		return v.Error()
	case string:
		return v
	}

	return "unknown"
}

func TestServicesRefuseUnsafeConfigurationOutsideTests(t *testing.T) {
	if msg := panicMessage(t, env(nil)); msg != "" {
		t.Fatalf("a valid production configuration panicked: %s", msg)
	}

	cases := map[string]struct {
		vars map[string]string
		want string
	}{
		"cookie sessions":        {map[string]string{"SESSION_DRIVER": "cookie"}, "session_driver"},
		"default sessions":       {map[string]string{"SESSION_DRIVER": ""}, "session_driver"},
		"missing rp id":          {map[string]string{"WEBAUTHN_RP_ID": ""}, "webauthn_rp_id"},
		"missing origins":        {map[string]string{"WEBAUTHN_RP_ORIGINS": ""}, "webauthn_rp_origins"},
		"missing name":           {map[string]string{"WEBAUTHN_RP_NAME": ""}, "webauthn_rp_name"},
		"origin outside rp id":   {map[string]string{"WEBAUTHN_RP_ORIGINS": "https://evil.example.org"}, "not within"},
		"insecure remote origin": {map[string]string{"WEBAUTHN_RP_ORIGINS": "http://atlas.example.com"}, "https"},
		"origin with a path":     {map[string]string{"WEBAUTHN_RP_ORIGINS": "https://atlas.example.com/app"}, "path"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if msg := panicMessage(t, env(tc.vars)); !strings.Contains(msg, tc.want) {
				t.Fatalf("panic = %q, want it to mention %q", msg, tc.want)
			}
		})
	}
}

func TestServicesAllowLocalDevelopmentDefaultsAndSubdomains(t *testing.T) {
	if msg := panicMessage(t, env(map[string]string{"APP_ENV": "local", "SESSION_DRIVER": "database", "WEBAUTHN_RP_ID": "", "WEBAUTHN_RP_ORIGINS": "", "WEBAUTHN_RP_NAME": ""})); msg != "" {
		t.Fatalf("local defaults should work: %s", msg)
	}
	if msg := panicMessage(t, env(map[string]string{"WEBAUTHN_RP_ORIGINS": "https://app.atlas.example.com,https://atlas.example.com"})); msg != "" {
		t.Fatalf("subdomains of the RP ID are valid origins: %s", msg)
	}
}
