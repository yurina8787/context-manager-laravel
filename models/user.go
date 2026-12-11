package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
)

const (
	RoleAdmin  = "admin"
	RoleMember = "member"

	StatusActive    = "active"
	StatusPending   = "pending"
	StatusSuspended = "suspended"
)

type User struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Email           string     `json:"email"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	Password        *string    `json:"-"`
	RememberToken   *string    `json:"-"`
	SystemRole      string     `json:"system_role" db:",default"`
	Status          string     `json:"status" db:",default"`
	WebAuthnHandle  *string    `json:"-" db:"webauthn_handle"`
	SuspendedAt     *time.Time `json:"suspended_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// IsActive is ActiveUsers for a user already loaded: active and not suspended.
func (u User) IsActive() bool {
	return u.Status == StatusActive && u.SuspendedAt == nil
}

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

// AuthPassword is empty for every account: sign-in is by passkey only.
func (u User) AuthPassword() string {
	if u.Password == nil {
		return ""
	}

	return *u.Password
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}
