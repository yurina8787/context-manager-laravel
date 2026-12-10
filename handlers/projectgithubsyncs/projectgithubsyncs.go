package projectgithubsyncs

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Store queues a refresh of the project's task board from GitHub.
func Store(r *web.Request) *web.Response {
	project, err := model.FromRouteBy[models.Project](r, "project", "slug")
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.RequestGitHubTasksSync(r, models.CurrentUser(r), &project); err != nil {
		return actions.Respond(err)
	}

	return web.JSON(map[string]any{"queued": true}).WithStatus(202)
}
