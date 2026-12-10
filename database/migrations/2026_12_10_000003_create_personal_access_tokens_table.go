package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPersonalAccessTokensTable(ctx context.Context) error {
	return schema.Create(ctx, "personal_access_tokens", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("token_prefix").Length(16)
		table.String("token_hash").Length(64).Unique()
		table.JSON("scopes").Default("[]")
		table.JSON("project_ids").Default("[]")
		table.Timestamp("expires_at").Nullable()
		table.Timestamp("last_used_at").Nullable()
		table.Timestamp("revoked_at").Nullable()
		table.Timestamps()

		table.Index("user_id")
	})
}
