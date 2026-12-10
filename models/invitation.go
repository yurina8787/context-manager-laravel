package models

import "time"

type Invitation struct {
	ID                   int64      `json:"id"`
	TokenHash            string     `json:"-"`
	Email                string     `json:"email"`
	SystemRole           string     `json:"system_role" db:",default"`
	DefaultProjectID     *int64     `json:"default_project_id"`
	DefaultProjectRole   *string    `json:"default_project_role"`
	RequireApproval      bool       `json:"require_approval" db:",default"`
	VerificationCodeHash *string    `json:"-"`
	InvitedByUserID      *int64     `json:"invited_by_user_id"`
	ExpiresAt            time.Time  `json:"expires_at"`
	UsedAt               *time.Time `json:"used_at"`
	UsedByUserID         *int64     `json:"used_by_user_id"`
	RevokedAt            *time.Time `json:"revoked_at"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

// State names where the invitation is in its life: pending, used, revoked or expired.
func (i Invitation) State(now time.Time) string {
	switch {
	case i.UsedAt != nil:
		return "used"
	case i.RevokedAt != nil:
		return "revoked"
	case !i.ExpiresAt.After(now):
		return "expired"
	default:
		return "pending"
	}
}
