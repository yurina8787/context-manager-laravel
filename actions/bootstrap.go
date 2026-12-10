package actions

import (
	"context"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// ErrAdminExists stops the bootstrap command once the system has an administrator.
var ErrAdminExists = &Rejection{Status: http.StatusConflict, Message: "An active administrator already exists; use an admin invitation instead."}

// BootstrapAdmin issues the first administrator's invitation. It only works while the system
// has no active administrator.
func BootstrapAdmin(ctx context.Context, email string) (IssuedInvitation, error) {
	email = strings.ToLower(strings.TrimSpace(email))

	return db.TransactionValue(ctx, func(ctx context.Context) (IssuedInvitation, error) {
		admins, err := model.Query[models.User]().
			Where("system_role", "=", models.RoleAdmin).
			Where("status", "=", models.StatusActive).
			WhereNull("suspended_at").
			Count(ctx)
		if err != nil {
			return IssuedInvitation{}, err
		}
		if admins > 0 {
			return IssuedInvitation{}, ErrAdminExists
		}

		taken, err := model.Query[models.User]().Where("email", "=", email).Exists(ctx)
		if err != nil {
			return IssuedInvitation{}, err
		}
		if taken {
			return IssuedInvitation{}, reject(http.StatusUnprocessableEntity, "email", "A user with that email address already exists.")
		}

		// Only the newest bootstrap link may work.
		if _, err := db.Exec(ctx,
			"update invitations set revoked_at = ?, updated_at = ? where invited_by_user_id is null and system_role = ? and used_at is null and revoked_at is null",
			now(), now(), models.RoleAdmin); err != nil {
			return IssuedInvitation{}, err
		}

		issued, err := createInvitation(ctx, nil, InviteInput{Email: email, SystemRole: models.RoleAdmin, TTL: BootstrapInvitationTTL})
		if err != nil {
			return IssuedInvitation{}, err
		}

		return issued, Record(ctx, Entry{
			Action: "admin.bootstrap_issued", TargetType: "invitation", TargetID: idString(issued.Invitation.ID),
			Metadata: map[string]any{"email": email, "expires_at": issued.Invitation.ExpiresAt},
		})
	})
}

func now() time.Time { return time.Now().UTC() }
