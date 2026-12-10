package adminsettings

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/policies"
)

func Edit(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageSettings()); err != nil {
		return web.Fail(err)
	}
	mode, err := actions.RegistrationMode(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Settings", inertia.Props{"registrationMode": mode})
}

type form struct {
	RegistrationMode string `json:"registration_mode"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.RegistrationMode, rule.Required))
}

func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageSettings()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.SetRegistrationMode(r, models.CurrentUser(r), form.RegistrationMode); err != nil {
		return actions.Respond(err)
	}

	return web.Back()
}
