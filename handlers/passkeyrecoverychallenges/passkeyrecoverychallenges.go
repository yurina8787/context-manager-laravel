package passkeyrecoverychallenges

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/services"
)

type form struct {
	Token string `json:"token"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Token, rule.Required))
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	creation, err := actions.BeginRecovery(r, services.From(r).WebAuthn, actions.SourceOf(r), form.Token)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(creation)
}
