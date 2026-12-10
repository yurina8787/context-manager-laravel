package policies

import (
	"go.laravel.com/auth"

	"app/models"
)

func ViewTask(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner, models.ProjectEditor, models.ProjectViewer)
}

// ManageTask covers creating, editing, moving, linking and deleting tasks.
func ManageTask(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner, models.ProjectEditor)
}

// ConfigureGitHubSync chooses which repository feeds the board, so only owners and admins may.
func ConfigureGitHubSync(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner)
}

// SyncGitHubTasks lets editors refresh the board from the repository an owner configured.
func SyncGitHubTasks(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner, models.ProjectEditor)
}
