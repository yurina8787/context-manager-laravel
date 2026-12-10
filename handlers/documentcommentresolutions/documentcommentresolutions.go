package documentcommentresolutions

import (
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type form struct {
	// Resolved defaults to true. Send false to reopen the thread.
	Resolved *bool `json:"resolved"`
}

func (f *form) Rules() validation.Rules { return validation.For(f) }

// Store resolves a comment, or reopens it when the request says resolved: false.
func Store(r *web.Request) *web.Response {
	project, err := model.FromRouteBy[models.Project](r, "project", "slug")
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	doc, err := actions.GetProjectDocumentBySlug(r, user, &project, r.PathValue("slug"))
	if err != nil {
		return actions.Respond(err)
	}
	comment, err := model.Query[models.DocumentComment]().Where("document_id", "=", doc.ID).FromRoute(r, "comment")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	resolved := form.Resolved == nil || *form.Resolved
	if err := actions.ResolveComment(r, user, &project, &doc, &comment, resolved); err != nil {
		return actions.Respond(err)
	}

	return web.JSON(map[string]any{"comment": comment})
}
