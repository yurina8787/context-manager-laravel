package simulations

import (
	"net/http"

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
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Format  string `json:"format"`
	Body    string `json:"body"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Slug, rule.Required, rule.Max(120)),
		rule.Field(&f.Title, rule.Required, rule.Max(200)),
		rule.Field(&f.Body, rule.Required, rule.Max(actions.MaxDocumentBodyChars)),
	)
}

func projectOf(r *web.Request) (models.Project, error) {
	return model.FromRouteBy[models.Project](r, "project", "slug")
}

// simulationOf finds the live simulation named by the route. A failure comes back as the response to send.
func simulationOf(r *web.Request, project *models.Project) (models.Simulation, *web.Response) {
	id, err := r.PathInt("simulation")
	if err != nil {
		return models.Simulation{}, web.Abort(http.StatusNotFound)
	}
	sim, err := actions.GetSimulation(r, models.CurrentUser(r), project, id)
	if err != nil {
		return models.Simulation{}, actions.Respond(err)
	}

	return sim, nil
}

func Index(r *web.Request) *web.Response {
	project, err := projectOf(r)
	if err != nil {
		return web.Fail(err)
	}
	sims, err := actions.ListActiveSimulations(r, models.CurrentUser(r), &project)
	if err != nil {
		return actions.Respond(err)
	}

	return web.JSON(map[string]any{"simulations": sims})
}

func Show(r *web.Request) *web.Response {
	project, err := projectOf(r)
	if err != nil {
		return web.Fail(err)
	}
	sim, res := simulationOf(r, &project)
	if res != nil {
		return res
	}

	return web.JSON(map[string]any{"simulation": sim})
}

func Store(r *web.Request) *web.Response {
	project, err := projectOf(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.CreateSimulation(&project)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	sim, err := actions.CreateSimulation(r, models.CurrentUser(r), &project, actions.SimulationInput{
		Slug: form.Slug, Title: form.Title, Summary: form.Summary, Format: form.Format, Body: form.Body,
	})
	if err != nil {
		return actions.Respond(err)
	}

	return web.Created(map[string]any{"simulation": sim})
}

func Destroy(r *web.Request) *web.Response {
	project, err := projectOf(r)
	if err != nil {
		return web.Fail(err)
	}
	sim, res := simulationOf(r, &project)
	if res != nil {
		return res
	}
	if err := actions.DeleteSimulation(r, models.CurrentUser(r), &project, &sim); err != nil {
		return actions.Respond(err)
	}

	return web.NoContent()
}
