package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createAuditLogsTable(ctx context.Context) error {
	return schema.Create(ctx, "audit_logs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("actor_user_id").Nullable().References("users").NullOnDelete()
		table.String("action")
		table.String("target_type")
		table.String("target_id")
		table.Text("metadata")
		table.Timestamp("created_at")

		table.Index("action")
		table.Index("created_at")
	})
}
