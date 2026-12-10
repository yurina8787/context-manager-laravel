package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addGitSyncColumnsToProjectsTable(ctx context.Context) error {
	return schema.Alter(ctx, "projects", func(table *schema.Blueprint) {
		table.String("git_export_path").Nullable()
		table.String("git_branch").Nullable()
		table.Timestamp("last_synced_at").Nullable()
	})
}
