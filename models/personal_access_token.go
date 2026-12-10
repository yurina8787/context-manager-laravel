package models

import (
	"slices"
	"time"

	"go.laravel.com/db"
)

const (
	ScopeAtlasRead = "atlas:read"
	ScopeDocsWrite = "docs:write"
)

type PersonalAccessToken struct {
	ID          int64             `json:"id"`
	UserID      int64             `json:"user_id"`
	Name        string            `json:"name"`
	TokenPrefix string            `json:"token_prefix"`
	TokenHash   string            `json:"-"`
	Scopes      db.JSON[[]string] `json:"scopes"`
	ProjectIDs  db.JSON[[]int64]  `json:"project_ids"`
	ExpiresAt   *time.Time        `json:"expires_at"`
	LastUsedAt  *time.Time        `json:"last_used_at"`
	RevokedAt   *time.Time        `json:"revoked_at"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

func (t PersonalAccessToken) IsActive(now time.Time) bool {
	if t.RevokedAt != nil {
		return false
	}
	if t.ExpiresAt != nil && !t.ExpiresAt.After(now) {
		return false
	}

	return true
}

func (t PersonalAccessToken) HasScope(scope string) bool {
	return slices.Contains(t.Scopes.V, scope)
}

func (t PersonalAccessToken) AllowsProject(projectID int64) bool {
	if len(t.ProjectIDs.V) == 0 {
		return true
	}

	return slices.Contains(t.ProjectIDs.V, projectID)
}
