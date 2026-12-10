package actions

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/atlas"
	"app/models"
	"app/policies"
	"app/services"
)

// FocusHighlightEvent is what browsers following a project receive.
type FocusHighlightEvent = services.FocusHighlight

// FocusViews are the workspace tabs a highlight can switch to.
var FocusViews = []string{"document", "diagram", "data", "system", "tasks"}

const (
	defaultFocusTTL = 60
	maxFocusTTL     = 600
	maxFocusTargets = 20
)

type FocusHighlightInput struct {
	DocID      string
	View       string
	Targets    []string
	Message    string
	TTLSeconds int
	ViaPATName string
}

func uniqueTrimmed(items []string) []string {
	cleaned := trimmed(items)
	seen := make(map[string]struct{}, len(cleaned))
	out := make([]string, 0, len(cleaned))
	for _, item := range cleaned {
		if _, dup := seen[item]; dup {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}

	return out
}

func validateFocus(ctx context.Context, project *models.Project, input *FocusHighlightInput) error {
	input.DocID = strings.TrimSpace(input.DocID)
	input.View = strings.TrimSpace(input.View)
	input.Message = strings.TrimSpace(input.Message)
	input.Targets = uniqueTrimmed(input.Targets)
	if input.TTLSeconds == 0 {
		input.TTLSeconds = defaultFocusTTL
	}

	switch {
	case !slices.Contains(FocusViews, input.View):
		return reject(http.StatusUnprocessableEntity, "view", "Choose a view from "+strings.Join(FocusViews, ", ")+".")
	case input.View == "document" && input.DocID == "":
		return reject(http.StatusUnprocessableEntity, "docId", "Name the document to show.")
	case input.DocID != "" && !atlas.IsValidDocumentID(input.DocID):
		return reject(http.StatusUnprocessableEntity, "docId", "Use the document's slug, like checkout-flow.")
	case len(input.Targets) > maxFocusTargets:
		return reject(http.StatusUnprocessableEntity, "targets", "Highlight at most 20 targets.")
	case len(input.Message) > 500:
		return reject(http.StatusUnprocessableEntity, "message", "Keep the message under 500 characters.")
	case input.TTLSeconds < 1 || input.TTLSeconds > maxFocusTTL:
		return reject(http.StatusUnprocessableEntity, "ttlSeconds", "Choose a lifetime from 1 to 600 seconds.")
	}
	for _, target := range input.Targets {
		if len(target) > 200 {
			return reject(http.StatusUnprocessableEntity, "targets", "Keep each target under 200 characters.")
		}
	}

	if input.DocID == "" {
		return nil
	}
	exists, err := model.Query[models.Document]().Where("project_id", "=", project.ID).Where("slug", "=", input.DocID).Exists(ctx)
	if err == nil && !exists {
		return reject(http.StatusUnprocessableEntity, "docId", "That document does not exist in this project.")
	}

	return err
}

// PublishFocusHighlight points everyone following the project at a document, diagram or node.
func PublishFocusHighlight(ctx context.Context, actor *models.User, project *models.Project, input FocusHighlightInput) (FocusHighlightEvent, error) {
	if err := authorize(ctx, actor, policies.ViewProject(project)); err != nil {
		return FocusHighlightEvent{}, err
	}
	if err := validateFocus(ctx, project, &input); err != nil {
		return FocusHighlightEvent{}, err
	}

	by := stampFor(ctx, actor, input.ViaPATName)
	event := FocusHighlightEvent{
		ProjectSlug: project.Slug, DocID: input.DocID, View: input.View, Targets: input.Targets,
		Message: input.Message, TTLSeconds: input.TTLSeconds, ActorName: by.Name,
		IssuedAt: by.At, ExpiresAt: by.At.Add(time.Duration(input.TTLSeconds) * time.Second),
	}
	services.From(ctx).FocusBroker.Publish(project.ID, event)

	return event, nil
}

// FocusFeed is one follower's view of a project's highlights.
type FocusFeed struct {
	// Current is the latest highlight that has not expired, if any.
	Current *FocusHighlightEvent
	Events  <-chan FocusHighlightEvent
	// Stop ends the subscription and closes Events.
	Stop func()
}

// CanFollowFocus verifies that userID still belongs to an active, unsuspended user who can view project.
func CanFollowFocus(ctx context.Context, userID int64, project *models.Project) error {
	fresh, err := model.Find[models.User](ctx, userID)
	if db.IsNotFound(err) || (err == nil && (fresh.Status != models.StatusActive || fresh.SuspendedAt != nil)) {
		return errProjectNotFound
	}
	if err != nil {
		return err
	}

	return authorize(ctx, &fresh, policies.ViewProject(project))
}

// OpenFocusFeed atomically subscribes to the project's highlight stream and returns any live highlight.
// Callers must authorize via CanFollowFocus before opening the feed.
func OpenFocusFeed(ctx context.Context, project *models.Project) FocusFeed {
	broker := services.From(ctx).FocusBroker
	events, current, stop := broker.SubscribeWithLatest(project.ID, date.Now(ctx).UTC())

	return FocusFeed{Current: current, Events: events, Stop: stop}
}

// FollowFocus subscribes the actor to the project's highlights.
func FollowFocus(ctx context.Context, actor *models.User, project *models.Project) (FocusFeed, error) {
	if err := CanFollowFocus(ctx, actor.ID, project); err != nil {
		return FocusFeed{}, err
	}

	return OpenFocusFeed(ctx, project), nil
}
