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

// UpdateComment lets only the comment's author edit its text (while still a member of the project),
// preventing moderators from rewriting another person's words under their name.
func UpdateComment(project *models.Project, comment *models.DocumentComment) auth.Ability[models.User] {
	member := inProject(project, models.ProjectOwner, models.ProjectEditor, models.ProjectViewer)

	return func(ctx context.Context, user *models.User) error {
		if err := member(ctx, user); err != nil {
			return err
		}
		if comment.CreatedByUserID == user.ID {
			return nil
		}

		return auth.Deny("Only the comment author can edit its text.")
	}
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
