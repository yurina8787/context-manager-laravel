package adminpasskeyrecoveries

import (
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/policies"
)

type issued struct {
	URL       string    `json:"url"`
	Guidance  string    `json:"guidance"`
	ExpiresAt time.Time `json:"expires_at"`
	User      string    `json:"user"`
}

// Store issues a single-use passkey recovery link for a user who lost their devices.
func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.IssuePasskeyRecovery()); err != nil {
		return web.Fail(err)
	}
	target, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return web.Fail(err)
	}

	recovery, err := actions.IssueRecovery(r, models.CurrentUser(r), target)
	if err != nil {
		return actions.Respond(err)
	}

	return web.JSON(issued{
		URL: recovery.URL(r), Guidance: actions.RecoveryGuidance(r, recovery), ExpiresAt: recovery.ExpiresAt, User: target.Email,
	}).WithStatus(201)
}
