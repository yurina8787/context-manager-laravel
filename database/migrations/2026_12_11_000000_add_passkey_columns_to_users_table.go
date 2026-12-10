package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addPasskeyColumnsToUsersTable(ctx context.Context) error {
	if err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("password").Nullable().Change()
	}); err != nil {
		return err
	}

	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("system_role").Length(16).Default("member")
		table.String("status").Length(16).Default("active")
		table.String("webauthn_handle").Nullable().Unique()
		table.Timestamp("suspended_at").Nullable()
	})
}
