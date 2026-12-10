package models

import "time"

type AuditLog struct {
	ID        int64     `json:"id"`
	UserID    *int64    `json:"user_id"`
	Event     string    `json:"event"`
	IP        *string   `json:"ip" db:"ip"`
	UserAgent *string   `json:"user_agent"`
	Metadata  *string   `json:"metadata"`
	CreatedAt time.Time `json:"created_at"`
}
