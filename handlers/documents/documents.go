package documents

import (
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/policies"
)

type form struct {
	Slug              string     `json:"slug"`
	Title             string     `json:"title"`
	Summary           string     `json:"summary"`
	Category          string     `json:"category"`
	Status            string     `json:"status"`
	Format            string     `json:"format"`
	Tags              []string   `json:"tags"`
	Evidence          []string   `json:"evidence"`
	Body              string     `json:"body"`
	ExpectedUpdatedAt *time.Time `json:"expectedUpdatedAt"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Slug, rule.Required, rule.Max(120)),
		rule.Field(&f.Title, rule.Required, rule.Max(200)),
		rule.Field(&f.Body, rule.Max(actions.MaxDocumentBodyChars)),
	)
}

func (f *form) input() actions.DocumentInput {
	return actions.DocumentInput{
		Slug: f.Slug, Title: f.Title, Summary: f.Summary, Category: f.Category, Status: f.Status, Format: f.Format,
		Tags: f.Tags, Evidence: f.Evidence, Body: f.Body, ExpectedUpdatedAt: f.ExpectedUpdatedAt,
	}
}

func projectOf(r *web.Request) (models.Project, error) {
	return model.FromRouteBy[models.Project](r, "project", "slug")
}

// Index lists the project's formal documents with the ER graphs built from them.
func Index(r *web.Request) *web.Response {
	project, err := projectOf(r)
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	docs, err := actions.ListProjectDocuments(r, user, &project)
	if err != nil {
		return actions.Respond(err)
	}
	snapshot, err := actions.BuildProjectAtlas(r, user, &project)
	if err != nil {
		return actions.Respond(err)
	}

	return web.JSON(map[string]any{"documents": docs, "atlas": snapshot})
}

func Show(r *web.Request) *web.Response {
	project, err := projectOf(r)
	if err != nil {
		return web.Fail(err)
	}
	doc, err := actions.GetProjectDocumentBySlug(r, models.CurrentUser(r), &project, r.PathValue("slug"))
	if err != nil {
		return actions.Respond(err)
	}

	return web.JSON(map[string]any{"document": doc})
}

// Store creates the document with the given slug, or updates it when it exists.
func Store(r *web.Request) *web.Response {
	project, err := projectOf(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, policies.UpsertDocument(&project)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	result, err := actions.UpsertDocument(r, user, &project, form.input())
	if err != nil {
		return actions.Respond(err)
	}
	snapshot, err := actions.BuildProjectAtlas(r, user, &project)
	if err != nil {
		return actions.Respond(err)
	}

	res := web.JSON(map[string]any{"document": result.Document, "atlas": snapshot})
	if result.Created {
		return res.WithStatus(201)
	}

	return res
}

func Destroy(r *web.Request) *web.Response {
	project, err := projectOf(r)
	if err != nil {
		return web.Fail(err)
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
