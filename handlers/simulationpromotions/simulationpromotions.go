package simulationpromotions

import (
	"time"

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
	Slug              string     `json:"slug"`
	Category          string     `json:"category"`
	Status            string     `json:"status"`
	Tags              []string   `json:"tags"`
	Evidence          []string   `json:"evidence"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Slug, rule.Required, rule.Max(120)))
}

// Store promotes a simulation to a formal document once a person supplies its evidence.
func Store(r *web.Request) *web.Response {
	project, err := model.FromRouteBy[models.Project](r, "project", "slug")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.PromoteSimulation(&project)); err != nil {
		return web.Fail(err)
	}
	// An expired simulation is found here so that promoting it is refused with a conflict.
	sim, err := model.Query[models.Simulation]().Where("project_id", "=", project.ID).FromRoute(r, "simulation")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	result, err := actions.PromoteSimulation(r, models.CurrentUser(r), &project, &sim, actions.PromoteInput{
		Slug: form.Slug, Category: form.Category, Status: form.Status, Tags: form.Tags, Evidence: form.Evidence,
		ExpectedUpdatedAt: form.ExpectedUpdatedAt,
	})
	if err != nil {
		return actions.Respond(err)
	}

	return web.Created(map[string]any{"document": result.Document, "simulation": sim})
}
