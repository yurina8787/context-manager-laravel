package policies

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/model"

	"app/models"
)

// projectRole returns the user's role in the project, "" when they are not a member.
func projectRole(ctx context.Context, user *models.User, project *models.Project) (string, error) {
	roles, err := model.Query[models.ProjectMember]().
		Where("project_id", "=", project.ID).
		Where("user_id", "=", user.ID).
		Pluck[string](ctx, "role")
	if err != nil || len(roles) == 0 {
		return "", err
	}

	return roles[0], nil
}

// inProject allows an admin or a member whose role is one of roles. Everyone else
// gets a 404 when they are not a member at all, and a 403 when their role is too low.
func inProject(project *models.Project, roles ...string) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		if !user.IsActive() {
			return auth.DenyAsNotFound()
		}
		if isAdmin(user) {
			return nil
		}

		role, err := projectRole(ctx, user, project)
		if err != nil {
			return err
		}
		if role == "" {
			return auth.DenyAsNotFound()
		}

		for _, allowed := range roles {
			if role == allowed {
				return nil
			}
		}

		return auth.Deny("You do not have permission to do that in this project.")
	}
}

func ViewProject(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner, models.ProjectEditor, models.ProjectViewer)
}

// CreateProject lets every active user start a project; the creator becomes its owner.
func CreateProject() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return auth.Allow(user.IsActive())
	}
}

func ManageProject(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner)
}

func ManageProjectMembers(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner)
}

func EditProjectContent(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner, models.ProjectEditor)
}

// ViewAllProjects lets administrators list every project, members only their own.
func ViewAllProjects() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return auth.Allow(isAdmin(user))
	}
}

// ListProjects lets every active user list the projects they may see.
func ListProjects() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return auth.Allow(user.IsActive())
	}
}
