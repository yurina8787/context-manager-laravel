package projectmembers

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/policies"
)

type storeForm struct {
	Email string `json:"email" transform:"lowercase"`
	Role  string `json:"role"`
}

func (f *storeForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Role, rule.Required),
	)
}

type updateForm struct {
	Role string `json:"role"`
}

func (f *updateForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Role, rule.Required))
}

func projectOf(r *web.Request) (models.Project, error) {
	project, err := model.FromRouteBy[models.Project](r, "project", "slug")
	if err != nil {
		return project, err
	}

	return project, auth.Authorize(r, policies.ManageProjectMembers(&project))
}

func Store(r *web.Request) *web.Response {
	project, err := projectOf(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[storeForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := actions.AddProjectMember(r, models.CurrentUser(r), &project, actions.MemberInput{Email: form.Email, Role: form.Role}); err != nil {
		return actions.Respond(err)
	}

	return web.Back()
}

func Update(r *web.Request) *web.Response {
	project, err := projectOf(r)
	if err != nil {
		return web.Fail(err)
	}
	member, err := model.FromRoute[models.ProjectMember](r, "member")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[updateForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.ChangeProjectMemberRole(r, models.CurrentUser(r), &project, &member, form.Role); err != nil {
		return actions.Respond(err)
	}

	return web.Back()
}

func Destroy(r *web.Request) *web.Response {
	project, err := projectOf(r)
	if err != nil {
		return web.Fail(err)
	}
	member, err := model.FromRoute[models.ProjectMember](r, "member")
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.RemoveProjectMember(r, models.CurrentUser(r), &project, &member); err != nil {
		return actions.Respond(err)
	}

	return web.Back()
}
