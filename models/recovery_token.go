package models

import "time"

type PasskeyRecoveryToken struct {
	ID             int64      `json:"id"`
	TokenHash      string     `json:"-"`
	UserID         int64      `json:"user_id"`
	IssuedByUserID *int64     `json:"issued_by_user_id"`
	ExpiresAt      time.Time  `json:"expires_at"`
	UsedAt         *time.Time `json:"used_at"`
	RevokedAt      *time.Time `json:"revoked_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}
