package models

import (
	"time"

	"go.laravel.com/db"
)

const (
	FormatMarkdown = "markdown"
	FormatHTML     = "html"

	DocumentDraft      = "draft"
	DocumentActive     = "active"
	DocumentDeprecated = "deprecated"
	DocumentArchived   = "archived"
)

// Document is a fact-based, agreed source of truth. Simulations and comments live in their own tables.
type Document struct {
	ID              int64             `json:"id"`
	ProjectID       int64             `json:"project_id"`
	Slug            string            `json:"slug"`
	Title           string            `json:"title"`
	Summary         string            `json:"summary"`
	Category        string            `json:"category"`
	Status          string            `json:"status"`
	Format          string            `json:"format" db:",default"`
	Tags            db.JSON[[]string] `json:"tags"`
	Evidence        db.JSON[[]string] `json:"evidence"`
	Body            string            `json:"body"`
	CreatedByUserID int64             `json:"created_by_user_id"`
	CreatedByName   string            `json:"created_by_name"`
	UpdatedByUserID int64             `json:"updated_by_user_id"`
	UpdatedByName   string            `json:"updated_by_name"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
}
