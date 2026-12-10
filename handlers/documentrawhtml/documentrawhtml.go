package documentrawhtml

import (
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// sandboxPolicy gives the page an opaque origin and no network, so untrusted HTML cannot read
// cookies, reach the parent page or call the admin API even when it is opened in its own tab.
const sandboxPolicy = "sandbox allow-scripts; default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; " +
	"img-src data:; font-src data:; connect-src 'none'; form-action 'none'; base-uri 'none'; frame-ancestors 'self'"

// Show serves an html document by itself so a sandboxed iframe can display it.
func Show(r *web.Request) *web.Response {
	project, err := model.FromRouteBy[models.Project](r, "project", "slug")
	if err != nil {
		return web.Fail(err)
	}
	doc, err := actions.GetProjectDocumentBySlug(r, models.CurrentUser(r), &project, r.PathValue("slug"))
	if err != nil {
		return actions.Respond(err)
	}
	if doc.Format != models.FormatHTML {
		return web.Abort(http.StatusNotFound)
	}

	return web.HTML(doc.Body).
		WithHeader("Content-Security-Policy", sandboxPolicy).
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Referrer-Policy", "no-referrer").
		WithHeader("Cache-Control", "no-store")
}
