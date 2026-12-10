// Package passkeys holds the WebAuthn account rules shared by the registration
// and login handlers: registration mode, invitations, credentials and audit.
package passkeys

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

const (
	InviteOnly = "invite_only"
	OpenSignup = "open_signup"
)

var (
	ErrRegistrationClosed = errors.New("passkeys: registration is closed")
	ErrInviteUnavailable  = errors.New("passkeys: invitation is unavailable")
)

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])
}

func NewToken() string {
	return base64.RawURLEncoding.EncodeToString(randomBytes(32))
}

func NewUserHandle() []byte {
	return randomBytes(64)
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)

	return b
}

func RegistrationMode(ctx context.Context) (string, error) {
	return db.SelectOne[string](ctx, "select value from app_settings where name = 'registration_mode'")
}

// FindUsableInvite returns the invitation for a raw token when it is neither used, revoked nor expired.
func FindUsableInvite(ctx context.Context, token string) (*models.Invitation, error) {
	invites, err := db.Select[models.Invitation](ctx,
		"select * from invitations where token_hash = ? and used_at is null and revoked_at is null and expires_at > ?",
		HashToken(token), time.Now().UTC())
	if err != nil || len(invites) == 0 {
		return nil, err
	}

	return &invites[0], nil
}

// ConsumeInvite marks an invitation used by userID. It succeeds for exactly one caller.
func ConsumeInvite(ctx context.Context, inviteID, userID int64) error {
	now := time.Now().UTC()
	res, err := db.Exec(ctx,
		"update invitations set used_at = ?, used_by_user_id = ?, updated_at = ? "+
			"where id = ? and used_at is null and revoked_at is null and expires_at > ?",
		now, userID, now, inviteID, now)
	if err != nil {
		return err
	}

	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return ErrInviteUnavailable
	}

	return nil
}

// Audit records an event outside any surrounding transaction so it survives a rollback.
func Audit(r *web.Request, userID *int64, event string, metadata map[string]any) {
	var meta *string
	if len(metadata) > 0 {
		raw, _ := json.Marshal(metadata)
		meta = new(string(raw))
	}

	ua := r.UserAgent()
	ip := r.IP()
	entry := models.AuditLog{UserID: userID, Event: event, IP: &ip, UserAgent: &ua, Metadata: meta}
	_ = model.Create(db.Outside(r), &entry)
}

// User adapts a models.User and its passkeys to webauthn.User.
type User struct {
	Model       models.User
	Handle      []byte
	Credentials []webauthn.Credential
}

func (u User) WebAuthnID() []byte                         { return u.Handle }
func (u User) WebAuthnName() string                       { return u.Model.Email }
func (u User) WebAuthnDisplayName() string                { return u.Model.Name }
func (u User) WebAuthnCredentials() []webauthn.Credential { return u.Credentials }

func EncodeHandle(handle []byte) string { return base64.RawURLEncoding.EncodeToString(handle) }

// LoadUserByHandle finds the user for a WebAuthn user handle together with their passkeys.
func LoadUserByHandle(ctx context.Context, handle []byte) (*User, error) {
	users, err := db.Select[models.User](ctx, "select * from users where webauthn_handle = ?", EncodeHandle(handle))
	if err != nil {
		return nil, err
	}
	if len(users) == 0 {
		return nil, sql.ErrNoRows
	}

	rows, err := db.Select[models.Passkey](ctx, "select * from passkeys where user_id = ?", users[0].ID)
	if err != nil {
		return nil, err
	}

	creds := make([]webauthn.Credential, 0, len(rows))
	for _, row := range rows {
		var c webauthn.Credential
		if err := json.Unmarshal([]byte(row.Credential), &c); err != nil {
			return nil, err
		}
		// sign_count is authoritative; the JSON blob only carries the keys and flags.
		c.Authenticator.SignCount = uint32(row.SignCount)
		creds = append(creds, c)
	}

	return &User{Model: users[0], Handle: handle, Credentials: creds}, nil
}

func UserIDString(id int64) string { return strconv.FormatInt(id, 10) }

// Store saves a new credential for a user.
func Store(ctx context.Context, userID int64, credential *webauthn.Credential, name string) error {
	raw, err := json.Marshal(credential)
	if err != nil {
		return err
	}

	row := models.Passkey{
		UserID:       userID,
		CredentialID: base64.RawURLEncoding.EncodeToString(credential.ID),
		Credential:   string(raw),
		SignCount:    int64(credential.Authenticator.SignCount),
		Name:         name,
	}

	return model.Create(ctx, &row)
}
