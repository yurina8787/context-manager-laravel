package policies

import (
	"context"
	"database/sql"
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/model"

	"app/authguard"
	"app/models"
)

func ListProjects() auth.Ability[models.User] {
	return func(ctx context.Context, _ *models.User) error {
		if pat := authguard.CurrentToken(ctx); pat != nil {
			if !pat.HasScope(models.ScopeAtlasRead) {
				return auth.Deny("PAT missing required scope: " + models.ScopeAtlasRead)
			}
		}

		return nil
	}
}

func ViewProject(project *models.Project) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		if err := checkPAT(ctx, models.ScopeAtlasRead, project.ID); err != nil {
			return err
		}
		if user.IsAdmin() {
			return nil
		}

		exists, err := model.Query[models.ProjectMember]().
			WhereEq("project_id", project.ID).
			WhereEq("user_id", user.ID).
			Exists(ctx)
		if err != nil {
			return err
		}
		if !exists {
			return auth.Deny("You are not a member of this project.")
		}

		return nil
	}
}

func UpsertDocument(project *models.Project) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		if err := checkPAT(ctx, models.ScopeDocsWrite, project.ID); err != nil {
			return err
		}
		if user.IsAdmin() {
			return nil
		}

		member, err := model.Query[models.ProjectMember]().
			WhereEq("project_id", project.ID).
			WhereEq("user_id", user.ID).
			First(ctx)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return auth.Deny("You are not a member of this project.")
			}

			return err
		}
		if !member.CanWrite() {
			return auth.Deny("Project editor or owner role is required to write documents.")
		}

		return nil
	}
}

func checkPAT(ctx context.Context, requiredScope string, projectID int64) error {
	pat := authguard.CurrentToken(ctx)
	if pat == nil {
		return nil
	}
	if !pat.HasScope(requiredScope) {
		return auth.Deny("PAT missing required scope: " + requiredScope)
	}
	if !pat.AllowsProject(projectID) {
		return auth.Deny("PAT is not authorized for this project.")
	}

	return nil
}
