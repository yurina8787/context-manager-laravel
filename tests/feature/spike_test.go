package feature_test

import (
	"net/url"
	"testing"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestRawHTMLRouteSendsSandboxCSP(t *testing.T) {
	client := tests.New(t)

	client.Get("/spike/docs/malicious/raw-html").
		AssertOK().
		AssertHeader("Content-Security-Policy", "sandbox allow-scripts; default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'none'").
		AssertHeader("X-Content-Type-Options", "nosniff").
		AssertHeader("Referrer-Policy", "no-referrer").
		AssertHeaderContains("Content-Type", "text/html")
}

func TestRawHTMLRouteOnlyServesHTMLDocs(t *testing.T) {
	client := tests.New(t)

	client.Get("/spike/docs/overview/raw-html").AssertNotFound()
	client.Get("/spike/docs/missing/raw-html").AssertNotFound()
}

func TestWorkspacePageExposesTheDocFormat(t *testing.T) {
	client := tests.New(t)

	client.Get("/spike/docs/report").
		AssertOK().
		AssertInertia("Workspace/Show").
		AssertProp("doc.format", "html")
	client.Get("/spike/docs/overview").AssertInertia("Workspace/Show").AssertProp("doc.format", "markdown")
}

func TestAdminSettingsRequireALogin(t *testing.T) {
	client := tests.New(t)

	client.Patch("/admin/settings", url.Values{"registration_mode": {"open_signup"}}).AssertRedirect("/login")

	mode, err := models.RegistrationMode(client.Context())
	if err != nil || mode != models.RegistrationInviteOnly {
		t.Fatalf("registration mode = %q, err = %v", mode, err)
	}
}

func TestAdminsCanSwitchRegistrationMode(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).From("/admin/settings").Patch("/admin/settings", url.Values{"registration_mode": {"open_signup"}}).AssertRedirectBack()

	mode, err := models.RegistrationMode(client.Context())
	if err != nil || mode != models.RegistrationOpenSignup {
		t.Fatalf("registration mode = %q, err = %v", mode, err)
	}
}

func TestRegistrationModeMustBeKnown(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).From("/admin/settings").Patch("/admin/settings", url.Values{"registration_mode": {"anything"}}).AssertRedirectBackWithErrors("registration_mode")

	mode, _ := models.RegistrationMode(client.Context())
	if mode != models.RegistrationInviteOnly {
		t.Fatalf("registration mode = %q", mode)
	}
}

func TestProbeEndpointCountsHits(t *testing.T) {
	client := tests.New(t)

	client.Post("/api/spike/reset", nil).AssertOK()
	client.Get("/probe-external?via=test").AssertOK()
	client.GetJSON("/api/spike/state").AssertOK().AssertJSON(map[string]any{
		"registration_mode": "invite_only",
		"probe_hits":        []any{map[string]any{"via": "test", "has_cookie": false, "sec_fetch_site": "same-origin", "sec_fetch_dest": ""}},
	})
}
