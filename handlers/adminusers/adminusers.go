package adminusers

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/policies"
)

func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageUsers()); err != nil {
		return web.Fail(err)
	}
	users, err := model.Query[models.User]().OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Users", inertia.Props{"users": users})
}

type form struct {
	SystemRole *string `json:"system_role"`
	Status     *string `json:"status"`
}

// Update approves, suspends or reactivates a user, or changes their system role.
func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageUsers()); err != nil {
		return web.Fail(err)
	}
	target, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := actions.UpdateUser(r, models.CurrentUser(r), target, actions.UserChange{SystemRole: form.SystemRole, Status: form.Status}); err != nil {
		return actions.Respond(err)
	}

	return web.Back()
}
