package actions

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/atlas"
	"app/models"
	"app/policies"
)

// SimulationTTL is how long a proposal lives unless someone promotes it.
const SimulationTTL = 24 * time.Hour

type SimulationInput struct {
	Slug       string
	Title      string
	Summary    string
	Format     string
	Body       string
	ViaPATName string
}

func validateSimulation(input *SimulationInput) error {
	input.Slug = strings.TrimSpace(input.Slug)
	input.Title = strings.TrimSpace(input.Title)
	input.Summary = strings.TrimSpace(input.Summary)
	input.Format = strings.TrimSpace(input.Format)
	if input.Format == "" {
		input.Format = models.FormatMarkdown
	}

	switch {
	case !atlas.IsValidDocumentID(input.Slug):
		return reject(http.StatusUnprocessableEntity, "slug", "Use a lowercase slug like checkout-flow.")
	case input.Title == "":
		return reject(http.StatusUnprocessableEntity, "title", "A simulation needs a title.")
	case !atlas.IsValidFormat(input.Format):
		return reject(http.StatusUnprocessableEntity, "format", "Choose markdown or html.")
	case strings.TrimSpace(input.Body) == "":
		return reject(http.StatusUnprocessableEntity, "body", "A simulation needs a body.")
	case utf8.RuneCountInString(input.Body) > MaxDocumentBodyChars:
		return reject(http.StatusUnprocessableEntity, "body", "The body must not be greater than 1000000 characters.")
	}

	return nil
}

var (
	errSimulationNotFound = reject(http.StatusNotFound, "", "That simulation does not exist or has expired.")
	errSimulationClosed   = reject(http.StatusConflict, "", "This simulation has expired or was already promoted.")
)

// CreateSimulation stores a proposal that expires after SimulationTTL.
func CreateSimulation(ctx context.Context, actor *models.User, project *models.Project, input SimulationInput) (models.Simulation, error) {
	if err := authorize(ctx, actor, policies.CreateSimulation(project)); err != nil {
		return models.Simulation{}, err
	}
	if err := validateSimulation(&input); err != nil {
		return models.Simulation{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.Simulation, error) {
		by := stampFor(ctx, actor, input.ViaPATName)
		sim := models.Simulation{
			ProjectID: project.ID, Slug: input.Slug, Title: input.Title, Summary: input.Summary,
			Format: input.Format, Body: input.Body, ExpiresAt: by.At.Add(SimulationTTL),
			CreatedByUserID: by.UserID, CreatedByName: by.Name, CreatedAt: by.At,
			UpdatedByUserID: by.UserID, UpdatedByName: by.Name, UpdatedAt: by.At,
		}
		if err := model.Create(ctx, &sim); err != nil {
			return models.Simulation{}, err
		}

		return sim, Record(ctx, Entry{
			Actor: &actor.ID, Action: "simulation.created", TargetType: "simulation", TargetID: idString(sim.ID),
			Metadata: map[string]any{"project_id": project.ID, "slug": sim.Slug, "actor_name": by.Name},
		})
	})
}

// ListActiveSimulations lists proposals that have neither expired nor been promoted.
func ListActiveSimulations(ctx context.Context, actor *models.User, project *models.Project) ([]models.Simulation, error) {
	if err := authorize(ctx, actor, policies.ViewSimulation(project)); err != nil {
		return nil, err
	}

	return model.Query[models.Simulation]().
		Where("project_id", "=", project.ID).
		Where("expires_at", ">", date.Now(ctx).UTC()).
		WhereNull("promoted_at").
		OrderBy("id").
		Get(ctx)
}

// GetSimulation finds an unexpired simulation of the project.
func GetSimulation(ctx context.Context, actor *models.User, project *models.Project, id int64) (models.Simulation, error) {
	if err := authorize(ctx, actor, policies.ViewSimulation(project)); err != nil {
		return models.Simulation{}, err
	}
	sim, err := model.Query[models.Simulation]().Where("project_id", "=", project.ID).Where("id", "=", id).First(ctx)
	if db.IsNotFound(err) || (err == nil && !sim.ExpiresAt.After(date.Now(ctx).UTC())) {
		return models.Simulation{}, errSimulationNotFound
	}

	return sim, err
}

