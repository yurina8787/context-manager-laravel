package models

import "time"

type Passkey struct {
	ID           int64      `json:"id"`
	UserID       int64      `json:"user_id"`
	CredentialID []byte     `json:"-" db:"credential_id"`
	Credential   string     `json:"-"`
	SignCount    int64      `json:"sign_count"`
	Transports   string     `json:"transports"`
	Name         string     `json:"name"`
	LastUsedAt   *time.Time `json:"last_used_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}
