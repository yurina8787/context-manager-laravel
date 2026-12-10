package models

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

const (
	RegistrationInviteOnly = "invite_only"
	RegistrationOpenSignup = "open_signup"
)

type Setting struct {
	ID    int64  `json:"id"`
	Key   string `json:"key"`
	Value string `json:"value"`
}

func RegistrationMode(ctx context.Context) (string, error) {
	setting, err := model.Query[Setting]().WhereEq("key", "registration_mode").First(ctx)
	if db.IsNotFound(err) {
		return RegistrationInviteOnly, nil
	}
	if err != nil {
		return "", err
	}

	return setting.Value, nil
}

func SetRegistrationMode(ctx context.Context, mode string) error {
	setting, err := model.Query[Setting]().WhereEq("key", "registration_mode").First(ctx)
	if db.IsNotFound(err) {
		return model.Create(ctx, &Setting{Key: "registration_mode", Value: mode})
	}
	if err != nil {
		return err
	}

	return model.Update(ctx, &setting, db.Values{"value": mode})
}
