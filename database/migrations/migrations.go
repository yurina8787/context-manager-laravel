package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_11_000000_add_passkey_columns_to_users_table", Run: addPasskeyColumnsToUsersTable},
	{Name: "2026_12_11_000001_create_project_tables", Run: createProjectTables},
	{Name: "2026_12_11_000002_create_passkey_tables", Run: createPasskeyTables},
	{Name: "2026_12_11_000003_create_invitation_tables", Run: createInvitationTables},
	{Name: "2026_12_11_000004_create_audit_logs_table", Run: createAuditLogsTable},
	{Name: "2026_12_12_000000_create_document_tables", Run: createDocumentTables},
	{Name: "2026_12_12_000001_add_git_sync_columns_to_projects_table", Run: addGitSyncColumnsToProjectsTable},
	{Name: "2026_12_13_000000_create_personal_access_tokens_table", Run: createPersonalAccessTokensTable},
	{Name: "2026_12_14_000000_create_tasks_table", Run: createTasksTable},
	{Name: "2026_12_14_000001_add_github_repo_to_projects_table", Run: addGitHubRepoToProjectsTable},
}
