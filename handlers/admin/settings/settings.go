package settings

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type UpdateSettings struct {
	RegistrationMode string `json:"registration_mode"`
}

func (UpdateSettings) Authorize(r *web.Request) error {
	return auth.Authenticated(r)
}

func (f *UpdateSettings) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.RegistrationMode, rule.Required, rule.In(models.RegistrationInviteOnly, models.RegistrationOpenSignup)),
	)
}

func Show(r *web.Request) *web.Response {
	mode, err := models.RegistrationMode(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Settings", inertia.Props{"registrationMode": mode})
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[UpdateSettings]()
	if err != nil {
		return web.Fail(err)
	}

	if err := models.SetRegistrationMode(r, form.RegistrationMode); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
