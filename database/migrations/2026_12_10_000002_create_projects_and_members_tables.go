package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createProjectsAndMembersTables(ctx context.Context) error {
	if err := schema.Create(ctx, "projects", func(table *schema.Blueprint) {
		table.ID()
		table.String("slug").Unique()
		table.String("name")
		table.Text("description").Nullable()
		table.Timestamps()
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "project_members", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("role").Default("viewer")
		table.Timestamps()

		table.Unique("project_id", "user_id")
		table.Index("user_id")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "documents", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.String("slug")
		table.String("title")
		table.Text("body")
		table.ForeignID("updated_by_user_id").References("users").CascadeOnDelete()
		table.String("updated_by_name")
		table.Timestamps()

		table.Unique("project_id", "slug")
	})
}
