package apiatlas

import (
	"go.laravel.com/web"

	"app/actions"
	"app/authguard"
	"app/models"
)

// Show returns the project's ContextAtlasSnapshot with its data and system ER layers.
func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	pat := authguard.PATFrom(r)
	if err := authguard.AuthorizePAT(r, pat, models.ScopeAtlasRead, 0); err != nil {
		return web.Fail(err)
	}
	project, err := actions.FindProject(r, user, r.PathValue("project"))
	if err != nil {
		return actions.Respond(err)
	}
	if err := authguard.AuthorizePAT(r, pat, models.ScopeAtlasRead, project.ID); err != nil {
		return web.Fail(err)
	}
	snapshot, err := actions.BuildProjectAtlas(r, user, &project)
	if err != nil {
		return actions.Respond(err)
	}

	return web.JSON(snapshot)
}
