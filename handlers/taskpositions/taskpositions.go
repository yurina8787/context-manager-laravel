package taskpositions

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
	Status   string `json:"status"`
	Position int64  `json:"position"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Status, rule.Required, rule.In(models.TaskStatuses...)),
		rule.Field(&f.Position, rule.Required),
	)
}

// Update drops a task into a column at a position, the board's drag and drop.
func Update(r *web.Request) *web.Response {
	project, err := model.FromRouteBy[models.Project](r, "project", "slug")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ManageTask(&project)); err != nil {
		return web.Fail(err)
	}
	task, err := model.Query[models.Task]().Where("project_id", "=", project.ID).FromRoute(r, "task")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	tasks, err := actions.MoveTaskPosition(r, models.CurrentUser(r), &project, &task, form.Status, form.Position)
	if err != nil {
		return actions.Respond(err)
	}

	return web.JSON(map[string]any{"task": task, "tasks": tasks})
}
