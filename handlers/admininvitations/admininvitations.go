package admininvitations

import (
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/policies"
)

type row struct {
	models.Invitation
	State string `json:"state"`
}

func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageInvitations()); err != nil {
		return web.Fail(err)
	}

	invitations, err := model.Query[models.Invitation]().OrderByDesc("id").Limit(200).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	now := time.Now().UTC()
	rows := make([]row, 0, len(invitations))
	for _, invitation := range invitations {
		rows = append(rows, row{Invitation: invitation, State: invitation.State(now)})
	}

	projects, err := model.Query[models.Project]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Invitations", inertia.Props{"invitations": rows, "projects": projects})
}

type form struct {
	Email           string  `json:"email" transform:"lowercase"`
	SystemRole      string  `json:"system_role"`
	ProjectID       *int64  `json:"project_id"`
	ProjectRole     *string `json:"project_role"`
	RequireApproval bool    `json:"require_approval"`
	WithCode        bool    `json:"with_code"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.SystemRole, rule.Required),
	)
}

func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageInvitations()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	issued, err := actions.IssueInvitation(r, models.CurrentUser(r), actions.InviteInput{
		Email: form.Email, SystemRole: form.SystemRole, ProjectID: form.ProjectID, ProjectRole: form.ProjectRole,
		RequireApproval: form.RequireApproval, WithCode: form.WithCode,
	})
	if err != nil {
		return actions.Respond(err)
	}

	return web.JSON(actions.Disclose(r, issued)).WithStatus(201)
}

// Destroy revokes an invitation.
func Destroy(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageInvitations()); err != nil {
		return web.Fail(err)
	}
	invitation, err := model.FromRoute[models.Invitation](r, "invitation")
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.RevokeInvitation(r, models.CurrentUser(r), &invitation); err != nil {
		return actions.Respond(err)
	}

	return web.Back()
}
