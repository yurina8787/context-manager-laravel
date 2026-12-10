package models

import "time"

const (
	TaskStatusBacklog    = "backlog"
	TaskStatusTodo       = "todo"
	TaskStatusInProgress = "in_progress"
	TaskStatusReview     = "review"
	TaskStatusDone       = "done"

	TaskSourceManual      = "manual"
	TaskSourceGitHubIssue = "github_issue"
	TaskSourceGitHubPR    = "github_pr"
)

// TaskStatuses are the Kanban columns, left to right.
var TaskStatuses = []string{TaskStatusBacklog, TaskStatusTodo, TaskStatusInProgress, TaskStatusReview, TaskStatusDone}

var TaskSources = []string{TaskSourceManual, TaskSourceGitHubIssue, TaskSourceGitHubPR}

// Task is one card on a project's Kanban board, written by hand or synced from GitHub.
type Task struct {
	ID             int64   `json:"id"`
	ProjectID      int64   `json:"project_id"`
	Title          string  `json:"title"`
	Description    string  `json:"description"`
	Status         string  `json:"status"`
	Source         string  `json:"source"`
	ExternalNumber *int64  `json:"external_number"`
	ExternalURL    *string `json:"external_url" db:"external_url"`
	LinkedDocID    *int64  `json:"linked_doc_id"`
	// LinkedNode names a diagram state, ER table or field, or heading inside the project.
	LinkedNode      *string   `json:"linked_node"`
	AssigneeUserID  *int64    `json:"assignee_user_id"`
	Position        int64     `json:"position"`
	CreatedByUserID int64     `json:"created_by_user_id"`
	CreatedByName   string    `json:"created_by_name"`
	UpdatedByUserID int64     `json:"updated_by_user_id"`
	UpdatedByName   string    `json:"updated_by_name"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}
