package passkeyregistration

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/passkeys"
	"app/services"
)

const sessionKey = "passkey_register"

type challengeForm struct {
	Name        string `json:"name"`
	Email       string `json:"email" transform:"lowercase"`
	InviteToken string `json:"invite_token"`
}

func (f *challengeForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, model.Unique[models.User]()),
	)
}

// pending is what the challenge step leaves in the session for the verify step.
type pending struct {
	Session  webauthn.SessionData `json:"session"`
	Handle   []byte               `json:"handle"`
	Name     string               `json:"name"`
	Email    string               `json:"email"`
	InviteID int64                `json:"invite_id"`
}

func Create(r *web.Request) *web.Response {
	return inertia.Render("Passkeys/Register", inertia.Props{"inviteToken": r.URL.Query().Get("invite")})
}

// Challenge starts a registration ceremony. Stage 1 of the invite-only gate lives here.
func Challenge(r *web.Request) *web.Response {
	form, err := r.Validate[challengeForm]()
	if err != nil {
		return web.Fail(err)
	}

	mode, err := passkeys.RegistrationMode(r)
	if err != nil {
		return web.Fail(err)
	}

	var inviteID int64
	if mode != passkeys.OpenSignup {
		invite, err := passkeys.FindUsableInvite(r, form.InviteToken)
		if err != nil {
			return web.Fail(err)
		}
		if invite == nil || (invite.Email != nil && *invite.Email != form.Email) {
			passkeys.Audit(r, nil, "passkey.register_rejected", map[string]any{"stage": "challenge", "mode": mode})

			return web.Abortf(http.StatusForbidden, "Registration is by invitation only.")
		}
		inviteID = invite.ID
	}

	user := passkeys.User{Model: models.User{Name: form.Name, Email: form.Email}, Handle: passkeys.NewUserHandle()}
	creation, session, err := services.From(r).WebAuthn.BeginRegistration(user,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationPreferred,
		}),
	)
	if err != nil {
		return web.Fail(err)
	}

	r.Session().Put(sessionKey, pending{
		Session: *session, Handle: user.Handle, Name: form.Name, Email: form.Email, InviteID: inviteID,
	})

	return web.JSON(creation)
}

// Verify finishes the ceremony. Stage 2 of the invite-only gate re-checks everything inside the transaction.
func Verify(r *web.Request) *web.Response {
	// Pull, not Get: a challenge is single-use whether or not verification succeeds.
	state, ok := r.Session().Pull[pending](sessionKey)
	if !ok {
		return web.Abortf(http.StatusBadRequest, "No registration is in progress. Start again.")
	}

	user := passkeys.User{Model: models.User{Name: state.Name, Email: state.Email}, Handle: state.Handle}
	credential, err := services.From(r).WebAuthn.FinishRegistration(user, state.Session, r.Request)
	if err != nil {
		passkeys.Audit(r, nil, "passkey.register_failed", map[string]any{"error": err.Error()})

		return web.Abortf(http.StatusBadRequest, "The passkey could not be verified.")
	}

	created, err := db.TransactionValue(r, func(ctx context.Context) (models.User, error) {
		return register(ctx, state, credential)
	})
	switch {
	case errors.Is(err, passkeys.ErrRegistrationClosed):
		passkeys.Audit(r, nil, "passkey.register_rejected", map[string]any{"stage": "verify"})

		return web.Abortf(http.StatusForbidden, "Registration is by invitation only.")
	case errors.Is(err, passkeys.ErrInviteUnavailable):
		passkeys.Audit(r, nil, "passkey.register_rejected", map[string]any{"stage": "verify", "reason": "invite_unavailable"})

		return web.Abortf(http.StatusConflict, "This invitation has already been used or has expired.")
	case err != nil:
		return web.Fail(err)
	}

	if err := auth.Login(r, &created, false); err != nil {
		return web.Fail(err)
	}
	passkeys.Audit(r, &created.ID, "passkey.registered", nil)

	return web.JSON(map[string]string{"redirect": "/dashboard"})
}

func register(ctx context.Context, state pending, credential *webauthn.Credential) (models.User, error) {
	mode, err := passkeys.RegistrationMode(ctx)
	if err != nil {
		return models.User{}, err
	}
	if mode != passkeys.OpenSignup && state.InviteID == 0 {
		return models.User{}, passkeys.ErrRegistrationClosed
	}

	handle := passkeys.EncodeHandle(state.Handle)
	user := models.User{
		Name: state.Name, Email: state.Email, Password: "!", WebAuthnHandle: &handle, Role: "member",
		EmailVerifiedAt: new(time.Now().UTC()),
	}
	if err := model.Create(ctx, &user); err != nil {
		return models.User{}, err
	}

	if mode != passkeys.OpenSignup {
		if err := passkeys.ConsumeInvite(ctx, state.InviteID, user.ID); err != nil {
			return models.User{}, err
		}
	}

	if err := passkeys.Store(ctx, user.ID, credential, "Passkey"); err != nil {
		return models.User{}, err
	}

	return user, nil
}
