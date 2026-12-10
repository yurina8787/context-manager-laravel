package services

import (
	"context"
	"fmt"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	laravel "go.laravel.com"
	"go.laravel.com/config"
)

type Services struct {
	WebAuthn *webauthn.WebAuthn
}

func New(env *config.Env, app *laravel.App) Services {
	wa, err := webauthn.New(&webauthn.Config{
		RPDisplayName: env.String("WEBAUTHN_RP_NAME", "Context Atlas"),
		RPID:          env.String("WEBAUTHN_RP_ID", "localhost"),
		RPOrigins:     originsOf(env),
		Timeouts: webauthn.TimeoutsConfig{
			Registration: webauthn.TimeoutConfig{Enforce: true, Timeout: 5 * time.Minute, TimeoutUVD: 5 * time.Minute},
			Login:        webauthn.TimeoutConfig{Enforce: true, Timeout: 5 * time.Minute, TimeoutUVD: 5 * time.Minute},
		},
	})
	if err != nil {
		panic(fmt.Errorf("services: webauthn: %w", err))
	}

	return Services{WebAuthn: wa}
}

func originsOf(env *config.Env) []string {
	if origins := env.List("WEBAUTHN_RP_ORIGINS"); len(origins) > 0 {
		return origins
	}

	return []string{"http://localhost:8000"}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
