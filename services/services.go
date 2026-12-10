package services

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	laravel "go.laravel.com"
	"go.laravel.com/config"
)

type Services struct {
	WebAuthn    *webauthn.WebAuthn
	FocusBroker *FocusBroker
}

func New(env *config.Env, app *laravel.App) Services {
	appEnv, _ := env.Lookup("APP_ENV")
	local := appEnv == "local" || appEnv == "testing"

	if driver, _ := env.Lookup("SESSION_DRIVER"); appEnv != "testing" && (driver == "" || driver == "cookie") {
		panic("services: SESSION_DRIVER must be database or redis; the cookie driver cannot make WebAuthn challenges single-use")
	}

	rpID := setting(env, "WEBAUTHN_RP_ID", "localhost", local)
	rpName := setting(env, "WEBAUTHN_RP_NAME", "Context Atlas", local)
	origins := originsOf(env, local)
	for _, origin := range origins {
		if err := checkOrigin(origin, rpID); err != nil {
			panic(fmt.Errorf("services: WEBAUTHN_RP_ORIGINS: %w", err))
		}
	}

	timeout := webauthn.TimeoutConfig{Enforce: true, Timeout: 5 * time.Minute, TimeoutUVD: 5 * time.Minute}
	wa, err := webauthn.New(&webauthn.Config{
		RPDisplayName: rpName,
		RPID:          rpID,
		RPOrigins:     origins,
		Timeouts:      webauthn.TimeoutsConfig{Registration: timeout, Login: timeout},
	})
	if err != nil {
		panic(fmt.Errorf("services: webauthn: %w", err))
	}

	return Services{WebAuthn: wa, FocusBroker: NewFocusBroker()}
}

// setting reads a required variable, falling back to a development default only where one is safe.
func setting(env *config.Env, name, fallback string, local bool) string {
	if value, ok := env.Lookup(name); ok && strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	if !local {
		panic(fmt.Sprintf("services: %s must be set", name))
	}

	return fallback
}

func originsOf(env *config.Env, local bool) []string {
	if origins := env.List("WEBAUTHN_RP_ORIGINS"); len(origins) > 0 {
		return origins
	}
	if !local {
		panic("services: WEBAUTHN_RP_ORIGINS must be set")
	}

	return []string{"http://localhost:8000"}
}

// checkOrigin requires an origin without a path whose host is the relying party ID
// or one of its subdomains; plain http is only valid for localhost.
func checkOrigin(origin, rpID string) error {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("%q is not an http(s) origin", origin)
	}
	if u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("%q must not have a path, query or fragment", origin)
	}

	host := u.Hostname()
	if host != rpID && !strings.HasSuffix(host, "."+rpID) {
		return fmt.Errorf("%q is not within WEBAUTHN_RP_ID %q", origin, rpID)
	}
	if u.Scheme == "http" && host != "localhost" {
		return fmt.Errorf("%q must use https", origin)
	}

	return nil
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
