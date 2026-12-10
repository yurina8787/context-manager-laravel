package models

import "time"

// Simulation is an AI proposal or mock-up that expires after a day unless a person promotes it to a Document.
type Simulation struct {
	ID                 int64      `json:"id"`
	ProjectID          int64      `json:"project_id"`
	Slug               string     `json:"slug"`
	Title              string     `json:"title"`
	Summary            string     `json:"summary"`
	Format             string     `json:"format" db:",default"`
	Body               string     `json:"body"`
	ExpiresAt          time.Time  `json:"expires_at"`
	PromotedDocumentID *int64     `json:"promoted_document_id"`
	PromotedAt         *time.Time `json:"promoted_at"`
	CreatedByUserID    int64      `json:"created_by_user_id"`
	CreatedByName      string     `json:"created_by_name"`
	UpdatedByUserID    int64      `json:"updated_by_user_id"`
	UpdatedByName      string     `json:"updated_by_name"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

func (Simulation) TableName() string { return "ephemeral_simulations" }
