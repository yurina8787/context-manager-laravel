package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/admin/settings"
	"app/handlers/probe"
	"app/handlers/rawhtml"
	"app/handlers/sessions"
	"app/handlers/welcome"
	"app/handlers/workspace"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", welcome.Show)

	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store)
	})
	route.Post("/logout", sessions.Destroy)

	route.Get("/spike/docs/{slug}", workspace.Show)
	route.Get("/spike/about", workspace.About)
	route.Get("/spike/docs/{slug}/raw-html", rawhtml.Show)
	route.Get("/spike/docs/{slug}/unsafe-html", rawhtml.Unsafe)
	route.Get("/probe-external", probe.External)

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/admin/settings", settings.Show)
		route.Patch("/admin/settings", settings.Update)
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
