package actions

import (
	"context"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"

	"app/models"
	"app/policies"
)

func authorize(ctx context.Context, actor *models.User, ability auth.Ability[models.User]) error {
	return auth.AuthorizeFor(ctx, actor, ability)
}

// RegistrationMode reads the mode, falling back to invite_only when it is missing or unknown.
func RegistrationMode(ctx context.Context) (string, error) {
	values, err := db.Select[string](ctx, `select value from app_settings where "key" = ?`, models.SettingRegistrationMode)
	if err != nil || len(values) == 0 || values[0] != models.RegistrationOpenSignup {
		return models.RegistrationInviteOnly, err
	}

	return models.RegistrationOpenSignup, nil
}

func SetRegistrationMode(ctx context.Context, actor *models.User, mode string) error {
	if err := authorize(ctx, actor, policies.ManageSettings()); err != nil {
		return err
	}
	if mode != models.RegistrationInviteOnly && mode != models.RegistrationOpenSignup {
		return reject(422, "registration_mode", "Choose invite only or open signup.")
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		previous, err := RegistrationMode(ctx)
		if err != nil {
			return err
		}

		now := time.Now().UTC()
		res, err := db.Exec(ctx, `update app_settings set value = ?, updated_at = ? where "key" = ?`,
			mode, now, models.SettingRegistrationMode)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			if _, err := db.Exec(ctx, `insert into app_settings ("key", value, created_at, updated_at) values (?, ?, ?, ?)`,
				models.SettingRegistrationMode, mode, now, now); err != nil {
				return err
			}
		}

		return Record(ctx, Entry{
			Actor: actorID(actor), Action: "settings.registration_mode_changed", TargetType: "app_setting",
			TargetID: models.SettingRegistrationMode, Metadata: map[string]any{"from": previous, "to": mode},
		})
	})
}
