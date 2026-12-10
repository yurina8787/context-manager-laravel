package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// authorship adds the server-stamped attribution columns every content table carries.
func authorship(table *schema.Blueprint) {
	table.ForeignID("created_by_user_id").References("users")
	table.String("created_by_name")
	table.ForeignID("updated_by_user_id").References("users")
	table.String("updated_by_name")
	table.Timestamp("created_at")
	table.Timestamp("updated_at")
}

// createDocumentTables adds the three separate stores: facts (documents), throwaway
// proposals (ephemeral_simulations) and human discussion (document_comments).
func createDocumentTables(ctx context.Context) error {
	if err := schema.Create(ctx, "documents", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.String("slug")
		table.String("title")
		table.Text("summary")
		table.String("category").Length(32)
		table.String("status").Length(16)
		table.String("format").Length(16).Default("markdown")
		table.Text("tags")
		table.Text("evidence")
		table.Text("body")
		authorship(table)

		table.Unique("project_id", "slug")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "ephemeral_simulations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.String("slug")
		table.String("title")
		table.Text("summary")
		table.String("format").Length(16).Default("markdown")
		table.Text("body")
		table.Timestamp("expires_at")
		table.ForeignID("promoted_document_id").Nullable().References("documents").NullOnDelete()
		table.Timestamp("promoted_at").Nullable()
		authorship(table)

		table.Index("expires_at")
		table.Index("project_id")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "document_comments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("project_id").Constrained().CascadeOnDelete()
		table.ForeignID("document_id").Constrained().CascadeOnDelete()
		table.String("anchor_node").Nullable()
		table.Text("body")
		table.Timestamp("resolved_at").Nullable()
		table.ForeignID("resolved_by_user_id").Nullable().References("users").NullOnDelete()
		authorship(table)

		table.Index("document_id")
		table.Index("project_id")
	})
}
