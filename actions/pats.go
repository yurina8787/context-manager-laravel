package actions

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/authguard"
	"app/models"
	"app/policies"
)

type PATInput struct {
	Name       string
	Scopes     []string
	ProjectIDs []int64
	ExpiresAt  *time.Time
}

// IssuedPAT carries the plaintext token, which exists only in this response and is never stored.
type IssuedPAT struct {
	Token     models.PersonalAccessToken `json:"token"`
	Plaintext string                     `json:"plaintext"`
}

// newPATSecret returns a token in the form ctxm_<prefix8>_<secret32> and its prefix.
func newPATSecret() (raw, prefix string) {
	prefix = hex.EncodeToString(randomBytes(4))

	return authguard.TokenMarker + prefix + "_" + hex.EncodeToString(randomBytes(16)), prefix
}

func validatePAT(ctx context.Context, actor *models.User, input *PATInput) error {
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 100 || strings.IndexFunc(input.Name, unicode.IsControl) >= 0 {
		return reject(http.StatusUnprocessableEntity, "name", "Give the token a name of up to 100 printable characters.")
	}

	scopes := make([]string, 0, len(input.Scopes))
	for _, scope := range input.Scopes {
		scope = strings.TrimSpace(scope)
		if !slices.Contains(models.Scopes, scope) {
			return reject(http.StatusUnprocessableEntity, "scopes", "Choose scopes from "+strings.Join(models.Scopes, ", ")+".")
		}
		if !slices.Contains(scopes, scope) {
			scopes = append(scopes, scope)
		}
	}
	if len(scopes) == 0 {
		return reject(http.StatusUnprocessableEntity, "scopes", "Choose at least one scope.")
	}
	input.Scopes = scopes

	slices.Sort(input.ProjectIDs)
	input.ProjectIDs = slices.Compact(input.ProjectIDs)
	for _, id := range input.ProjectIDs {
		project, err := model.Query[models.Project]().Where("id", "=", id).First(ctx)
		if err == nil {
			err = authorize(ctx, actor, policies.ViewProject(&project))
		}
		if db.IsNotFound(err) || isDenial(err) {
			return reject(http.StatusUnprocessableEntity, "project_ids", "Choose only projects you can see.")
		}
		if err != nil {
			return err
		}
	}
	if input.ProjectIDs == nil {
		input.ProjectIDs = []int64{}
	}

	if input.ExpiresAt != nil {
		at := input.ExpiresAt.UTC().Truncate(time.Microsecond)
		if !at.After(date.Now(ctx).UTC()) {
			return reject(http.StatusUnprocessableEntity, "expires_at", "Choose an expiry in the future.")
		}
		input.ExpiresAt = &at
	}

	return nil
}

func isDenial(err error) bool {
	_, ok := errors.AsType[*auth.Denial](err)

	return ok
}

// CreatePAT issues a token for the actor. Only its prefix and SHA-256 hash are stored.
func CreatePAT(ctx context.Context, actor *models.User, input PATInput) (IssuedPAT, error) {
	if err := authorize(ctx, actor, policies.IssuePAT()); err != nil {
		return IssuedPAT{}, err
	}
	if err := validatePAT(ctx, actor, &input); err != nil {
		return IssuedPAT{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (IssuedPAT, error) {
		raw, prefix := newPATSecret()
		pat := models.PersonalAccessToken{
			UserID: actor.ID, Name: input.Name, TokenPrefix: prefix, TokenHash: authguard.HashToken(raw),
			Scopes: db.NewJSON(input.Scopes), ProjectIDs: db.NewJSON(input.ProjectIDs), ExpiresAt: input.ExpiresAt,
		}
		if err := model.Create(ctx, &pat); err != nil {
			return IssuedPAT{}, err
		}

		return IssuedPAT{Token: pat, Plaintext: raw}, Record(ctx, Entry{
			Actor: &actor.ID, Action: "pat.created", TargetType: "personal_access_token", TargetID: idString(pat.ID),
			Metadata: map[string]any{
				"name": pat.Name, "token_prefix": pat.TokenPrefix, "scopes": input.Scopes,
				"project_ids": input.ProjectIDs, "expires_at": input.ExpiresAt,
			},
		})
	})
}

// ListUserPATs lists the actor's own tokens, newest first, revoked ones included.
func ListUserPATs(ctx context.Context, actor *models.User) ([]models.PersonalAccessToken, error) {
	if err := authorize(ctx, actor, policies.IssuePAT()); err != nil {
		return nil, err
	}

	return model.Query[models.PersonalAccessToken]().Where("user_id", "=", actor.ID).OrderByDesc("id").Get(ctx)
}

// RevokePAT stops a token working at once. Revoking a revoked token changes nothing.
func RevokePAT(ctx context.Context, actor *models.User, pat *models.PersonalAccessToken) error {
	if err := authorize(ctx, actor, policies.ManageOwnPAT(pat)); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		current, err := model.Query[models.PersonalAccessToken]().LockForUpdate().Find(ctx, pat.ID)
		if err != nil {
			return err
		}
		if current.RevokedAt != nil {
			*pat = current

			return nil
		}
		now := date.Now(ctx).UTC().Truncate(time.Microsecond)
		if err := model.Update(ctx, &current, db.Values{"revoked_at": now}); err != nil {
			return err
		}
		*pat = current

		return Record(ctx, Entry{
			Actor: &actor.ID, Action: "pat.revoked", TargetType: "personal_access_token", TargetID: idString(current.ID),
			Metadata: map[string]any{"name": current.Name, "token_prefix": current.TokenPrefix, "owner_id": current.UserID},
		})
	})
}
