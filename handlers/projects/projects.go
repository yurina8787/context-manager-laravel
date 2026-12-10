package projects

import (
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/policies"
)

type form struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	AccentColor string  `json:"accent_color"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(120)))
}

func (f *form) input() actions.ProjectInput {
	return actions.ProjectInput{Name: f.Name, Description: f.Description, AccentColor: f.AccentColor}
}

type summary struct {
	models.Project
	Role string `json:"role"`
}

func accessibleProjects(r *web.Request) ([]summary, error) {
	user := models.CurrentUser(r)

	memberships, err := model.Query[models.ProjectMember]().Where("user_id", "=", user.ID).Get(r)
	if err != nil {
		return nil, err
	}
	roles := make(map[int64]string, len(memberships))
	ids := make([]int64, 0, len(memberships))
	for _, membership := range memberships {
		roles[membership.ProjectID] = membership.Role
		ids = append(ids, membership.ProjectID)
	}

	query := model.Query[models.Project]().OrderBy("name")
	if all, err := auth.Can(r, policies.ViewAllProjects()); err != nil {
		return nil, err
	} else if !all {
		if len(ids) == 0 {
			query = query.Where("id", "=", 0)
		} else {
			query = query.WhereIn("id", ids)
		}
	}
	found, err := query.Get(r)
	if err != nil {
		return nil, err
	}

	projects := make([]summary, 0, len(found))
	for _, project := range found {
		role := roles[project.ID]
		if role == "" {
			role = "admin"
		}
		projects = append(projects, summary{Project: project, Role: role})
	}

	return projects, nil
}

// Index lists the projects the user may see: all of them for an administrator, otherwise their own.
func Index(r *web.Request) *web.Response {
	projects, err := accessibleProjects(r)
	if err != nil {
		return web.Fail(err)
	}

	canCreate, err := auth.Can(r, policies.CreateProject())
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Projects/Index", inertia.Props{"projects": projects, "canCreate": canCreate})
}

func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.CreateProject()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	project, err := actions.CreateProject(r, models.CurrentUser(r), form.input())
	if err != nil {
		return actions.Respond(err)
	}

	return web.Redirect("/projects/" + project.Slug)
}

type memberView struct {
	ID     int64  `json:"id"`
	UserID int64  `json:"user_id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Role   string `json:"role"`
}

func Show(r *web.Request) *web.Response {
	project, err := model.FromRouteBy[models.Project](r, "project", "slug")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ViewProject(&project)); err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	projectsList, err := accessibleProjects(r)
	if err != nil {
		return web.Fail(err)
	}
	docs, err := actions.ListProjectDocuments(r, user, &project)
	if err != nil {
		return actions.Respond(err)
	}
	if docs == nil {
		docs = []models.Document{}
	}
	snapshot, err := actions.BuildProjectAtlas(r, user, &project)
	if err != nil {
		return actions.Respond(err)
	}
	sims, err := actions.ListActiveSimulations(r, user, &project)
	if err != nil {
		return actions.Respond(err)
	}
	if sims == nil {
		sims = []models.Simulation{}
	}
	members, err := membersOf(r, project)
	if err != nil {
		return web.Fail(err)
	}

	can := map[string]bool{}
	for name, ability := range map[string]auth.Ability[models.User]{
		"manage":            policies.ManageProject(&project),
		"manageMembers":     policies.ManageProjectMembers(&project),
		"editContent":       policies.EditProjectContent(&project),
		"promoteSimulation": policies.PromoteSimulation(&project),
		"syncGit":           policies.SyncProject(&project),
		"admin":             policies.ManageSettings(),
	} {
		if can[name], err = auth.Can(r, ability); err != nil {
			return web.Fail(err)
		}
	}

	hasGitSync := project.GitExportPath != nil && strings.TrimSpace(*project.GitExportPath) != ""

	return inertia.Render("Projects/Show", inertia.Props{
		"project":     project,
		"projects":    projectsList,
		"documents":   docs,
		"atlas":       snapshot,
		"simulations": sims,
		"members":     members,
		"can":         can,
		"hasGitSync":  hasGitSync,
	})
}

func membersOf(r *web.Request, project models.Project) ([]memberView, error) {
	rows, err := model.Query[models.ProjectMember]().Where("project_id", "=", project.ID).OrderBy("id").Get(r)
	if err != nil {
		return nil, err
	}

	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.UserID)
	}
	users := map[int64]models.User{}
	if len(ids) > 0 {
		found, err := model.Query[models.User]().WhereIn("id", ids).Get(r)
		if err != nil {
			return nil, err
		}
		for _, user := range found {
			users[user.ID] = user
		}
	}

	members := make([]memberView, 0, len(rows))
	for _, row := range rows {
		user := users[row.UserID]
		members = append(members, memberView{ID: row.ID, UserID: row.UserID, Name: user.Name, Email: user.Email, Role: row.Role})
	}

	return members, nil
}

func Update(r *web.Request) *web.Response {
	project, err := model.FromRouteBy[models.Project](r, "project", "slug")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.ManageProject(&project)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.UpdateProject(r, models.CurrentUser(r), &project, form.input()); err != nil {
		return actions.Respond(err)
	}

	return web.Back()
}
