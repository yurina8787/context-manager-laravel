package routes

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/authguard"
	"app/handlers/apiatlas"
	"app/handlers/apidocuments"
	"app/handlers/apiprojects"
	"app/handlers/mcp"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", version)

	// Personal access tokens are the only way in: these routes never read a session cookie.
	// Throttle runs after auth.Via so rate limits are keyed per authenticated user, not shared per IP.
	route.Middleware(auth.Via(authguard.APIToken), authguard.AttachPAT{}, middleware.ThrottlePerMinute(120).WithBucket("api")).Group(func(route *routing.Router) {
		route.Handle("POST /mcp", mcp.Handler())

		route.Get("/v1/projects", apiprojects.Index)
		route.Get("/v1/projects/{project}/atlas", apiatlas.Show)
		route.Put("/v1/projects/{project}/documents/{slug}", apidocuments.Update)
		route.Delete("/v1/projects/{project}/documents/{slug}", apidocuments.Destroy)
	})
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}
