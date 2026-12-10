package models

import "time"

// DocumentComment is a human note anchored to a whole document or to one node of its diagrams.
type DocumentComment struct {
	ID               int64      `json:"id"`
	ProjectID        int64      `json:"project_id"`
	DocumentID       int64      `json:"document_id"`
	AnchorNode       *string    `json:"anchor_node"`
	Body             string     `json:"body"`
	ResolvedAt       *time.Time `json:"resolved_at"`
	ResolvedByUserID *int64     `json:"resolved_by_user_id"`
	CreatedByUserID  int64      `json:"created_by_user_id"`
	CreatedByName    string     `json:"created_by_name"`
	UpdatedByUserID  int64      `json:"updated_by_user_id"`
	UpdatedByName    string     `json:"updated_by_name"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}
