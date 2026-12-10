package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createProjectTables(ctx context.Context) error {
	if err := schema.Create(ctx, "projects", func(table *schema.Blueprint) {
		table.ID()
		table.String("slug").Unique()
		table.String("name")
		table.Text("description").Nullable()
		table.String("accent_color").Length(16).Default("#2563eb")
		table.Timestamp("archived_at").Nullable()
		table.Timestamps()
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "project_members", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("role").Length(16)
		table.Timestamps()

		table.Unique("project_id", "user_id")
		table.Index("user_id")
	})
}
