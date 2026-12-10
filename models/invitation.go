package models

import "time"

type Invitation struct {
	ID              int64      `json:"id"`
	TokenHash       string     `json:"-"`
	Email           *string    `json:"email"`
	CreatedByUserID *int64     `json:"created_by_user_id"`
	ExpiresAt       time.Time  `json:"expires_at"`
	UsedAt          *time.Time `json:"used_at"`
	UsedByUserID    *int64     `json:"used_by_user_id"`
	RevokedAt       *time.Time `json:"revoked_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}
