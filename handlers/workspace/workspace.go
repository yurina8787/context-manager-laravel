package workspace

import (
	"context"
	"net/http"
	"sync/atomic"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
)

var ticks atomic.Int64

func Show(r *web.Request) *web.Response {
	doc, ok := Find(r.PathValue("slug"))
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	mode, err := models.RegistrationMode(r)
	if err != nil {
		return web.Fail(err)
	}

	res := inertia.Render("Workspace/Show", inertia.Props{
		"docs": All(),
		"doc":  doc,
		// a prop that changes on every evaluation, used to prove partial reloads hit the server
		"stats": inertia.Lazy(func(context.Context) (map[string]any, error) {
			return map[string]any{"tick": ticks.Add(1), "registrationMode": mode}, nil
		}),
	})

	// experiment: does an app-shell frame-src stop a sandboxed document from navigating itself elsewhere?
	if r.URL.Query().Get("parentcsp") == "1" {
		res = res.WithHeader("Content-Security-Policy", "frame-src 'self' about:")
	}

	return res
}

func About(r *web.Request) *web.Response {
	return inertia.Render("Workspace/About", inertia.Props{"docs": All()})
}
