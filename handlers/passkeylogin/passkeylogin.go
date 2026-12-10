package passkeylogin

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/passkeys"
	"app/services"
)

const sessionKey = "passkey_login"

func Create(r *web.Request) *web.Response {
	return inertia.Render("Passkeys/Login", nil)
}

func Challenge(r *web.Request) *web.Response {
	assertion, session, err := services.From(r).WebAuthn.BeginDiscoverableLogin(
		webauthn.WithUserVerification(protocol.VerificationPreferred),
	)
	if err != nil {
		return web.Fail(err)
	}

	r.Session().Put(sessionKey, session)

	return web.JSON(assertion)
}

func Verify(r *web.Request) *web.Response {
	session, ok := r.Session().Pull[webauthn.SessionData](sessionKey)
	if !ok {
		return web.Abortf(http.StatusBadRequest, "No sign-in is in progress. Start again.")
	}

	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}
	parsed, err := protocol.ParseCredentialRequestResponseBody(bytes.NewReader(raw))
	if err != nil {
		return web.Abortf(http.StatusBadRequest, "The passkey response is malformed.")
	}

	var loaded *passkeys.User
	found := func(_, userHandle []byte) (webauthn.User, error) {
		user, err := passkeys.LoadUserByHandle(r, userHandle)
		loaded = user

		return user, err
	}

	wa := services.From(r).WebAuthn
	_, credential, err := wa.ValidatePasskeyLogin(found, session, parsed)
	if err != nil || loaded == nil {
		passkeys.Audit(r, nil, "passkey.login_failed", map[string]any{"error": errString(err)})

		return web.Abortf(http.StatusUnauthorized, "The passkey could not be verified.")
	}

	received := int64(parsed.Response.AuthenticatorData.Counter)
	stored := storedCount(loaded, credential.ID)
	if credential.Authenticator.CloneWarning || (stored > 0 && received <= stored) {
		passkeys.Audit(r, &loaded.Model.ID, "passkey.clone_detected", map[string]any{
			"credential_id": base64.RawURLEncoding.EncodeToString(credential.ID),
			"stored":        stored,
			"received":      received,
		})

		return web.Abortf(http.StatusForbidden, "This passkey was rejected. Contact an administrator.")
	}

	if err := db.Transaction(r, func(ctx context.Context) error {
		return recordUse(ctx, credential, stored, received)
	}); err != nil {
		if errors.Is(err, errCounterRaced) {
			passkeys.Audit(r, &loaded.Model.ID, "passkey.clone_detected", map[string]any{"stored": stored, "received": received, "race": true})

			return web.Abortf(http.StatusForbidden, "This passkey was rejected. Contact an administrator.")
		}

		return web.Fail(err)
	}

	if err := auth.Login(r, &loaded.Model, false); err != nil {
		return web.Fail(err)
	}
	passkeys.Audit(r, &loaded.Model.ID, "passkey.login", nil)

	return web.JSON(map[string]string{"redirect": "/dashboard"})
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/login")
}

var errCounterRaced = errors.New("passkeys: sign count moved concurrently")

func storedCount(user *passkeys.User, credentialID []byte) int64 {
	for _, c := range user.Credentials {
		if bytes.Equal(c.ID, credentialID) {
			return int64(c.Authenticator.SignCount)
		}
	}

	return 0
}

// recordUse advances the counter atomically: a concurrent assertion that already moved it forward loses.
func recordUse(ctx context.Context, credential *webauthn.Credential, stored, received int64) error {
	blob, err := json.Marshal(credential)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	id := base64.RawURLEncoding.EncodeToString(credential.ID)
	if received == 0 && stored == 0 {
		_, err = db.Exec(ctx, "update passkeys set last_used_at = ?, updated_at = ? where credential_id = ?", now, now, id)

		return err
	}

	res, err := db.Exec(ctx,
		"update passkeys set sign_count = ?, credential = ?, last_used_at = ?, updated_at = ? where credential_id = ? and sign_count < ?",
		received, string(blob), now, now, id, received)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errCounterRaced
	}

	return nil
}

func errString(err error) string {
	if err == nil {
		return "unknown user"
	}

	return err.Error()
}
