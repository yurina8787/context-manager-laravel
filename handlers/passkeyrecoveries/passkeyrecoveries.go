package passkeyrecoveries

import (
	"io"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/services"
)

// Create shows the recovery page for a link, or tells the visitor the link is no longer valid.
func Create(r *web.Request) *web.Response {
	token := r.URL.Query().Get("token")

	user, err := actions.FindRecoveryUser(r, token)
	if err != nil {
		return web.Fail(err)
	}

	props := inertia.Props{"token": token, "valid": user != nil, "name": ""}
	if user != nil {
		props["name"] = user.Name
	}

	return inertia.Render("Passkeys/Recover", props)
}

// Store finishes recovery: the new passkey replaces the old ones and the user is signed in.
func Store(r *web.Request) *web.Response {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}

	user, err := actions.FinishRecovery(r, services.From(r).WebAuthn, actions.SourceOf(r), body)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]string{"redirect": "/projects"})
}
