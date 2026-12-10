package passkeyregistrations

import (
	"io"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/services"
)

type inviteSummary struct {
	Email        string `json:"email"`
	RequiresCode bool   `json:"requiresCode"`
}

// Create shows the sign-up page, prefilled from a valid invitation link.
func Create(r *web.Request) *web.Response {
	token := r.URL.Query().Get("invite")

	var invite *inviteSummary
	if found, err := actions.FindUsableInvitation(r, token); err != nil {
		return web.Fail(err)
	} else if found != nil {
		invite = &inviteSummary{Email: found.Email, RequiresCode: found.VerificationCodeHash != nil}
	}

	mode, err := actions.RegistrationMode(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Passkeys/Register", inertia.Props{"inviteToken": token, "invite": invite, "registrationMode": mode})
}

// Store finishes registration. A user who still needs approval is not signed in.
func Store(r *web.Request) *web.Response {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}

	registered, err := actions.FinishRegistration(r, services.From(r).WebAuthn, actions.SourceOf(r), body)
	if err != nil {
		return web.Fail(err)
	}
	if registered.Pending {
		return web.JSON(map[string]any{"pending": true, "redirect": "/login?status=pending"})
	}
	if err := auth.Login(r, &registered.User, false); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"pending": false, "redirect": "/projects"})
}
