package apidocuments

import (
	"net/http"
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

// writable finds the route's project after checking the token may write documents there.
func writable(r *web.Request) (models.Project, error) {
	pat := authguard.PATFrom(r)
	if err := authguard.AuthorizePAT(r, pat, models.ScopeDocsWrite, 0); err != nil {
		return models.Project{}, err
	}
	project, err := actions.FindProject(r, models.CurrentUser(r), r.PathValue("project"))
	if err != nil {
		return models.Project{}, err
	}

	return project, authguard.AuthorizePAT(r, pat, models.ScopeDocsWrite, project.ID)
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
	if form.Evidence != nil && len(*form.Evidence) > 50 {
		return actions.Respond(&actions.Rejection{Status: http.StatusUnprocessableEntity, Field: "evidence", Message: "Provide at most 50 evidence entries."})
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
