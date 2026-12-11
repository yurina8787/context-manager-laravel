package apiatlas

import (
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Show returns the project's ContextAtlasSnapshot with its data and system ER layers.
func Show(r *web.Request) *web.Response {
	project, err := actions.FindTokenProject(r, models.ScopeAtlasRead, r.PathValue("project"))
	if err != nil {
		return actions.Respond(err)
	}
	snapshot, err := actions.BuildProjectAtlas(r, models.CurrentUser(r), &project)
	if err != nil {
		return actions.Respond(err)
	}

	return web.JSON(snapshot)
}
