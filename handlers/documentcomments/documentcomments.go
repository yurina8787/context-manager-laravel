package documentcomments

import (
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type form struct {
	AnchorNode *string `json:"anchor_node"`
	Body       string  `json:"body"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body, rule.Required, rule.Max(10000)),
		rule.Field(&f.AnchorNode, rule.Max(255)),
	)
}

// documentOf finds the project and the document whose comments the request is about.
func documentOf(r *web.Request) (models.Project, models.Document, *web.Response) {
	project, err := model.FromRouteBy[models.Project](r, "project", "slug")
	if err != nil {
		return project, models.Document{}, web.Fail(err)
	}
	doc, err := actions.GetProjectDocumentBySlug(r, models.CurrentUser(r), &project, r.PathValue("slug"))
	if err != nil {
		return project, doc, actions.Respond(err)
	}

	return project, doc, nil
}

func commentOf(r *web.Request, doc *models.Document) (models.DocumentComment, error) {
	return model.Query[models.DocumentComment]().Where("document_id", "=", doc.ID).FromRoute(r, "comment")
}

func Index(r *web.Request) *web.Response {
	project, doc, res := documentOf(r)
	if res != nil {
		return res
	}
	comments, err := actions.ListComments(r, models.CurrentUser(r), &project, &doc)
	if err != nil {
		return actions.Respond(err)
	}

	return web.JSON(map[string]any{"comments": comments})
}

func Store(r *web.Request) *web.Response {
	project, doc, res := documentOf(r)
	if res != nil {
		return res
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	comment, err := actions.CreateComment(r, models.CurrentUser(r), &project, &doc, actions.CommentInput{AnchorNode: form.AnchorNode, Body: form.Body})
	if err != nil {
		return actions.Respond(err)
	}

	return web.Created(map[string]any{"comment": comment})
}

func Update(r *web.Request) *web.Response {
	project, doc, res := documentOf(r)
	if res != nil {
		return res
	}
	comment, err := commentOf(r, &doc)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.UpdateComment(r, models.CurrentUser(r), &project, &doc, &comment, actions.CommentInput{Body: form.Body}); err != nil {
		return actions.Respond(err)
	}

	return web.JSON(map[string]any{"comment": comment})
}

func Destroy(r *web.Request) *web.Response {
	project, doc, res := documentOf(r)
	if res != nil {
		return res
	}
	comment, err := commentOf(r, &doc)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.DeleteComment(r, models.CurrentUser(r), &project, &doc, &comment); err != nil {
		return actions.Respond(err)
	}

	return web.NoContent()
}
