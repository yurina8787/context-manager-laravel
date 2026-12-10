package actions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/policies"
	"app/services"
)

func transportsJSON(credential *webauthn.Credential) string {
	transports := make([]string, 0, len(credential.Transport))
	for _, transport := range credential.Transport {
		transports = append(transports, string(transport))
	}
	raw, _ := json.Marshal(transports)

	return string(raw)
}

func storePasskey(ctx context.Context, userID int64, credential *webauthn.Credential, name string) (models.Passkey, error) {
	raw, err := json.Marshal(credential)
	if err != nil {
		return models.Passkey{}, err
	}

	passkey := models.Passkey{
		UserID: userID, CredentialID: credential.ID, Credential: string(raw),
		SignCount: int64(credential.Authenticator.SignCount), Transports: transportsJSON(credential), Name: name,
	}

	return passkey, model.Create(ctx, &passkey)
}

func loadPasskeyUser(ctx context.Context, user models.User) (services.PasskeyUser, error) {
	passkeys, err := model.Query[models.Passkey]().Where("user_id", "=", user.ID).OrderBy("id").Get(ctx)
	if err != nil {
		return services.PasskeyUser{}, err
	}

	return services.NewPasskeyUser(user, passkeys)
}

// BeginLogin starts a discoverable (username-less) sign-in ceremony.
func BeginLogin(ctx context.Context, wa *webauthn.WebAuthn) (*protocol.CredentialAssertion, error) {
	assertion, session, err := wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationPreferred))
	if err != nil {
		return nil, err
	}

	return assertion, storeChallenge(ctx, flowLogin, nil, session, nil)
}

var errCounterRaced = errors.New("actions: sign count moved concurrently")

// FinishLogin verifies an assertion. Only active accounts can sign in, and a sign count that
// does not move forward is treated as a cloned authenticator.
func FinishLogin(ctx context.Context, wa *webauthn.WebAuthn, src Source, body []byte) (models.User, error) {
	parsed, err := protocol.ParseCredentialRequestResponseBody(bytes.NewReader(body))
	if err != nil {
		return models.User{}, ErrMalformedResponse
	}
	state, _, err := consumeChallenge(ctx, flowLogin, parsed.Response.CollectedClientData.Challenge)
	if err != nil {
		return models.User{}, err
	}

	var loaded *services.PasskeyUser
	handler := func(_, userHandle []byte) (webauthn.User, error) {
		user, err := model.Query[models.User]().
			Where("webauthn_handle", "=", services.EncodeHandle(userHandle)).
			Where("status", "=", models.StatusActive).
			WhereNull("suspended_at").
			First(ctx)
		if err != nil {
			return nil, err
		}
		passkeyUser, err := loadPasskeyUser(ctx, user)
		if err != nil {
			return nil, err
		}
		loaded = &passkeyUser

		return passkeyUser, nil
	}

	_, credential, err := wa.ValidatePasskeyLogin(handler, state.Session, parsed)
	if err != nil || loaded == nil {
		reason := "unknown account or credential"
		if err != nil {
			reason = err.Error()
		}
		RecordOutside(ctx, Entry{Action: "passkey.login_failed", TargetType: "passkey", TargetID: "", Metadata: src.with(map[string]any{"error": reason})})

		return models.User{}, ErrSignInFailed
	}

	received := int64(parsed.Response.AuthenticatorData.Counter)
	stored := storedSignCount(loaded, credential.ID)
	if credential.Authenticator.CloneWarning || (stored > 0 && received <= stored) {
		cloneDetected(ctx, src, loaded.User, credential.ID, stored, received, false)

		return models.User{}, ErrCloneDetected
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		return recordPasskeyUse(ctx, credential, stored, received)
	})
	switch {
	case errors.Is(err, errCounterRaced):
		cloneDetected(ctx, src, loaded.User, credential.ID, stored, received, true)

		return models.User{}, ErrCloneDetected
	case err != nil:
		return models.User{}, err
	}

	RecordOutside(ctx, Entry{Actor: &loaded.User.ID, Action: "passkey.login", TargetType: "user", TargetID: idString(loaded.User.ID), Metadata: src.with(nil)})

	return loaded.User, nil
}

func storedSignCount(user *services.PasskeyUser, credentialID []byte) int64 {
	for _, credential := range user.Credentials {
		if bytes.Equal(credential.ID, credentialID) {
			return int64(credential.Authenticator.SignCount)
		}
	}

	return 0
}

// cloneDetected is recorded outside any transaction so the evidence survives a rollback.
func cloneDetected(ctx context.Context, src Source, user models.User, credentialID []byte, stored, received int64, raced bool) {
	RecordOutside(ctx, Entry{
		Actor: &user.ID, Action: "passkey.clone_detected", TargetType: "user", TargetID: idString(user.ID),
		Metadata: src.with(map[string]any{"stored": stored, "received": received, "raced": raced, "credential_id": services.EncodeHandle(credentialID)}),
	})
}

