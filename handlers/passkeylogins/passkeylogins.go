package passkeylogins

import (
	"io"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/services"
)

func Create(r *web.Request) *web.Response {
	return inertia.Render("Passkeys/Login", inertia.Props{"notice": r.URL.Query().Get("status")})
}

// Store verifies the assertion and signs the user in.
func Store(r *web.Request) *web.Response {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}

	user, err := actions.FinishLogin(r, services.From(r).WebAuthn, actions.SourceOf(r), body)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]string{"redirect": "/projects"})
}
