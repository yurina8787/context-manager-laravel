// Package actions holds the transactional use cases of the application. Handlers and
// commands authorize with policies, then call an action to do the work.
package actions

import (
	"errors"
	"net/http"

	"go.laravel.com/web"
)

// Rejection is a refusal the client should see. It carries its HTTP status, so
// web.Fail responds with it.
type Rejection struct {
	Status  int
	Field   string
	Message string
}

func (e *Rejection) Error() string   { return e.Message }
func (e *Rejection) StatusCode() int { return e.Status }

var (
	ErrRegistrationClosed   = &Rejection{Status: http.StatusForbidden, Message: "Registration is by invitation only."}
	ErrInvitationRejected   = &Rejection{Status: http.StatusForbidden, Message: "This invitation cannot be used."}
	ErrInviteUnavailable    = &Rejection{Status: http.StatusConflict, Message: "This invitation has already been used, revoked or has expired."}
	ErrChallengeUnavailable = &Rejection{Status: http.StatusBadRequest, Message: "No ceremony is in progress. Start again."}
	ErrMalformedResponse    = &Rejection{Status: http.StatusBadRequest, Message: "The passkey response is malformed."}
	ErrPasskeyRejected      = &Rejection{Status: http.StatusBadRequest, Message: "The passkey could not be verified."}
	ErrSignInFailed         = &Rejection{Status: http.StatusUnauthorized, Message: "The passkey could not be verified."}
	ErrCloneDetected        = &Rejection{Status: http.StatusForbidden, Message: "This passkey was rejected. Contact an administrator."}
	ErrEmailTaken           = &Rejection{Status: http.StatusConflict, Message: "That email address is already registered."}
	ErrRecoveryUnavailable  = &Rejection{Status: http.StatusConflict, Message: "This recovery link has already been used, revoked or has expired."}
)

func reject(status int, field, message string) *Rejection {
	return &Rejection{Status: status, Field: field, Message: message}
}

// Respond turns an action's error into a response. A refusal tied to a form field
// becomes a validation error, so Inertia pages show it next to the field.
func Respond(err error) *web.Response {
	if rejection, ok := errors.AsType[*Rejection](err); ok && rejection.Field != "" && rejection.Status == http.StatusUnprocessableEntity {
		return web.Invalid(rejection.Field, rejection.Message)
	}

	return web.Fail(err)
}

func isRejection(err error, target *Rejection) bool { return errors.Is(err, target) }
