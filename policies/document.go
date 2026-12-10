package policies

import (
	"go.laravel.com/auth"

	"app/models"
)

func ViewDocument(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner, models.ProjectEditor, models.ProjectViewer)
}

func UpsertDocument(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner, models.ProjectEditor)
}

func DeleteDocument(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner, models.ProjectEditor)
}

func ViewSimulation(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner, models.ProjectEditor, models.ProjectViewer)
}

func CreateSimulation(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner, models.ProjectEditor)
}

func PromoteSimulation(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner, models.ProjectEditor)
}

func SyncProject(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner, models.ProjectEditor)
}

func DeleteSimulation(project *models.Project) auth.Ability[models.User] {
	return inProject(project, models.ProjectOwner, models.ProjectEditor)
}
