package adminprojects

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/policies"
)

type projectRow struct {
	models.Project
	GitExportPath *string `json:"git_export_path"`
	GitBranch     *string `json:"git_branch"`
}

type memberView struct {
	ID     int64  `json:"id"`
	UserID int64  `json:"user_id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Role   string `json:"role"`
}

type userOption struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	Status     string `json:"status"`
	SystemRole string `json:"system_role"`
}

func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageProjects()); err != nil {
		return web.Fail(err)
	}

	found, err := model.Query[models.Project]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	allUsers, err := model.Query[models.User]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	allMembers, err := model.Query[models.ProjectMember]().OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	userByID := make(map[int64]models.User, len(allUsers))
	users := make([]userOption, 0, len(allUsers))
	for _, u := range allUsers {
		userByID[u.ID] = u
		users = append(users, userOption{
			ID: u.ID, Name: u.Name, Email: u.Email, Status: u.Status, SystemRole: u.SystemRole,
		})
	}

	membersByProject := make(map[int64][]memberView, len(found))
	for _, p := range found {
		membersByProject[p.ID] = []memberView{}
	}
	for _, m := range allMembers {
		u := userByID[m.UserID]
		membersByProject[m.ProjectID] = append(membersByProject[m.ProjectID], memberView{
			ID: m.ID, UserID: m.UserID, Name: u.Name, Email: u.Email, Role: m.Role,
		})
	}

	projects := make([]projectRow, 0, len(found))
	for _, p := range found {
		projects = append(projects, projectRow{
			Project:       p,
			GitExportPath: p.GitExportPath,
			GitBranch:     p.GitBranch,
		})
	}

	return inertia.Render("Admin/Projects", inertia.Props{
		"projects":                projects,
		"membersByProject":        membersByProject,
		"users":                   users,
		"gitExportRootConfigured": actions.GitExportRootConfigured(),
	})
}
