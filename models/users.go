package models

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/model"
)

// Users keeps pending and suspended accounts out of every authentication path
// (web sessions, request guards and MCP), whatever their credentials.
type Users struct {
	auth.ModelUsers[User]
}

func activeUsers() *model.Builder[User] {
	return model.Query[User]().Where("status", "=", StatusActive).WhereNull("suspended_at")
}

func (Users) Find(ctx context.Context, id string) (*User, error) {
	user, err := activeUsers().Find(ctx, id)

	return auth.Found(&user, err)
}

func (Users) FindForLogin(ctx context.Context, email string) (*User, error) {
	user, err := activeUsers().Where("email", "=", email).First(ctx)

	return auth.Found(&user, err)
}
