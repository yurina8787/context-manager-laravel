package actions

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/atlas"
	"app/models"
	"app/policies"
)

// PartialDocumentInput is an agent's upsert: nil fields keep the stored value.
type PartialDocumentInput struct {
	Slug     string
	Title    *string
	Summary  *string
	Category *string
	Status   *string
	Format   *string
	Tags     *[]string
	Evidence *[]string
	Body     *string

	// ExpectedUpdatedAt, when given, must match the stored document. Without it the update
	// applies to whatever is stored now, so an agent can retry a call safely.
	ExpectedUpdatedAt *time.Time
	ViaPATName        string
}

func pick[T any](given *T, current T) T {
	if given != nil {
		return *given
	}

	return current
}

// merged fills the fields the input leaves out from doc, the zero Document for a new one.
func (input PartialDocumentInput) merged(doc models.Document) DocumentInput {
	return DocumentInput{
		Slug:       input.Slug,
		Title:      pick(input.Title, doc.Title),
		Summary:    pick(input.Summary, doc.Summary),
		Category:   pick(input.Category, doc.Category),
		Status:     pick(input.Status, doc.Status),
		Format:     pick(input.Format, doc.Format),
		Tags:       pick(input.Tags, doc.Tags.V),
		Evidence:   pick(input.Evidence, doc.Evidence.V),
		Body:       pick(input.Body, doc.Body),
		ViaPATName: input.ViaPATName,
	}
}

// PartialUpsertDocument creates the document or merges the given fields into it. The result
// passes the same fact validation, attribution and audit as UpsertDocument.
func PartialUpsertDocument(ctx context.Context, actor *models.User, project *models.Project, input PartialDocumentInput) (DocumentResult, error) {
	if err := authorize(ctx, actor, policies.UpsertDocument(project)); err != nil {
		return DocumentResult{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (DocumentResult, error) {
		existing, err := model.Query[models.Document]().
			Where("project_id", "=", project.ID).
			Where("slug", "=", input.Slug).
			LockForUpdate().
			First(ctx)
		found := err == nil
		if err != nil && !db.IsNotFound(err) {
			return DocumentResult{}, err
		}

		doc := input.merged(existing)
		doc.ExpectedUpdatedAt = input.ExpectedUpdatedAt
		if found && doc.ExpectedUpdatedAt == nil {
			doc.ExpectedUpdatedAt = &existing.UpdatedAt
		}
		normalizeDocument(&doc)
		if err := validateFact(doc); err != nil {
			return DocumentResult{}, err
		}

		return saveDocument(ctx, stampFor(ctx, actor, doc.ViaPATName), project, doc)
	})
}

type RenderT3ViewInput struct {
	// DocID selects the document whose details lead the view; empty shows the project overview.
	DocID string
}

// RenderT3View renders the project's atlas as one self-contained HTML page with no external URLs.
func RenderT3View(ctx context.Context, actor *models.User, project *models.Project, input RenderT3ViewInput) (string, error) {
	snapshot, err := BuildProjectAtlas(ctx, actor, project)
	if err != nil {
		return "", err
	}

	return atlas.RenderT3View(snapshot, input.DocID), nil
}
