package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createPasskeyTables(ctx context.Context) error {
	if err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("webauthn_handle").Nullable().Unique()
		table.String("role").Default("member")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "passkeys", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("credential_id").Unique()
		table.Text("credential")
		table.BigInteger("sign_count").Default(0)
		table.String("name").Default("Passkey")
		table.Timestamp("last_used_at").Nullable()
		table.Timestamps()
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "invitations", func(table *schema.Blueprint) {
		table.ID()
		table.String("token_hash").Length(64).Unique()
		table.String("email").Nullable()
		table.BigInteger("created_by_user_id").Nullable()
		table.Timestamp("expires_at")
		table.Timestamp("used_at").Nullable()
		table.BigInteger("used_by_user_id").Nullable()
		table.Timestamp("revoked_at").Nullable()
		table.Timestamps()
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "app_settings", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.String("value")
		table.Timestamps()
	}); err != nil {
		return err
	}

	if _, err := db.Exec(ctx, "insert into app_settings (name, value) values ('registration_mode', 'invite_only')"); err != nil {
		return err
	}

	return schema.Create(ctx, "audit_logs", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("user_id").Nullable()
		table.String("event").Index()
		table.String("ip").Nullable()
		table.String("user_agent").Length(512).Nullable()
		table.Text("metadata").Nullable()
		table.Timestamp("created_at")
	})
}
