package projectsyncs

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Store queues an export of the project's documents to its git directory.
func Store(r *web.Request) *web.Response {
	project, err := model.FromRouteBy[models.Project](r, "project", "slug")
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.RequestProjectSync(r, models.CurrentUser(r), &project); err != nil {
		return actions.Respond(err)
	}

	return web.JSON(map[string]any{"queued": true}).WithStatus(202)
}
