package bootstrap

import (
	"strings"

	"go.laravel.com/web"
)

// FrameSources blocks an iframe from navigating to another site. Inertia keeps the first
// page's headers across client-side navigation, so every HTML response carries the policy,
// not just the pages that embed untrusted HTML.
type FrameSources struct{}

const frameSourcesPolicy = "frame-src 'self' about:"

func (FrameSources) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	// A response that sets its own policy, such as the sandboxed raw-html page, keeps exactly that one.
	if strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") && res.Header.Get("Content-Security-Policy") == "" {
		res.Header.Add("Content-Security-Policy", frameSourcesPolicy)
	}

	return res
}
