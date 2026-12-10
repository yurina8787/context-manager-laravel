package models

import "time"

const (
	RegistrationInviteOnly = "invite_only"
	RegistrationOpenSignup = "open_signup"

	SettingRegistrationMode = "registration_mode"
)

type AppSetting struct {
	ID        int64     `json:"id"`
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
