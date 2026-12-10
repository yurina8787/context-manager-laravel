package models

import "time"

const (
	ProjectOwner  = "owner"
	ProjectEditor = "editor"
	ProjectViewer = "viewer"
)

type Project struct {
	ID          int64      `json:"id"`
	Slug        string     `json:"slug"`
	Name        string     `json:"name"`
	Description *string    `json:"description"`
	AccentColor string     `json:"accent_color"`
	ArchivedAt  *time.Time `json:"archived_at"`

	GitExportPath *string    `json:"-"`
	GitBranch     *string    `json:"-"`
	LastSyncedAt  *time.Time `json:"last_synced_at"`
	// GitHubRepo is the public owner/repo slug whose issues and pull requests feed the task board.
	GitHubRepo *string `json:"github_repo" db:"github_repo"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ProjectMember struct {
	ID        int64     `json:"id"`
	ProjectID int64     `json:"project_id"`
	UserID    int64     `json:"user_id"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
