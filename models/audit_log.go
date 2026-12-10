package models

import (
	"time"

	"go.laravel.com/db"
)

// AuditLog is append-only: nothing in the application updates or deletes a row.
type AuditLog struct {
	ID          int64                   `json:"id"`
	ActorUserID *int64                  `json:"actor_user_id"`
	Action      string                  `json:"action"`
	TargetType  string                  `json:"target_type"`
	TargetID    string                  `json:"target_id"`
	Metadata    db.JSON[map[string]any] `json:"metadata"`
	CreatedAt   time.Time               `json:"created_at"`
}