// recordPasskeyUse moves the counter forward atomically: an assertion that lost the race to a
// concurrent one fails the conditional update. A 0/0 authenticator (synced passkeys) never counts.
func recordPasskeyUse(ctx context.Context, credential *webauthn.Credential, stored, received int64) error {
	now := time.Now().UTC()
	if stored == 0 && received == 0 {
		_, err := db.Exec(ctx, "update passkeys set last_used_at = ?, updated_at = ? where credential_id = ?", now, now, credential.ID)

		return err
	}

	raw, err := json.Marshal(credential)
	if err != nil {
		return err
	}
	res, err := db.Exec(ctx,
		"update passkeys set sign_count = ?, credential = ?, last_used_at = ?, updated_at = ? where credential_id = ? and sign_count < ?",
		received, string(raw), now, now, credential.ID, received)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errCounterRaced
	}

	return nil
}

// BeginAddPasskey starts registering another passkey for a signed-in user.
func BeginAddPasskey(ctx context.Context, wa *webauthn.WebAuthn, user models.User, name string) (*protocol.CredentialCreation, error) {
	if err := authorize(ctx, &user, policies.ManageOwnPasskeys()); err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, reject(http.StatusUnprocessableEntity, "name", "Give the passkey a name.")
	}

	if err := ensureHandle(ctx, &user); err != nil {
		return nil, err
	}
	passkeyUser, err := loadPasskeyUser(ctx, user)
	if err != nil {
		return nil, err
	}
	options := append(registrationOptions(), webauthn.WithExclusions(webauthn.Credentials(passkeyUser.Credentials).CredentialDescriptors()))
	creation, session, err := wa.BeginRegistration(passkeyUser, options...)
	if err != nil {
		return nil, err
	}

	return creation, storeChallenge(ctx, flowAddPasskey, &user.ID, session, map[string]string{"name": name})
}

func FinishAddPasskey(ctx context.Context, wa *webauthn.WebAuthn, src Source, user models.User, body []byte) (models.Passkey, error) {
	if err := authorize(ctx, &user, policies.ManageOwnPasskeys()); err != nil {
		return models.Passkey{}, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBody(bytes.NewReader(body))
	if err != nil {
		return models.Passkey{}, ErrMalformedResponse
	}
	state, owner, err := consumeChallenge(ctx, flowAddPasskey, parsed.Response.CollectedClientData.Challenge)
	if err != nil {
		return models.Passkey{}, err
	}
	if owner == nil || *owner != user.ID {
		return models.Passkey{}, ErrChallengeUnavailable
	}
	data, err := decodeData[map[string]string](state)
	if err != nil {
		return models.Passkey{}, err
	}

	passkeyUser, err := loadPasskeyUser(ctx, user)
	if err != nil {
		return models.Passkey{}, err
	}
	credential, err := wa.CreateCredential(passkeyUser, state.Session, parsed)
	if err != nil {
		RecordOutside(ctx, Entry{Actor: &user.ID, Action: "passkey.add_failed", TargetType: "user", TargetID: idString(user.ID), Metadata: src.with(map[string]any{"error": err.Error()})})

		return models.Passkey{}, ErrPasskeyRejected
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.Passkey, error) {
		passkey, err := storePasskey(ctx, user.ID, credential, data["name"])
		if err != nil {
			return models.Passkey{}, err
		}

		return passkey, Record(ctx, Entry{Actor: &user.ID, Action: "passkey.added", TargetType: "passkey", TargetID: idString(passkey.ID), Metadata: src.with(map[string]any{"name": passkey.Name})})
	})
}

func RenamePasskey(ctx context.Context, user models.User, passkey *models.Passkey, name string) error {
	if err := authorize(ctx, &user, policies.DeleteOwnPasskey(passkey)); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return reject(http.StatusUnprocessableEntity, "name", "Give the passkey a name.")
	}

	return model.Update(ctx, passkey, db.Values{"name": name})
}

// DeletePasskey refuses to remove a user's last passkey, which would lock them out.
func DeletePasskey(ctx context.Context, user models.User, passkey *models.Passkey) error {
	if err := authorize(ctx, &user, policies.DeleteOwnPasskey(passkey)); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		ids, err := model.Query[models.Passkey]().Where("user_id", "=", user.ID).OrderBy("id").LockForUpdate().Pluck[int64](ctx, "id")
		if err != nil {
			return err
		}
		if len(ids) <= 1 {
			return reject(http.StatusUnprocessableEntity, "passkey", "You cannot delete your last passkey. Add another one first.")
		}
		if _, err := db.Exec(ctx, "delete from passkeys where id = ? and user_id = ?", passkey.ID, user.ID); err != nil {
			return err
		}

		return Record(ctx, Entry{Actor: &user.ID, Action: "passkey.deleted", TargetType: "passkey", TargetID: idString(passkey.ID), Metadata: map[string]any{"name": passkey.Name}})
	})
}

// ensureHandle gives a user created without a passkey (a seeded account, for example) the
// WebAuthn user handle every registration needs.
func ensureHandle(ctx context.Context, user *models.User) error {
	if user.WebAuthnHandle != nil {
		return nil
	}

	handle := services.EncodeHandle(randomBytes(64))
	if _, err := db.Exec(ctx, "update users set webauthn_handle = ? where id = ? and webauthn_handle is null", handle, user.ID); err != nil {
		return err
	}
	fresh, err := model.Find[models.User](ctx, user.ID)
	if err != nil {
		return err
	}
	*user = fresh

	return nil
}
