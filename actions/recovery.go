package actions

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/models"
	"app/policies"
)

const RecoveryTTL = 30 * time.Minute

// IssuedRecovery carries the one-time token; the database keeps only its hash.
type IssuedRecovery struct {
	Token     string
	ExpiresAt time.Time
	User      models.User
}

func (i IssuedRecovery) URL(ctx context.Context) string {
	return urls.To(ctx, "/recover?token="+i.Token)
}

// IssueRecovery gives an active user a 30 minute, single-use link to re-register passkeys.
// Any earlier unused link for that user stops working. A nil actor means the CLI.
func IssueRecovery(ctx context.Context, actor *models.User, target models.User) (IssuedRecovery, error) {
	if actor != nil {
		if err := authorize(ctx, actor, policies.IssuePasskeyRecovery()); err != nil {
			return IssuedRecovery{}, err
		}
	}
	if target.Status != models.StatusActive || target.SuspendedAt != nil {
		return IssuedRecovery{}, reject(http.StatusUnprocessableEntity, "user", "Only active users can recover their passkeys.")
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (IssuedRecovery, error) {
		now := time.Now().UTC()
		if _, err := db.Exec(ctx,
			"update passkey_recovery_tokens set revoked_at = ?, updated_at = ? where user_id = ? and used_at is null and revoked_at is null",
			now, now, target.ID); err != nil {
			return IssuedRecovery{}, err
		}

		issued := IssuedRecovery{Token: NewToken(), ExpiresAt: now.Add(RecoveryTTL), User: target}
		token := models.PasskeyRecoveryToken{
			TokenHash: HashToken(issued.Token), UserID: target.ID, IssuedByUserID: actorID(actor), ExpiresAt: issued.ExpiresAt,
		}
		if err := model.Create(ctx, &token); err != nil {
			return IssuedRecovery{}, err
		}

		via := "admin"
		if actor == nil {
			via = "cli"
		}

		return issued, Record(ctx, Entry{
			Actor: actorID(actor), Action: "passkey_recovery.issued", TargetType: "user", TargetID: idString(target.ID),
			Metadata: map[string]any{"via": via, "expires_at": issued.ExpiresAt},
		})
	})
}

func findUsableRecovery(ctx context.Context, token string) (*models.PasskeyRecoveryToken, *models.User, error) {
	if token == "" {
		return nil, nil, nil
	}
	tokens, err := model.Query[models.PasskeyRecoveryToken]().
		Where("token_hash", "=", HashToken(token)).
		WhereNull("used_at").
		WhereNull("revoked_at").
		Where("expires_at", ">", time.Now().UTC()).
		Get(ctx)
	if err != nil || len(tokens) == 0 {
		return nil, nil, err
	}

	user, err := model.Query[models.User]().
		Where("id", "=", tokens[0].UserID).
		Where("status", "=", models.StatusActive).
		WhereNull("suspended_at").
		First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil, nil
		}

		return nil, nil, err
	}

	return &tokens[0], &user, nil
}

// FindRecoveryUser tells the recovery page whose passkeys the link restores, or nil when the link is dead.
func FindRecoveryUser(ctx context.Context, token string) (*models.User, error) {
	_, user, err := findUsableRecovery(ctx, token)

	return user, err
}

type recoveryData struct {
	TokenID int64 `json:"token_id"`
}

func BeginRecovery(ctx context.Context, wa *webauthn.WebAuthn, src Source, token string) (*protocol.CredentialCreation, error) {
	recovery, user, err := findUsableRecovery(ctx, token)
	if err != nil {
		return nil, err
	}
	if recovery == nil {
		RecordOutside(ctx, Entry{Action: "passkey_recovery.rejected", TargetType: "passkey_recovery_token", TargetID: "", Metadata: src.with(map[string]any{"stage": "challenge"})})

		return nil, reject(http.StatusForbidden, "", "This recovery link is invalid or has expired.")
	}

	passkeyUser, err := loadPasskeyUser(ctx, *user)
	if err != nil {
		return nil, err
	}
	// The old passkeys are replaced on completion, so none is excluded from the new registration.
	creation, session, err := wa.BeginRegistration(passkeyUser, registrationOptions()...)
	if err != nil {
		return nil, err
	}

	return creation, storeChallenge(ctx, flowRecover, &user.ID, session, recoveryData{TokenID: recovery.ID})
}

// FinishRecovery consumes the link atomically, replaces every old passkey with the new one and
// returns the user to sign in.
func FinishRecovery(ctx context.Context, wa *webauthn.WebAuthn, src Source, body []byte) (models.User, error) {
	parsed, err := protocol.ParseCredentialCreationResponseBody(bytes.NewReader(body))
	if err != nil {
		return models.User{}, ErrMalformedResponse
	}
	state, owner, err := consumeChallenge(ctx, flowRecover, parsed.Response.CollectedClientData.Challenge)
	if err != nil {
		return models.User{}, err
	}
	data, err := decodeData[recoveryData](state)
	if err != nil || owner == nil {
		return models.User{}, ErrChallengeUnavailable
	}

	user, err := model.Query[models.User]().
		Where("id", "=", *owner).
		Where("status", "=", models.StatusActive).
		WhereNull("suspended_at").
		First(ctx)
	if err != nil {
		return models.User{}, ErrRecoveryUnavailable
	}
	passkeyUser, err := loadPasskeyUser(ctx, user)
	if err != nil {
		return models.User{}, err
	}
	credential, err := wa.CreateCredential(passkeyUser, state.Session, parsed)
	if err != nil {
		RecordOutside(ctx, Entry{Actor: &user.ID, Action: "passkey_recovery.failed", TargetType: "user", TargetID: idString(user.ID), Metadata: src.with(map[string]any{"error": err.Error()})})

		return models.User{}, ErrPasskeyRejected
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		current, err := lockActiveUser(ctx, user.ID)
		if errors.Is(err, errUserInactive) || db.IsNotFound(err) {
			return ErrRecoveryUnavailable
		}
		if err != nil {
			return err
		}
		user = current

		now := time.Now().UTC()
		res, err := db.Exec(ctx,
			"update passkey_recovery_tokens set used_at = ?, updated_at = ? "+
				"where id = ? and user_id = ? and used_at is null and revoked_at is null and expires_at > ?",
			now, now, data.TokenID, user.ID, now)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return ErrRecoveryUnavailable
		}

		// Rotate the unmatchable password fingerprint so all prior sessions on other devices
		// (database or redis) are invalidated immediately on their next request.
		rotated := "!recovered:" + NewToken()
		if err := model.Update(ctx, &user, db.Values{"password": rotated}); err != nil {
			return err
		}

		replaced, err := db.Exec(ctx, "delete from passkeys where user_id = ?", user.ID)
		if err != nil {
			return err
		}
		count, _ := replaced.RowsAffected()

		passkey, err := storePasskey(ctx, user.ID, credential, "Recovered passkey")
		if err != nil {
			return err
		}

		return Record(ctx, Entry{
			Actor: &user.ID, Action: "passkey_recovery.completed", TargetType: "user", TargetID: idString(user.ID),
			Metadata: src.with(map[string]any{"replaced_passkeys": count, "passkey_id": passkey.ID}),
		})
	})
	if err != nil {
		if isRejection(err, ErrRecoveryUnavailable) {
			RecordOutside(ctx, Entry{Actor: &user.ID, Action: "passkey_recovery.rejected", TargetType: "user", TargetID: idString(user.ID), Metadata: src.with(map[string]any{"stage": "verify"})})
		}

		return models.User{}, err
	}

	return user, nil
}
