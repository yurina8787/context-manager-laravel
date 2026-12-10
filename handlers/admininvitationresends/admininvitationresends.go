package admininvitationresends

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/policies"
)

// Store replaces an invitation with a fresh link for the same address.
func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageInvitations()); err != nil {
		return web.Fail(err)
	}
	invitation, err := model.FromRoute[models.Invitation](r, "invitation")
	if err != nil {
		return web.Fail(err)
	}

	issued, err := actions.ResendInvitation(r, models.CurrentUser(r), &invitation)
	if err != nil {
		return actions.Respond(err)
	}

	return web.JSON(actions.Disclose(r, issued)).WithStatus(201)
}
