// Package policies is the single place where authorization is decided. It depends
// only on models and the framework, so handlers, actions and commands may all call it.
package policies

import (
	"context"

	"go.laravel.com/auth"

	"app/models"
)

func isActive(user *models.User) bool {
	return user.Status == models.StatusActive && user.SuspendedAt == nil
}

func isAdmin(user *models.User) bool {
	return isActive(user) && user.SystemRole == models.RoleAdmin
}

func adminOnly() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return auth.Allow(isAdmin(user))
	}
}

func ManageSettings() auth.Ability[models.User]       { return adminOnly() }
func ManageProjects() auth.Ability[models.User]       { return adminOnly() }
func ManageUsers() auth.Ability[models.User]          { return adminOnly() }
func ManageInvitations() auth.Ability[models.User]    { return adminOnly() }
func IssuePasskeyRecovery() auth.Ability[models.User] { return adminOnly() }
func ViewAuditLogs() auth.Ability[models.User]        { return adminOnly() }
