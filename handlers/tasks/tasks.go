package tasks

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
	Title          string  `json:"title"`
	Description    string  `json:"description"`
	Status         string  `json:"status"`
	LinkedDocID    *int64  `json:"linked_doc_id"`
	LinkedNode     *string `json:"linked_node"`
	AssigneeUserID *int64  `json:"assignee_user_id"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(200)),
		rule.Field(&f.Description, rule.Max(20000)),
		rule.Field(&f.Status, rule.In(models.TaskStatuses...)),
		rule.Field(&f.LinkedNode, rule.Max(200)),
	)
}

func (f *form) input() actions.TaskInput {
	return actions.TaskInput{
		Title: f.Title, Description: f.Description, Status: f.Status,
		LinkedDocID: f.LinkedDocID, LinkedNode: f.LinkedNode, AssigneeUserID: f.AssigneeUserID,
	}
}

// projectFor finds the route's project and refuses anyone the ability does not allow, before the
// request body is looked at, so outsiders learn nothing about the project.
func projectFor(r *web.Request, ability func(*models.Project) auth.Ability[models.User]) (models.Project, *web.Response) {
	project, err := model.FromRouteBy[models.Project](r, "project", "slug")
	if err != nil {
		return project, web.Fail(err)
	}
	if err := auth.Authorize(r, ability(&project)); err != nil {
		return project, web.Fail(err)
	}

	return project, nil
}

func taskOf(r *web.Request, project *models.Project) (models.Task, error) {
	return model.Query[models.Task]().Where("project_id", "=", project.ID).FromRoute(r, "task")
}

func Index(r *web.Request) *web.Response {
	project, res := projectFor(r, policies.ViewTask)
	if res != nil {
		return res
	}
	tasks, err := actions.ListProjectTasks(r, models.CurrentUser(r), &project)
	if err != nil {
		return actions.Respond(err)
	}

	return web.JSON(map[string]any{"tasks": tasks})
}

func Store(r *web.Request) *web.Response {
	project, res := projectFor(r, policies.ManageTask)
	if res != nil {
		return res
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	task, err := actions.CreateTask(r, models.CurrentUser(r), &project, form.input())
	if err != nil {
		return actions.Respond(err)
	}

	return web.Created(map[string]any{"task": task})
}

func Update(r *web.Request) *web.Response {
	project, res := projectFor(r, policies.ManageTask)
	if res != nil {
		return res
	}
	task, err := taskOf(r, &project)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.UpdateTask(r, models.CurrentUser(r), &project, &task, form.input()); err != nil {
		return actions.Respond(err)
	}

	return web.JSON(map[string]any{"task": task})
}

func Destroy(r *web.Request) *web.Response {
	project, res := projectFor(r, policies.ManageTask)
	if res != nil {
		return res
	}
	task, err := taskOf(r, &project)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.DeleteTask(r, models.CurrentUser(r), &project, &task); err != nil {
		return actions.Respond(err)
	}

	return web.NoContent()
}
