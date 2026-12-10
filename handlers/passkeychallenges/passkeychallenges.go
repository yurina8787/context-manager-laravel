package passkeychallenges

import (
	"go.laravel.com/auth"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/policies"
	"app/services"
)

type form struct {
	Name string `json:"name"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(100)))
}

// Store starts registering another passkey for the signed-in user.
func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageOwnPasskeys()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	creation, err := actions.BeginAddPasskey(r, services.From(r).WebAuthn, *models.CurrentUser(r), form.Name)
	if err != nil {
		return actions.Respond(err)
	}

	return web.JSON(creation)
}
