package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/dashboard"
	"app/handlers/passkeylogin"
	"app/handlers/passkeyregistration"
	"app/handlers/welcome"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", welcome.Show)

	route.Get("/login", passkeylogin.Create).Name("login")
	route.Post("/passkeys/login/challenge", passkeylogin.Challenge)
	route.Post("/passkeys/login/verify", passkeylogin.Verify)

	route.Get("/passkeys/register", passkeyregistration.Create).Name("register")
	route.Post("/passkeys/register/challenge", passkeyregistration.Challenge)
	route.Post("/passkeys/register/verify", passkeyregistration.Verify)

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/dashboard", dashboard.Show).Name("dashboard")
		route.Post("/logout", passkeylogin.Destroy)
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
