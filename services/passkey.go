package services

import (
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/go-webauthn/webauthn/webauthn"

	"app/models"
)

// PasskeyUser adapts a models.User and its passkeys to webauthn.User.
type PasskeyUser struct {
	User        models.User
	Handle      []byte
	Credentials []webauthn.Credential
}

func (u PasskeyUser) WebAuthnID() []byte                         { return u.Handle }
func (u PasskeyUser) WebAuthnName() string                       { return u.User.Email }
func (u PasskeyUser) WebAuthnDisplayName() string                { return u.User.Name }
func (u PasskeyUser) WebAuthnCredentials() []webauthn.Credential { return u.Credentials }

func EncodeHandle(handle []byte) string { return base64.RawURLEncoding.EncodeToString(handle) }

// NewPasskeyUser pairs a user with the credentials decoded from their stored passkeys.
func NewPasskeyUser(user models.User, passkeys []models.Passkey) (PasskeyUser, error) {
	handle := []byte{}
	if user.WebAuthnHandle != nil {
		decoded, err := base64.RawURLEncoding.DecodeString(*user.WebAuthnHandle)
		if err != nil {
			return PasskeyUser{}, fmt.Errorf("services: user %d has a malformed WebAuthn handle: %w", user.ID, err)
		}
		handle = decoded
	}

	credentials := make([]webauthn.Credential, 0, len(passkeys))
	for _, passkey := range passkeys {
		var credential webauthn.Credential
		if err := json.Unmarshal([]byte(passkey.Credential), &credential); err != nil {
			return PasskeyUser{}, err
		}
		// sign_count is authoritative; the stored JSON only carries the keys and flags.
		credential.Authenticator.SignCount = uint32(passkey.SignCount)
		credentials = append(credentials, credential)
	}

	return PasskeyUser{User: user, Handle: handle, Credentials: credentials}, nil
}
