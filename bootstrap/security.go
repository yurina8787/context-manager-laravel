package bootstrap

import (
	"net/http"
	"strings"

	"go.laravel.com/web"
)

// EventStreamNoPreviousURL marks SSE requests as AJAX before StartSession runs so EventSource
// connections never overwrite the session's _previous.url used by web.Back().
type EventStreamNoPreviousURL struct{}

func (EventStreamNoPreviousURL) Handle(r *web.Request, next web.Next) *web.Response {
	if r.Method == http.MethodGet &&
		(strings.HasSuffix(r.URL.Path, "/focus-events") || strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/event-stream")) {
		if r.Header.Get("X-Requested-With") == "" {
			r.Header.Set("X-Requested-With", "XMLHttpRequest")
		}
	}

	return next(r)
}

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
