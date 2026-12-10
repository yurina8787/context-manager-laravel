package projectgithubconfigs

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
	GitHubRepo string `json:"github_repo"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.GitHubRepo, rule.Max(200)))
}

// Update sets or clears the GitHub repository whose issues and pull requests feed the board.
func Update(r *web.Request) *web.Response {
	project, err := model.FromRouteBy[models.Project](r, "project", "slug")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ConfigureGitHubSync(&project)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.ConfigureProjectGitHubRepo(r, models.CurrentUser(r), &project, form.GitHubRepo); err != nil {
		return actions.Respond(err)
	}

	return web.JSON(map[string]any{"github_repo": project.GitHubRepo})
}
