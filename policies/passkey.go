package policies

import (
	"context"

	"go.laravel.com/auth"

	"app/models"
)

func ManageOwnPasskeys() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return auth.Allow(user.IsActive())
	}
}

// DeleteOwnPasskey hides other people's passkeys behind a 404.
func DeleteOwnPasskey(passkey *models.Passkey) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		if !user.IsActive() || passkey.UserID != user.ID {
			return auth.DenyAsNotFound()
		}

		return nil
	}
}
