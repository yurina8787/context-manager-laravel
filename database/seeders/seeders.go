package seeders

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
)

var All = []laravel.Seeder{
	{Name: "database", Run: database, WithoutEvents: true},
}

func database(ctx context.Context) error {
	if _, err := factories.User.Create(ctx, func(user *models.User) {
		user.Name = "Test User"
		user.Email = "test@example.com"
	}); err != nil {
		return err
	}

	password, err := hash.Make(ctx, "admin-password")
	if err != nil {
		return err
	}
	admin := models.User{Name: "Admin", Email: "admin@example.com", Password: password}
	if err := model.Create(ctx, &admin); err != nil {
		return err
	}

	return models.SetRegistrationMode(ctx, models.RegistrationInviteOnly)
}
