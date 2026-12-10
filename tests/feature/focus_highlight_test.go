package feature_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/models"
	"app/services"
	"app/tests"
)

// follow opens the project's focus stream as user and returns what arrived once stop is closed.
func follow(client *laraveltest.Client, user *models.User, slug string, stop <-chan struct{}) <-chan *webtest.Response {
	done := make(chan *webtest.Response, 1)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-stop
		cancel()
	}()
	go func() {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "/projects/"+slug+"/focus-events", nil)
		req.Header.Set("Accept", "text/event-stream")
		done <- client.ActingAs(user).Do(req)
	}()

	return done
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// focusEvents returns the data of every "focus" event in an event stream.
func focusEvents(t *testing.T, body string) []map[string]any {
	t.Helper()
	var events []map[string]any
	for _, block := range strings.Split(body, "\n\n") {
		if !strings.Contains(block, "event: focus\n") {
			continue
		}
		var data string
		for _, line := range strings.Split(block, "\n") {
			if rest, ok := strings.CutPrefix(line, "data: "); ok {
				data = rest

				break
			}
		}
		if data == "" {
			continue
		}
		var event map[string]any
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			t.Fatalf("focus data %q: %v", data, err)
		}
		events = append(events, event)
	}

	return events
}

func TestAFocusHighlightReachesProjectMembersLive(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	w.createDoc(t, "order-states", nil)
	broker := services.From(client.Context()).FocusBroker
	session := connectMCP(t, client, plain(issuePAT(t, client, &w.editor, "claude", allScopes)))

	w.as(&w.outsider).Get(w.base() + "/focus-events").AssertNotFound()
	client.NewBrowser().GetJSON(w.base() + "/focus-events").AssertUnauthorized()

	stop := make(chan struct{})
	stream := follow(client, &w.viewer, w.project.Slug, stop)
	waitFor(t, "the viewer to subscribe", func() bool { return broker.Subscribers(w.project.ID) == 1 })

	out := mustCall(t, session, "context_focus_highlight", map[string]any{
		"project": w.project.Slug, "docId": "order-states", "view": "diagram", "targets": []string{"Paid", "Shipped"},
		"message": "This is where an order waits for payment", "ttlSeconds": 120,
	})
	if path(out, "highlight", "actorName") != w.editor.Name+" (via claude)" {
		t.Fatalf("highlight = %v", out)
	}
	time.Sleep(100 * time.Millisecond)
	close(stop)
	res := <-stream

	res.AssertOK().AssertHeader("Content-Type", "text/event-stream").AssertHeader("Cache-Control", "no-cache").AssertHeader("X-Accel-Buffering", "no")
	events := focusEvents(t, res.Body)
	if len(events) != 1 {
		t.Fatalf("got %d focus events in %q", len(events), res.Body)
	}
	event := events[0]
	if event["projectSlug"] != w.project.Slug || event["docId"] != "order-states" || event["view"] != "diagram" ||
		event["ttlSeconds"] != float64(120) || len(event["targets"].([]any)) != 2 || event["actorName"] != w.editor.Name+" (via claude)" {
		t.Fatalf("event = %v", event)
	}
	if broker.Subscribers(w.project.ID) != 0 {
		t.Fatal("the stream did not unsubscribe when the browser left")
	}
}

func TestANewFollowerSeesTheLatestHighlightUntilItExpires(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	session := connectMCP(t, client, plain(issuePAT(t, client, &w.editor, "claude", allScopes)))

	mustFail(t, session, "context_focus_highlight", map[string]any{"project": w.project.Slug, "view": "sideways"}, "422")
	mustFail(t, session, "context_focus_highlight", map[string]any{"project": w.project.Slug, "view": "document"}, "422")
	mustFail(t, session, "context_focus_highlight", map[string]any{"project": w.project.Slug, "view": "document", "docId": "missing"}, "422")
	mustFail(t, session, "context_focus_highlight", map[string]any{"project": w.project.Slug, "view": "data", "ttlSeconds": 601}, "422")
	out := mustCall(t, session, "context_focus_highlight", map[string]any{"project": w.project.Slug, "view": "data", "targets": []string{"orders"}})
	if path(out, "highlight", "ttlSeconds") != float64(60) {
		t.Fatalf("the default lifetime is not a minute: %v", out)
	}

	replay := func() []map[string]any {
		stop := make(chan struct{})
		stream := follow(client, &w.viewer, w.project.Slug, stop)
		waitFor(t, "the viewer to subscribe", func() bool { return services.From(client.Context()).FocusBroker.Subscribers(w.project.ID) == 1 })
		time.Sleep(50 * time.Millisecond)
		close(stop)

		return focusEvents(t, (<-stream).AssertOK().Body)
	}
	if events := replay(); len(events) != 1 || events[0]["view"] != "data" {
		t.Fatalf("a new follower got %v", events)
	}

	// Reconnecting with Last-Event-ID matching the latest highlight suppresses duplicate replay.
	issuedID := path(out, "highlight", "issuedAt").(string)
	stopDedup := make(chan struct{})
	dedupDone := make(chan *webtest.Response, 1)
	dedupCtx, dedupCancel := context.WithCancel(context.Background())
	go func() {
		<-stopDedup
		dedupCancel()
	}()
	go func() {
		req, _ := http.NewRequestWithContext(dedupCtx, http.MethodGet, w.base()+"/focus-events", nil)
		req.Header.Set("Accept", "text/event-stream")
		req.Header.Set("Last-Event-ID", issuedID)
		dedupDone <- client.ActingAs(&w.viewer).Do(req)
	}()
	waitFor(t, "the viewer to reconnect", func() bool { return services.From(client.Context()).FocusBroker.Subscribers(w.project.ID) == 1 })
	time.Sleep(50 * time.Millisecond)
	close(stopDedup)
	if events := focusEvents(t, (<-dedupDone).AssertOK().Body); len(events) != 0 {
		t.Fatalf("reconnecting with matching Last-Event-ID replayed highlight: %v", events)
	}

	client.Travel(2 * time.Minute)
	if events := replay(); len(events) != 0 {
		t.Fatalf("an expired highlight was replayed: %v", events)
	}
}

func TestFocusStreamDoesNotOverwriteSessionPreviousURL(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	browser := w.as(&w.owner)

	// Visit the workspace page so the session records it as _previous.url.
	browser.Get(w.base()).AssertOK()

	// Connect to the SSE stream (as browser EventSource does: GET with Accept: text/event-stream, no X-Requested-With).
	stop := make(chan struct{})
	done := make(chan *webtest.Response, 1)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-stop
		cancel()
	}()
	go func() {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, w.base()+"/focus-events", nil)
		req.Header.Set("Accept", "text/event-stream")
		done <- browser.Do(req)
	}()
	waitFor(t, "the owner to subscribe", func() bool {
		return services.From(client.Context()).FocusBroker.Subscribers(w.project.ID) == 1
	})
	close(stop)
	(<-done).AssertOK()

	// A subsequent PATCH using web.Back() without a Referer header must redirect back to the workspace, not /focus-events.
	res := browser.PatchJSON(w.base(), map[string]any{"name": w.project.Name, "accent_color": w.project.AccentColor})
	res.AssertRedirect(w.base())
}
