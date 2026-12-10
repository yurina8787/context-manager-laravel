package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/adminauditlogs"
	"app/handlers/admininvitationresends"
	"app/handlers/admininvitations"
	"app/handlers/adminpasskeyrecoveries"
	"app/handlers/adminprojects"
	"app/handlers/adminprojectsync"
	"app/handlers/adminsettings"
	"app/handlers/adminusers"
	"app/handlers/apitokens"
	"app/handlers/documentcommentresolutions"
	"app/handlers/documentcomments"
	"app/handlers/documentrawhtml"
	"app/handlers/documents"
	"app/handlers/passkeychallenges"
	"app/handlers/passkeyloginchallenges"
	"app/handlers/passkeylogins"
	"app/handlers/passkeyrecoveries"
	"app/handlers/passkeyrecoverychallenges"
	"app/handlers/passkeyregistrationchallenges"
	"app/handlers/passkeyregistrations"
	"app/handlers/passkeys"
	"app/handlers/projectfocusevents"
	"app/handlers/projectgithubconfigs"
	"app/handlers/projectgithubsyncs"
	"app/handlers/projectmembers"
	"app/handlers/projects"
	"app/handlers/projectsyncs"
	"app/handlers/sessions"
	"app/handlers/simulationpromotions"
	"app/handlers/simulationrawhtml"
	"app/handlers/simulations"
	"app/handlers/taskpositions"
	"app/handlers/tasks"
	"app/handlers/welcome"
)

// throttle gives a group of ceremony routes a request budget of its own for each client.
func throttle(bucket string, perMinute int) web.Middleware {
	return middleware.ThrottlePerMinute(perMinute).WithBucket(bucket)
}

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", welcome.Show)

	route.Middleware(auth.RedirectIfAuthenticated{}).Get("/login", passkeylogins.Create).Name("login")
	route.Get("/register", passkeyregistrations.Create).Name("register")
	route.Get("/recover", passkeyrecoveries.Create).Name("recover")

	route.Middleware(throttle("passkey-login", 20)).Group(func(route *routing.Router) {
		route.Post("/passkeys/login/challenge", passkeyloginchallenges.Store)
		route.Post("/passkeys/login/verify", passkeylogins.Store)
	})
	route.Middleware(throttle("passkey-register", 10)).Group(func(route *routing.Router) {
		route.Post("/passkeys/register/challenge", passkeyregistrationchallenges.Store)
		route.Post("/passkeys/register/verify", passkeyregistrations.Store)
	})
	route.Middleware(throttle("passkey-recover", 10)).Group(func(route *routing.Router) {
		route.Post("/passkeys/recover/challenge", passkeyrecoverychallenges.Store)
		route.Post("/passkeys/recover/verify", passkeyrecoveries.Store)
	})

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Post("/logout", sessions.Destroy)

		route.Get("/projects", projects.Index).Name("dashboard")
		route.Post("/projects", projects.Store)
		route.Get("/projects/{project}", projects.Show)
		route.Patch("/projects/{project}", projects.Update)
		route.Post("/projects/{project}/members", projectmembers.Store)
		route.Patch("/projects/{project}/members/{member}", projectmembers.Update)
		route.Delete("/projects/{project}/members/{member}", projectmembers.Destroy)

		route.Get("/projects/{project}/docs", documents.Index)
		route.Post("/projects/{project}/docs", documents.Store)
		route.Get("/projects/{project}/docs/{slug}", documents.Show)
		route.Delete("/projects/{project}/docs/{slug}", documents.Destroy)
		route.Get("/projects/{project}/docs/{slug}/raw-html", documentrawhtml.Show)

		route.Get("/projects/{project}/docs/{slug}/comments", documentcomments.Index)
		route.Post("/projects/{project}/docs/{slug}/comments", documentcomments.Store)
		route.Patch("/projects/{project}/docs/{slug}/comments/{comment}", documentcomments.Update)
		route.Delete("/projects/{project}/docs/{slug}/comments/{comment}", documentcomments.Destroy)
		route.Post("/projects/{project}/docs/{slug}/comments/{comment}/resolve", documentcommentresolutions.Store)

		route.Get("/projects/{project}/simulations", simulations.Index)
		route.Post("/projects/{project}/simulations", simulations.Store)
		route.Get("/projects/{project}/simulations/{simulation}", simulations.Show)
		route.Get("/projects/{project}/simulations/{simulation}/raw-html", simulationrawhtml.Show)
		route.Delete("/projects/{project}/simulations/{simulation}", simulations.Destroy)
		route.Post("/projects/{project}/simulations/{simulation}/promote", simulationpromotions.Store)

		route.Get("/projects/{project}/tasks", tasks.Index)
		route.Post("/projects/{project}/tasks", tasks.Store)
		route.Patch("/projects/{project}/tasks/{task}", tasks.Update)
		route.Delete("/projects/{project}/tasks/{task}", tasks.Destroy)
		route.Patch("/projects/{project}/tasks/{task}/position", taskpositions.Update)
		route.Patch("/projects/{project}/github-config", projectgithubconfigs.Update)
		route.Middleware(throttle("github-sync", 6)).Post("/projects/{project}/github-sync", projectgithubsyncs.Store)

		route.Post("/projects/{project}/sync", projectsyncs.Store)
		route.Get("/projects/{project}/focus-events", projectfocusevents.Show)

		route.Get("/settings/passkeys", passkeys.Index)
		route.Middleware(throttle("passkey-add", 20)).Group(func(route *routing.Router) {
			route.Post("/settings/passkeys/challenge", passkeychallenges.Store)
			route.Post("/settings/passkeys", passkeys.Store)
		})
		route.Patch("/settings/passkeys/{passkey}", passkeys.Update)
		route.Delete("/settings/passkeys/{passkey}", passkeys.Destroy)

		route.Get("/settings/tokens", apitokens.Index)
		route.Middleware(throttle("pat-issue", 20)).Post("/settings/tokens", apitokens.Store)
		route.Delete("/settings/tokens/{token}", apitokens.Destroy)

		route.Prefix("/admin").Middleware(throttle("admin", 120)).Group(func(route *routing.Router) {
			route.Get("/projects", adminprojects.Index)
			route.Patch("/projects/{project}/git-sync", adminprojectsync.Update)

			route.Get("/settings", adminsettings.Edit)
			route.Patch("/settings", adminsettings.Update)

			route.Get("/invitations", admininvitations.Index)
			route.Post("/invitations", admininvitations.Store)
			route.Delete("/invitations/{invitation}", admininvitations.Destroy)
			route.Post("/invitations/{invitation}/resend", admininvitationresends.Store)

			route.Get("/users", adminusers.Index)
			route.Patch("/users/{user}", adminusers.Update)
			route.Post("/users/{user}/passkey-recovery", adminpasskeyrecoveries.Store)

			route.Get("/audit-logs", adminauditlogs.Index)
		})
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