// DeleteSimulation discards a proposal early.
func DeleteSimulation(ctx context.Context, actor *models.User, project *models.Project, sim *models.Simulation) error {
	if err := authorize(ctx, actor, policies.DeleteSimulation(project)); err != nil {
		return err
	}
	if sim.ProjectID != project.ID {
		return errSimulationNotFound
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Delete(ctx, sim); err != nil {
			return err
		}

		return Record(ctx, Entry{
			Actor: &actor.ID, Action: "simulation.deleted", TargetType: "simulation", TargetID: idString(sim.ID),
			Metadata: map[string]any{"project_id": project.ID, "slug": sim.Slug},
		})
	})
}

// PromoteInput is the decision a person records when a proposal becomes a fact.
type PromoteInput struct {
	Slug              string
	Category          string
	Status            string
	Tags              []string
	Evidence          []string
	ExpectedUpdatedAt *time.Time
	ViaPATName        string
}

// PromoteSimulation turns a live proposal into a formal document. The simulation keeps
// promoted_at and a link to the document so it never re-enters the active list even if the
// formal document is later deleted.
func PromoteSimulation(ctx context.Context, actor *models.User, project *models.Project, sim *models.Simulation, input PromoteInput) (DocumentResult, error) {
	if err := authorize(ctx, actor, policies.PromoteSimulation(project)); err != nil {
		return DocumentResult{}, err
	}
	if sim.ProjectID != project.ID {
		return DocumentResult{}, errSimulationNotFound
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (DocumentResult, error) {
		current, err := model.Query[models.Simulation]().LockForUpdate().Find(ctx, sim.ID)
		if db.IsNotFound(err) {
			return DocumentResult{}, errSimulationNotFound
		}
		if err != nil {
			return DocumentResult{}, err
		}

		by := stampFor(ctx, actor, input.ViaPATName)
		if current.PromotedAt != nil || current.PromotedDocumentID != nil || !current.ExpiresAt.After(by.At) {
			return DocumentResult{}, errSimulationClosed
		}

		doc := DocumentInput{
			Slug: input.Slug, Title: current.Title, Summary: current.Summary, Category: input.Category, Status: input.Status,
			Format: current.Format, Tags: input.Tags, Evidence: input.Evidence, Body: current.Body,
			ExpectedUpdatedAt: input.ExpectedUpdatedAt,
		}
		normalizeDocument(&doc)
		if err := validateFact(doc); err != nil {
			return DocumentResult{}, err
		}

		result, err := saveDocument(ctx, by, project, doc)
		if err != nil {
			return DocumentResult{}, err
		}
		values := db.Values{
			"promoted_document_id": result.Document.ID, "promoted_at": by.At,
			"updated_by_user_id": by.UserID, "updated_by_name": by.Name, "updated_at": by.At,
		}
		if err := model.Update(ctx, &current, values); err != nil {
			return DocumentResult{}, err
		}
		*sim = current

		return result, Record(ctx, Entry{
			Actor: &actor.ID, Action: "simulation.promoted", TargetType: "simulation", TargetID: idString(current.ID),
			Metadata: map[string]any{
				"project_id": project.ID, "document_id": result.Document.ID, "slug": result.Document.Slug,
				"replaced": !result.Created, "evidence": doc.Evidence, "actor_name": by.Name,
			},
		})
	})
}

// PruneExpiredSimulations deletes every proposal whose time is up, promoted or not.
func PruneExpiredSimulations(ctx context.Context) (int64, error) {
	return model.Query[models.Simulation]().Where("expires_at", "<=", date.Now(ctx).UTC()).Delete(ctx)
}
