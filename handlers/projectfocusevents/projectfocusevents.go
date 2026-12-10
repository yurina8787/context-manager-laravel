package projectfocusevents

import (
	"time"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

const (
	// streamLifetime caps each SSE connection so EventSource reconnects and re-runs full session auth.
	streamLifetime = 5 * time.Minute
	// recheckInterval verifies user status and project membership periodically while connected.
	recheckInterval = 30 * time.Second
)

func eventID(event actions.FocusHighlightEvent) string {
	return event.IssuedAt.UTC().Format(time.RFC3339Nano)
}

// Show streams the AI focus highlights of a project as server-sent "focus" events until the browser leaves.
func Show(r *web.Request) *web.Response {
	project, err := model.FromRouteBy[models.Project](r, "project", "slug")
	if err != nil {
		return web.Fail(err)
	}
	userID := models.CurrentUser(r).ID
	if err := actions.CanFollowFocus(r, userID, &project); err != nil {
		return actions.Respond(err)
	}
	lastEventID := r.Header.Get("Last-Event-ID")

	return web.EventStream{
		WithoutEndEvent: true,
		Stream: func(send func(web.Event) error) error {
			feed := actions.OpenFocusFeed(r, &project)
			defer feed.Stop()

			if feed.Current != nil {
				id := eventID(*feed.Current)
				if id != lastEventID {
					if err := send(web.Event{ID: id, Name: "focus", Data: *feed.Current}); err != nil {
						return err
					}
				}
			}

			lifetime := time.NewTimer(streamLifetime)
			defer lifetime.Stop()
			recheck := time.NewTicker(recheckInterval)
			defer recheck.Stop()

			for {
				select {
				case <-r.Done():
					return nil
				case <-lifetime.C:
					return nil
				case <-recheck.C:
					if err := actions.CanFollowFocus(r, userID, &project); err != nil {
						return nil
					}
				case event, ok := <-feed.Events:
					if !ok {
						return nil
					}
					if err := send(web.Event{ID: eventID(event), Name: "focus", Data: event}); err != nil {
						return err
					}
				}
			}
		},
	}.Response()
}
