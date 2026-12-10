package actions

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/rate"

	"app/models"
	"app/services"
)

type RegistrationInput struct {
	Name             string
	Email            string
	InviteToken      string
	VerificationCode string
}

type registrationData struct {
	Handle   []byte `json:"handle"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	InviteID int64  `json:"invite_id"`
	OpenFlow bool   `json:"open"`
}

func registrationOptions() []webauthn.RegistrationOption {
	return []webauthn.RegistrationOption{
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationPreferred,
		}),
	}
}

// BeginRegistration is stage 1 of the registration gate: without a usable invitation it
// refuses unless registration is open, and then it creates no challenge at all.
func BeginRegistration(ctx context.Context, wa *webauthn.WebAuthn, src Source, input RegistrationInput) (*protocol.CredentialCreation, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))
	name := strings.TrimSpace(input.Name)

	mode, err := RegistrationMode(ctx)
	if err != nil {
		return nil, err
	}

	data := registrationData{Handle: randomBytes(64), Name: name, Email: email}
	switch {
	case input.InviteToken != "":
		invitation, err := FindUsableInvitation(ctx, input.InviteToken)
		if err != nil {
			return nil, err
		}
		if invitation == nil || invitation.Email != email {
			RecordOutside(ctx, Entry{Action: "registration.rejected", TargetType: "user", TargetID: email, Metadata: src.with(map[string]any{"stage": "challenge", "reason": "invitation"})})

			return nil, ErrInvitationRejected
		}
		if invitation.VerificationCodeHash != nil {
			if err := checkVerificationCode(ctx, src, invitation, input.VerificationCode); err != nil {
				return nil, err
			}
		}
		data.InviteID = invitation.ID
	case mode == models.RegistrationOpenSignup:
		data.OpenFlow = true
	default:
		RecordOutside(ctx, Entry{Action: "registration.rejected", TargetType: "user", TargetID: email, Metadata: src.with(map[string]any{"stage": "challenge", "mode": mode})})

		return nil, ErrRegistrationClosed
	}

	user := services.PasskeyUser{User: models.User{Name: name, Email: email}, Handle: data.Handle}
	creation, session, err := wa.BeginRegistration(user, registrationOptions()...)
	if err != nil {
		return nil, err
	}
	if err := storeChallenge(ctx, flowRegister, nil, session, data); err != nil {
		return nil, err
	}

	return creation, nil
}

// checkVerificationCode compares the optional 6-digit code. Wrong guesses are rate limited per
// invitation, so rotating IP addresses does not help an attacker who holds the link.
func checkVerificationCode(ctx context.Context, src Source, invitation *models.Invitation, code string) error {
	key := "invite-code:" + idString(invitation.ID)
	limit := rate.PerHour(10)
	if _, err := rate.Check(ctx, key, limit); err != nil {
		return err
	}
	if sameHash(*invitation.VerificationCodeHash, HashToken(strings.TrimSpace(code))) {
		return rate.Clear(ctx, key)
	}

	if err := rate.Hit(ctx, key, limit); err != nil {
		return err
	}
	RecordOutside(ctx, Entry{Action: "registration.rejected", TargetType: "invitation", TargetID: idString(invitation.ID), Metadata: src.with(map[string]any{"stage": "challenge", "reason": "verification_code"})})

	return reject(http.StatusForbidden, "", "The verification code is not correct.")
}

type Registered struct {
	User    models.User
	Pending bool
}

// FinishRegistration is stage 2: everything is checked again inside the transaction that creates the user.
func FinishRegistration(ctx context.Context, wa *webauthn.WebAuthn, src Source, body []byte) (Registered, error) {
	parsed, err := protocol.ParseCredentialCreationResponseBody(bytes.NewReader(body))
	if err != nil {
		return Registered{}, ErrMalformedResponse
	}
	state, _, err := consumeChallenge(ctx, flowRegister, parsed.Response.CollectedClientData.Challenge)
	if err != nil {
		return Registered{}, err
	}
	data, err := decodeData[registrationData](state)
	if err != nil {
		return Registered{}, err
	}

	user := services.PasskeyUser{User: models.User{Name: data.Name, Email: data.Email}, Handle: data.Handle}
	credential, err := wa.CreateCredential(user, state.Session, parsed)
	if err != nil {
		RecordOutside(ctx, Entry{Action: "registration.failed", TargetType: "user", TargetID: data.Email, Metadata: src.with(map[string]any{"error": err.Error()})})

		return Registered{}, ErrPasskeyRejected
	}

	registered, err := db.TransactionValue(ctx, func(ctx context.Context) (Registered, error) {
		return createRegisteredUser(ctx, data, credential)
	})
	switch {
	case err == nil:
		return registered, nil
	case isRejection(err, ErrRegistrationClosed), isRejection(err, ErrInviteUnavailable):
		RecordOutside(ctx, Entry{Action: "registration.rejected", TargetType: "user", TargetID: data.Email, Metadata: src.with(map[string]any{"stage": "verify", "reason": err.Error()})})
	}

	return Registered{}, err
}

func createRegisteredUser(ctx context.Context, data registrationData, credential *webauthn.Credential) (Registered, error) {
	user := models.User{
		Name: data.Name, Email: data.Email, SystemRole: models.RoleMember, Status: models.StatusActive,
		WebAuthnHandle: new(services.EncodeHandle(data.Handle)), EmailVerifiedAt: new(time.Now().UTC()),
	}

	var invitation *models.Invitation
	if data.InviteID != 0 {
		found, err := model.Find[models.Invitation](ctx, data.InviteID)
		if err != nil {
			return Registered{}, ErrInviteUnavailable
		}
		invitation = &found
		user.SystemRole = found.SystemRole
		if found.RequireApproval {
			user.Status = models.StatusPending
		}
	} else {
		mode, err := RegistrationMode(ctx)
		if err != nil {
			return Registered{}, err
		}
		if mode != models.RegistrationOpenSignup {
			return Registered{}, ErrRegistrationClosed
		}
		user.Status = models.StatusPending
	}

	if err := model.Create(ctx, &user); err != nil {
		if db.IsUniqueViolation(err) {
			return Registered{}, ErrEmailTaken
		}

		return Registered{}, err
	}

	if invitation != nil {
		if err := ConsumeInvitation(ctx, invitation.ID, user.ID); err != nil {
			return Registered{}, err
		}
		if invitation.DefaultProjectID != nil && invitation.DefaultProjectRole != nil {
			member := models.ProjectMember{ProjectID: *invitation.DefaultProjectID, UserID: user.ID, Role: *invitation.DefaultProjectRole}
			if err := model.Create(ctx, &member); err != nil {
				return Registered{}, err
			}
		}
	}

	if _, err := storePasskey(ctx, user.ID, credential, "Passkey"); err != nil {
		return Registered{}, err
	}

	action := "user.registered"
	if user.Status == models.StatusPending {
		action = "user.registered_pending"
	}
	err := Record(ctx, Entry{
		Actor: &user.ID, Action: action, TargetType: "user", TargetID: idString(user.ID),
		Metadata: map[string]any{"invitation_id": data.InviteID, "system_role": user.SystemRole, "status": user.Status},
	})

	return Registered{User: user, Pending: user.Status == models.StatusPending}, err
}
