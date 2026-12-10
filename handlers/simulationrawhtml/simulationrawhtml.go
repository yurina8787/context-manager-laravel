package simulationrawhtml

import (
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// sandboxPolicy matches documentrawhtml so ephemeral HTML proposals stay isolated in an opaque origin.
const sandboxPolicy = "sandbox allow-scripts; default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; " +
	"img-src data:; font-src data:; connect-src 'none'; form-action 'none'; base-uri 'none'; frame-ancestors 'self'"

// Show serves an active html simulation in isolation for a sandboxed iframe.
func Show(r *web.Request) *web.Response {
	project, err := model.FromRouteBy[models.Project](r, "project", "slug")
	if err != nil {
		return web.Fail(err)
	}
	id, err := r.PathInt("simulation")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	sim, err := actions.GetSimulation(r, models.CurrentUser(r), &project, id)
	if err != nil {
		return actions.Respond(err)
	}
	if sim.Format != models.FormatHTML {
		return web.Abort(http.StatusNotFound)
	}

	return web.HTML(sim.Body).
		WithHeader("Content-Security-Policy", sandboxPolicy).
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Referrer-Policy", "no-referrer").
		WithHeader("Cache-Control", "no-store")
}
