package apidocuments

import (
	"time"

	"go.laravel.com/web"

	"app/actions"
	"app/authguard"
	"app/models"
)

// form is a partial document: fields left out keep their stored value.
// Evidence is required when creating a document, preserved on partial updates when omitted, and rejected if explicitly cleared.
type form struct {
	Title             *string    `json:"title"`
	Summary           *string    `json:"summary"`
	Category          *string    `json:"category"`
	Status            *string    `json:"status"`
	Format            *string    `json:"format"`
	Tags              *[]string  `json:"tags"`
	Evidence          *[]string  `json:"evidence"`
	Body              *string    `json:"body"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt"`
}

func writable(r *web.Request) (models.Project, error) {
	return actions.FindTokenProject(r, models.ScopeDocsWrite, r.PathValue("project"))
}

// Update creates the document or merges the given fields into it, signed "{user} (via {token})".
func Update(r *web.Request) *web.Response {
	project, err := writable(r)
	if err != nil {
		return actions.Respond(err)
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	result, err := actions.PartialUpsertDocument(r, models.CurrentUser(r), &project, actions.PartialDocumentInput{
		Slug: r.PathValue("slug"), Title: form.Title, Summary: form.Summary, Category: form.Category, Status: form.Status,
		Format: form.Format, Tags: form.Tags, Evidence: form.Evidence, Body: form.Body,
		ExpectedUpdatedAt: form.ExpectedUpdatedAt, ViaPATName: authguard.PATFrom(r).Name,
	})
	if err != nil {
		return actions.Respond(err)
	}

	res := web.JSON(map[string]any{"document": result.Document})
	if result.Created {
		return res.WithStatus(201)
	}

	return res
}

func Destroy(r *web.Request) *web.Response {
	project, err := writable(r)
	if err != nil {
		return actions.Respond(err)
	}
	user := models.CurrentUser(r)
	doc, err := actions.GetProjectDocumentBySlug(r, user, &project, r.PathValue("slug"))
	if err != nil {
		return actions.Respond(err)
	}
	if err := actions.DeleteDocument(r, user, &project, &doc); err != nil {
		return actions.Respond(err)
	}

	return web.NoContent()
}
