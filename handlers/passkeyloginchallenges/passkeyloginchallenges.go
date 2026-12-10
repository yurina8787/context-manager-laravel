package passkeyloginchallenges

import (
	"go.laravel.com/web"

	"app/actions"
	"app/services"
)

// Store starts a discoverable sign-in ceremony.
func Store(r *web.Request) *web.Response {
	assertion, err := actions.BeginLogin(r, services.From(r).WebAuthn)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(assertion)
}
