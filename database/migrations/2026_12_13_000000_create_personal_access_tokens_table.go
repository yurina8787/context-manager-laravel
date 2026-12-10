package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createPersonalAccessTokensTable stores scoped tokens for AI agents and the CLI. Only a
// SHA-256 hash of each token is kept; the plaintext is shown to its owner once.
func createPersonalAccessTokensTable(ctx context.Context) error {
	return schema.Create(ctx, "personal_access_tokens", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("token_prefix").Length(16)
		table.String("token_hash").Length(64).Unique()
		table.Text("scopes")
		table.Text("project_ids")
		table.Timestamp("expires_at").Nullable()
		table.Timestamp("last_used_at").Nullable()
		table.Timestamp("revoked_at").Nullable()
		table.Timestamps()

		table.Index("token_prefix")
		table.Index("user_id")
	})
}
