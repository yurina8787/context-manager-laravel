package adminprojectsync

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

type form struct {
	GitExportPath string `json:"git_export_path"`
	GitBranch     string `json:"git_branch"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.GitExportPath, rule.Max(1024)),
		rule.Field(&f.GitBranch, rule.Max(200)),
	)
}

func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageProjects()); err != nil {
		return web.Fail(err)
	}
	project, err := model.FromRouteBy[models.Project](r, "project", "slug")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	err = actions.ConfigureProjectGitSync(r, models.CurrentUser(r), &project, actions.GitSyncConfigInput{
		GitExportPath: form.GitExportPath,
		GitBranch:     form.GitBranch,
	})
	if err != nil {
		return actions.Respond(err)
	}

	return web.Back()
}
