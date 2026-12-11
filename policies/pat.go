package policies

import (
	"context"

	"go.laravel.com/auth"

	"app/models"
)

// IssuePAT lets every active user create tokens for themselves.
func IssuePAT() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return auth.Allow(user.IsActive())
	}
}

// ManageOwnPAT lets the token's owner, or an administrator, revoke it. Anyone else sees a 404.
func ManageOwnPAT(pat *models.PersonalAccessToken) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		if isAdmin(user) || (user.IsActive() && pat.UserID == user.ID) {
			return nil
		}

		return auth.DenyAsNotFound()
	}
}
