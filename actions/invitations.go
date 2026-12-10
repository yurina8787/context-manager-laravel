package actions

import (
	"context"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/models"
	"app/policies"
)

const (
	InvitationTTL          = 72 * time.Hour
	BootstrapInvitationTTL = 24 * time.Hour
)

type InviteInput struct {
	Email           string
	SystemRole      string
	ProjectID       *int64
	ProjectRole     *string
	RequireApproval bool
	WithCode        bool
	TTL             time.Duration
}

// IssuedInvitation carries the one-time secrets. They exist only in this value:
// the database keeps SHA-256 hashes.
type IssuedInvitation struct {
	Invitation models.Invitation
	Token      string
	Code       string
}

// URL is the link to give the invitee.
func (i IssuedInvitation) URL(ctx context.Context) string {
	return urls.To(ctx, "/register?invite="+i.Token)
}

func IssueInvitation(ctx context.Context, actor *models.User, input InviteInput) (IssuedInvitation, error) {
	if err := authorize(ctx, actor, policies.ManageInvitations()); err != nil {
		return IssuedInvitation{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (IssuedInvitation, error) {
		issued, err := createInvitation(ctx, actorID(actor), input)
		if err != nil {
			return IssuedInvitation{}, err
		}

		return issued, Record(ctx, Entry{
			Actor: actorID(actor), Action: "invitation.issued", TargetType: "invitation", TargetID: idString(issued.Invitation.ID),
			Metadata: map[string]any{"email": issued.Invitation.Email, "system_role": issued.Invitation.SystemRole, "require_approval": issued.Invitation.RequireApproval, "with_code": input.WithCode},
		})
	})
}

func createInvitation(ctx context.Context, invitedBy *int64, input InviteInput) (IssuedInvitation, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))
	if email == "" {
		return IssuedInvitation{}, reject(http.StatusUnprocessableEntity, "email", "An email address is required.")
	}
	if input.SystemRole != models.RoleAdmin && input.SystemRole != models.RoleMember {
		return IssuedInvitation{}, reject(http.StatusUnprocessableEntity, "system_role", "Choose admin or member.")
	}
	if (input.ProjectID == nil) != (input.ProjectRole == nil) {
		return IssuedInvitation{}, reject(http.StatusUnprocessableEntity, "project_id", "Choose both a project and a project role.")
	}
	if input.ProjectRole != nil && !validProjectRole(*input.ProjectRole) {
		return IssuedInvitation{}, reject(http.StatusUnprocessableEntity, "project_role", "Choose owner, editor or viewer.")
	}
	if input.ProjectID != nil {
		if _, err := model.Find[models.Project](ctx, *input.ProjectID); err != nil {
			return IssuedInvitation{}, reject(http.StatusUnprocessableEntity, "project_id", "That project does not exist.")
		}
	}

	ttl := input.TTL
	if ttl <= 0 {
		ttl = InvitationTTL
	}

	issued := IssuedInvitation{Token: NewToken()}
	invitation := models.Invitation{
		TokenHash:          HashToken(issued.Token),
		Email:              email,
		SystemRole:         input.SystemRole,
		DefaultProjectID:   input.ProjectID,
		DefaultProjectRole: input.ProjectRole,
		RequireApproval:    input.RequireApproval,
		InvitedByUserID:    invitedBy,
		ExpiresAt:          time.Now().UTC().Add(ttl),
	}
	if input.WithCode {
		issued.Code = newVerificationCode()
		invitation.VerificationCodeHash = new(HashToken(issued.Code))
	}
	if err := model.Create(ctx, &invitation); err != nil {
		return IssuedInvitation{}, err
	}
	issued.Invitation = invitation

	return issued, nil
}

func validProjectRole(role string) bool {
	return role == models.ProjectOwner || role == models.ProjectEditor || role == models.ProjectViewer
}

// RevokeInvitation stops a pending invitation from being used.
func RevokeInvitation(ctx context.Context, actor *models.User, invitation *models.Invitation) error {
	if err := authorize(ctx, actor, policies.ManageInvitations()); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		now := time.Now().UTC()
		res, err := db.Exec(ctx,
			"update invitations set revoked_at = ?, updated_at = ? where id = ? and used_at is null and revoked_at is null",
			now, now, invitation.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return reject(http.StatusConflict, "", "This invitation was already used or revoked.")
		}

		return Record(ctx, Entry{
			Actor: actorID(actor), Action: "invitation.revoked", TargetType: "invitation", TargetID: idString(invitation.ID),
			Metadata: map[string]any{"email": invitation.Email},
		})
	})
}

// ResendInvitation replaces a pending (or expired) invitation with a fresh one for the same
// address, because the original token cannot be shown again.
func ResendInvitation(ctx context.Context, actor *models.User, invitation *models.Invitation) (IssuedInvitation, error) {
	if err := authorize(ctx, actor, policies.ManageInvitations()); err != nil {
		return IssuedInvitation{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (IssuedInvitation, error) {
		now := time.Now().UTC()
		res, err := db.Exec(ctx,
			"update invitations set revoked_at = ?, updated_at = ? where id = ? and used_at is null and revoked_at is null",
			now, now, invitation.ID)
		if err != nil {
			return IssuedInvitation{}, err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return IssuedInvitation{}, reject(http.StatusConflict, "", "This invitation was already used or revoked.")
		}

		issued, err := createInvitation(ctx, actorID(actor), InviteInput{
			Email: invitation.Email, SystemRole: invitation.SystemRole,
			ProjectID: invitation.DefaultProjectID, ProjectRole: invitation.DefaultProjectRole,
			RequireApproval: invitation.RequireApproval, WithCode: invitation.VerificationCodeHash != nil,
		})
		if err != nil {
			return IssuedInvitation{}, err
		}

		return issued, Record(ctx, Entry{
			Actor: actorID(actor), Action: "invitation.resent", TargetType: "invitation", TargetID: idString(issued.Invitation.ID),
			Metadata: map[string]any{"email": invitation.Email, "replaces": invitation.ID},
		})
	})
}

// FindUsableInvitation returns the invitation for a raw token while it is unused, unrevoked and unexpired.
func FindUsableInvitation(ctx context.Context, token string) (*models.Invitation, error) {
	if token == "" {
		return nil, nil
	}

	invitations, err := model.Query[models.Invitation]().
		Where("token_hash", "=", HashToken(token)).
		WhereNull("used_at").
		WhereNull("revoked_at").
		Where("expires_at", ">", time.Now().UTC()).
		Get(ctx)
	if err != nil || len(invitations) == 0 {
		return nil, err
	}

	return &invitations[0], nil
}

// ConsumeInvitation marks an invitation used by userID. Of any number of concurrent
// callers, exactly one succeeds.
func ConsumeInvitation(ctx context.Context, invitationID, userID int64) error {
	now := time.Now().UTC()
	res, err := db.Exec(ctx,
		"update invitations set used_at = ?, used_by_user_id = ?, updated_at = ? "+
			"where id = ? and used_at is null and revoked_at is null and expires_at > ?",
		now, userID, now, invitationID, now)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return ErrInviteUnavailable
	}

	return nil
}
