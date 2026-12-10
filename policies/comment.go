package policies

import (
	"context"

	"go.laravel.com/auth"

	"app/models"
)

func ViewComments(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner, models.ProjectEditor, models.ProjectViewer)
}

func CreateComment(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner, models.ProjectEditor, models.ProjectViewer)
}

// UpdateComment lets an author who still belongs to the project edit their own comment,
// and editors and owners edit anyone's.
func UpdateComment(project *models.Project, comment *models.DocumentComment) auth.Ability[models.User] {
	return authorOrModerator(project, comment)
}

func DeleteComment(project *models.Project, comment *models.DocumentComment) auth.Ability[models.User] {
	return authorOrModerator(project, comment)
}

func ResolveComment(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner, models.ProjectEditor)
}

func authorOrModerator(project *models.Project, comment *models.DocumentComment) auth.Ability[models.User] {
	member := inProject(project, models.ProjectOwner, models.ProjectEditor, models.ProjectViewer)
	moderator := inProject(project, models.ProjectOwner, models.ProjectEditor)

	return func(ctx context.Context, user *models.User) error {
		if err := member(ctx, user); err != nil {
			return err
		}
		if comment.CreatedByUserID == user.ID {
			return nil
		}

		return moderator(ctx, user)
	}
}
