package passkeys

import (
	"io"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/policies"
	"app/services"
)

func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageOwnPasskeys()); err != nil {
		return web.Fail(err)
	}

	passkeys, err := model.Query[models.Passkey]().Where("user_id", "=", models.CurrentUser(r).ID).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Settings/Passkeys", inertia.Props{"passkeys": passkeys})
}

// Store finishes adding a passkey that BeginAddPasskey started.
func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageOwnPasskeys()); err != nil {
		return web.Fail(err)
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}

	passkey, err := actions.FinishAddPasskey(r, services.From(r).WebAuthn, actions.SourceOf(r), *models.CurrentUser(r), body)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(passkey)
}

type renameForm struct {
	Name string `json:"name"`
}

func (f *renameForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(100)))
}

func Update(r *web.Request) *web.Response {
	passkey, err := model.FromRoute[models.Passkey](r, "passkey")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.DeleteOwnPasskey(&passkey)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[renameForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.RenamePasskey(r, *models.CurrentUser(r), &passkey, form.Name); err != nil {
		return actions.Respond(err)
	}

	return web.Back()
}

// Destroy removes a passkey, but never the user's last one.
func Destroy(r *web.Request) *web.Response {
	passkey, err := model.FromRoute[models.Passkey](r, "passkey")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.DeleteOwnPasskey(&passkey)); err != nil {
		return web.Fail(err)
	}
	if err := actions.DeletePasskey(r, *models.CurrentUser(r), &passkey); err != nil {
		return actions.Respond(err)
	}

	return web.Back()
}
