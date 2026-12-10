package models

import (
	"slices"
	"time"

	"go.laravel.com/db"
)

const (
	ScopeAtlasRead        = "atlas:read"
	ScopeDocsWrite        = "docs:write"
	ScopeSimulationsWrite = "simulations:write"
	ScopeFocusWrite       = "focus:write"
)

// Scopes lists every scope a token may carry.
var Scopes = []string{ScopeAtlasRead, ScopeDocsWrite, ScopeSimulationsWrite, ScopeFocusWrite}

// PersonalAccessToken lets an AI agent or the CLI act as its owner, limited to its scopes and
// projects. Its effective rights never exceed what the owner may currently do.
type PersonalAccessToken struct {
	ID          int64             `json:"id"`
	UserID      int64             `json:"user_id"`
	Name        string            `json:"name"`
	TokenPrefix string            `json:"token_prefix"`
	TokenHash   string            `json:"-"`
	Scopes      db.JSON[[]string] `json:"scopes"`
	// ProjectIDs restricts the token to these projects; empty means every project the owner can see.
	ProjectIDs db.JSON[[]int64] `json:"project_ids"`
	ExpiresAt  *time.Time       `json:"expires_at"`
	LastUsedAt *time.Time       `json:"last_used_at"`
	RevokedAt  *time.Time       `json:"revoked_at"`
	CreatedAt  time.Time        `json:"created_at"`
	UpdatedAt  time.Time        `json:"updated_at"`
}

func (t PersonalAccessToken) HasScope(scope string) bool {
	return slices.Contains(t.Scopes.V, scope)
}

func (t PersonalAccessToken) AllowsProject(projectID int64) bool {
	return len(t.ProjectIDs.V) == 0 || slices.Contains(t.ProjectIDs.V, projectID)
}

func (t PersonalAccessToken) IsActive(now time.Time) bool {
	return t.RevokedAt == nil && (t.ExpiresAt == nil || t.ExpiresAt.After(now))
}
