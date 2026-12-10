package passkeyregistrationchallenges

import (
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
)

type form struct {
	Name             string `json:"name"`
	Email            string `json:"email" transform:"lowercase"`
	InviteToken      string `json:"invite_token"`
	VerificationCode string `json:"verification_code"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, model.Unique[models.User]()),
	)
}

// Store starts a registration ceremony. The registration gate's first stage runs inside the action.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	creation, err := actions.BeginRegistration(r, services.From(r).WebAuthn, actions.SourceOf(r), actions.RegistrationInput{
		Name: form.Name, Email: form.Email, InviteToken: form.InviteToken, VerificationCode: form.VerificationCode,
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(creation)
}
