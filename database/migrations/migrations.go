package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_10_000001_add_role_to_users_table", Run: addRoleToUsersTable},
	{Name: "2026_12_10_000002_create_projects_and_members_tables", Run: createProjectsAndMembersTables},
	{Name: "2026_12_10_000003_create_personal_access_tokens_table", Run: createPersonalAccessTokensTable},
}
