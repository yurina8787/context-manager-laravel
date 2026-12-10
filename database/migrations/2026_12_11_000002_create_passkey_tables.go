package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPasskeyTables(ctx context.Context) error {
	if err := schema.Create(ctx, "passkeys", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.Binary("credential_id").Unique()
		table.Text("credential")
		table.BigInteger("sign_count").Default(0)
		table.Text("transports")
		table.String("name")
		table.Timestamp("last_used_at").Nullable()
		table.Timestamps()
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "webauthn_challenges", func(table *schema.Blueprint) {
		table.String("id").Length(64)
		table.String("flow").Length(16)
		table.ForeignID("user_id").Nullable().References("users").CascadeOnDelete()
		table.Text("payload")
		table.Timestamp("expires_at")
		table.Timestamp("created_at")

		table.Primary("id")
		table.Index("expires_at")
	})
}
