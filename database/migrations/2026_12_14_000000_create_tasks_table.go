package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createTasksTable adds the Kanban board. A GitHub issue or pull request is keyed by its source
// and number, so repeated syncs update the same row instead of adding another.
func createTasksTable(ctx context.Context) error {
	return schema.Create(ctx, "tasks", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.String("title")
		table.Text("description").Default("")
		table.String("status").Length(16)
		table.String("source").Length(16)
		table.BigInteger("external_number").Nullable()
		table.String("external_url").Length(500).Nullable()
		table.ForeignID("linked_doc_id").Nullable().References("documents").NullOnDelete()
		table.String("linked_node").Length(200).Nullable()
		table.ForeignID("assignee_user_id").Nullable().References("users").NullOnDelete()
		table.BigInteger("position").Default(0)
		authorship(table)

		table.Index("project_id", "status", "position")
		table.Unique("project_id", "source", "external_number")
	})
}
