package apitokens

import (
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type form struct {
	Name       string     `json:"name"`
	Scopes     []string   `json:"scopes"`
	ProjectIDs []int64    `json:"project_ids"`
	ExpiresAt  *time.Time `json:"expires_at"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Scopes, rule.Required, rule.Max(len(models.Scopes))),
		rule.Field(&f.ProjectIDs, rule.Max(100)),
	)
}

// Index lists the signed-in user's personal access tokens. Their hashes are never sent.
func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	tokens, err := actions.ListUserPATs(r, user)
	if err != nil {
		return actions.Respond(err)
	}
	if tokens == nil {
		tokens = []models.PersonalAccessToken{}
	}
	if r.WantsJSON() {
		return web.JSON(map[string]any{"tokens": tokens})
	}
	projects, err := actions.ListViewableProjects(r, user)
	if err != nil {
		return actions.Respond(err)
	}
	if projects == nil {
		projects = []models.Project{}
	}

	return inertia.Render("Settings/Tokens", inertia.Props{
		"tokens":   tokens,
		"projects": projects,
		"scopes":   models.Scopes,
	})
}

// Store issues a token and returns its plaintext, which is never shown again.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	issued, err := actions.CreatePAT(r, models.CurrentUser(r), actions.PATInput{
		Name: form.Name, Scopes: form.Scopes, ProjectIDs: form.ProjectIDs, ExpiresAt: form.ExpiresAt,
	})
	if err != nil {
		return actions.Respond(err)
	}

	return web.JSON(issued).WithStatus(201)
}

// Destroy revokes a token at once.
func Destroy(r *web.Request) *web.Response {
	pat, err := model.FromRoute[models.PersonalAccessToken](r, "token")
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.RevokePAT(r, models.CurrentUser(r), &pat); err != nil {
		return actions.Respond(err)
	}

	return web.NoContent()
}
