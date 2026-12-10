package rawhtml

import (
	"net/http"

	"go.laravel.com/web"

	"app/handlers/workspace"
)

// SandboxCSP is the exact policy the spike sends. The sandbox directive gives the document
// an opaque origin even when it is opened as a top-level page.
const SandboxCSP = "sandbox allow-scripts; default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'none'"

func Show(r *web.Request) *web.Response {
	doc, ok := workspace.Find(r.PathValue("slug"))
	if !ok || doc.Format != "html" {
		return web.Abort(http.StatusNotFound)
	}

	return web.HTML(doc.Content).
		WithHeader("Content-Security-Policy", SandboxCSP).
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Referrer-Policy", "no-referrer").
		WithHeader("Cache-Control", "no-store")
}

// Unsafe is the negative control: same content, no CSP. The page embeds it with
// allow-same-origin so the attacks demonstrably succeed.
func Unsafe(r *web.Request) *web.Response {
	doc, ok := workspace.Find(r.PathValue("slug"))
	if !ok || doc.Format != "html" {
		return web.Abort(http.StatusNotFound)
	}

	return web.HTML(doc.Content)
}
