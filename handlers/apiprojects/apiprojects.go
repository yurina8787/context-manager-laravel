package apiprojects

import (
	"go.laravel.com/web"

	"app/actions"
	"app/authguard"
	"app/models"
)

// Index lists the projects both the token and its owner can read.
func Index(r *web.Request) *web.Response {
	pat := authguard.PATFrom(r)
	if err := authguard.AuthorizePAT(r, pat, models.ScopeAtlasRead, 0); err != nil {
		return web.Fail(err)
	}
	projects, err := actions.ListViewableProjects(r, models.CurrentUser(r))
	if err != nil {
		return actions.Respond(err)
	}

	reachable := make([]models.Project, 0, len(projects))
	for _, project := range projects {
		if pat.AllowsProject(project.ID) {
			reachable = append(reachable, project)
		}
	}

	return web.JSON(map[string]any{"projects": reachable})
}
