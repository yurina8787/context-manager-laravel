package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createInvitationTables(ctx context.Context) error {
	if err := schema.Create(ctx, "app_settings", func(table *schema.Blueprint) {
		table.ID()
		table.String("key").Unique()
		table.Text("value")
		table.Timestamps()
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "invitations", func(table *schema.Blueprint) {
		table.ID()
		table.String("token_hash").Length(64).Unique()
		table.String("email")
		table.String("system_role").Length(16).Default("member")
		table.ForeignID("default_project_id").Nullable().References("projects").NullOnDelete()
		table.String("default_project_role").Length(16).Nullable()
		table.Boolean("require_approval").Default(false)
		table.String("verification_code_hash").Length(64).Nullable()
		table.ForeignID("invited_by_user_id").Nullable().References("users").NullOnDelete()
		table.Timestamp("expires_at")
		table.Timestamp("used_at").Nullable()
		table.ForeignID("used_by_user_id").Nullable().References("users").NullOnDelete()
		table.Timestamp("revoked_at").Nullable()
		table.Timestamps()
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "passkey_recovery_tokens", func(table *schema.Blueprint) {
		table.ID()
		table.String("token_hash").Length(64).Unique()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("issued_by_user_id").Nullable().References("users").NullOnDelete()
		table.Timestamp("expires_at")
		table.Timestamp("used_at").Nullable()
		table.Timestamp("revoked_at").Nullable()
		table.Timestamps()
	})
}
