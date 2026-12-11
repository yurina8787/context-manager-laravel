package actions

import (
	"context"
	"fmt"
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

// AtlasSnapshot, SearchQuery and SearchResult let handlers and the MCP adapter pass the
// atlas engine's results along without importing it.
type (
	AtlasSnapshot = atlas.ContextAtlasSnapshot
	SearchQuery   = atlas.SearchQuery
	SearchResult  = atlas.SearchResult
)

// DocumentInput is what a client may say about a document. Authors and times are never part of it.
type DocumentInput struct {
	Slug     string
	Title    string
	Summary  string
	Category string
	Status   string
	Format   string
	Tags     []string
	Evidence []string
	Body     string

	// ExpectedUpdatedAt is the updated_at the client last saw. A different stored value means someone else saved first.
	ExpectedUpdatedAt *time.Time
	// ViaPATName names the personal access token when an agent makes the call.
	ViaPATName string
}

type DocumentResult struct {
	Document models.Document
	Created  bool
}

func trimmed(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}

	return out
}

func normalizeDocument(input *DocumentInput) {
	input.Slug = strings.TrimSpace(input.Slug)
	input.Title = strings.TrimSpace(input.Title)
	input.Summary = strings.TrimSpace(input.Summary)
	input.Category = strings.ToLower(strings.TrimSpace(input.Category))
	input.Status = strings.TrimSpace(input.Status)
	input.Format = strings.TrimSpace(input.Format)
	if input.Format == "" {
		input.Format = models.FormatMarkdown
	}
	input.Tags = trimmed(input.Tags)
	input.Evidence = trimmed(input.Evidence)
}

var factFields = []struct{ prefix, field string }{
	{"invalid document id", "slug"},
	{"title", "title"},
	{"category", "category"},
	{"invalid status", "status"},
	{"invalid format", "format"},
	{"evidence", "evidence"},
}

// Limits on what any entry point (web, REST or MCP) may write. Handlers' form rules refer to
// these constants; the actions enforce them, so a new entry point cannot skip them.
const (
	MaxDocumentBodyChars = 1_000_000
	MaxEvidenceEntries   = 50
)

var (
	errBodyTooLong     = reject(http.StatusUnprocessableEntity, "body", fmt.Sprintf("The body must not be greater than %d characters.", MaxDocumentBodyChars))
	errTooMuchEvidence = reject(http.StatusUnprocessableEntity, "evidence", fmt.Sprintf("Provide at most %d evidence entries.", MaxEvidenceEntries))
)

// validateFact refuses anything that is not a sourced, factual document.
func validateFact(input DocumentInput) error {
	if utf8.RuneCountInString(input.Body) > MaxDocumentBodyChars {
		return errBodyTooLong
	}
	errs := atlas.ValidateFactDocument(atlas.Document{
		ID: input.Slug, Title: input.Title, Category: input.Category, Status: input.Status,
		Format: input.Format, Evidence: input.Evidence,
	})
	if len(errs) == 0 {
		return nil
	}

	field := ""
	for _, known := range factFields {
		if strings.HasPrefix(errs[0], known.prefix) {
			field = known.field

			break
		}
	}

	return reject(http.StatusUnprocessableEntity, field, strings.Join(errs, "; "))
}

func sameInstant(a, b time.Time) bool {
	return a.UTC().Truncate(time.Microsecond).Equal(b.UTC().Truncate(time.Microsecond))
}

var errStale = reject(http.StatusConflict, "", "This document was changed by someone else. Reload it and try again.")

// UpsertDocument creates or updates the project's document with the input's slug.
func UpsertDocument(ctx context.Context, actor *models.User, project *models.Project, input DocumentInput) (DocumentResult, error) {
	if err := authorize(ctx, actor, policies.UpsertDocument(project)); err != nil {
		return DocumentResult{}, err
	}
	normalizeDocument(&input)
	if err := validateFact(input); err != nil {
		return DocumentResult{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (DocumentResult, error) {
		return saveDocument(ctx, stampFor(ctx, actor, input.ViaPATName), project, input)
	})
}

// saveDocument writes the document and its audit entry inside the caller's transaction.
func saveDocument(ctx context.Context, by stamp, project *models.Project, input DocumentInput) (DocumentResult, error) {
	existing, err := model.Query[models.Document]().
		Where("project_id", "=", project.ID).
		Where("slug", "=", input.Slug).
		LockForUpdate().
		First(ctx)
	found := err == nil
	if err != nil && !db.IsNotFound(err) {
		return DocumentResult{}, err
	}
	if found && (input.ExpectedUpdatedAt == nil || !sameInstant(existing.UpdatedAt, *input.ExpectedUpdatedAt)) {
		return DocumentResult{}, errStale
	}
	if !found && input.ExpectedUpdatedAt != nil {
		return DocumentResult{}, errStale
	}
	// Web and MCP once accepted any number of entries, so a stored document may already be over
	// the cap. It stays editable as long as the update does not add entries.
	if len(input.Evidence) > MaxEvidenceEntries && (!found || len(input.Evidence) > len(existing.Evidence.V)) {
		return DocumentResult{}, errTooMuchEvidence
	}

	action := "document.updated"
	if found {
		values := db.Values{
			"title": input.Title, "summary": input.Summary, "category": input.Category, "status": input.Status,
			"format": input.Format, "tags": db.NewJSON(input.Tags), "evidence": db.NewJSON(input.Evidence), "body": input.Body,
			"updated_by_user_id": by.UserID, "updated_by_name": by.Name, "updated_at": by.At,
		}
		if err := model.Update(ctx, &existing, values); err != nil {
			return DocumentResult{}, err
		}
	} else {
		action = "document.created"
		existing = models.Document{
			ProjectID: project.ID, Slug: input.Slug, Title: input.Title, Summary: input.Summary,
			Category: input.Category, Status: input.Status, Format: input.Format,
			Tags: db.NewJSON(input.Tags), Evidence: db.NewJSON(input.Evidence), Body: input.Body,
			CreatedByUserID: by.UserID, CreatedByName: by.Name, CreatedAt: by.At,
			UpdatedByUserID: by.UserID, UpdatedByName: by.Name, UpdatedAt: by.At,
		}
		if err := model.Create(ctx, &existing); err != nil {
			if db.IsUniqueViolation(err) {
				return DocumentResult{}, errStale
			}

			return DocumentResult{}, err
		}
	}

	err = Record(ctx, Entry{
		Actor: &by.UserID, Action: action, TargetType: "document", TargetID: idString(existing.ID),
		Metadata: map[string]any{"project_id": project.ID, "slug": existing.Slug, "actor_name": by.Name},
	})

	return DocumentResult{Document: existing, Created: !found}, err
}

// DeleteDocument removes a document and, with it, the comments on it.
func DeleteDocument(ctx context.Context, actor *models.User, project *models.Project, doc *models.Document) error {
	if err := authorize(ctx, actor, policies.DeleteDocument(project)); err != nil {
		return err
	}
	if doc.ProjectID != project.ID {
		return errDocumentNotFound
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Delete(ctx, doc); err != nil {
			return err
		}

		return Record(ctx, Entry{
			Actor: &actor.ID, Action: "document.deleted", TargetType: "document", TargetID: idString(doc.ID),
			Metadata: map[string]any{"project_id": project.ID, "slug": doc.Slug},
		})
	})
}

var errDocumentNotFound = reject(http.StatusNotFound, "", "That document does not exist.")

// ListProjectDocuments lists formal documents only; simulations and comments are never included.
func ListProjectDocuments(ctx context.Context, actor *models.User, project *models.Project) ([]models.Document, error) {
	if err := authorize(ctx, actor, policies.ViewDocument(project)); err != nil {
		return nil, err
	}

	return model.Query[models.Document]().Where("project_id", "=", project.ID).OrderBy("slug").Get(ctx)
}

func GetProjectDocumentBySlug(ctx context.Context, actor *models.User, project *models.Project, slug string) (models.Document, error) {
	if err := authorize(ctx, actor, policies.ViewDocument(project)); err != nil {
		return models.Document{}, err
	}
	doc, err := model.Query[models.Document]().Where("project_id", "=", project.ID).Where("slug", "=", slug).First(ctx)
	if db.IsNotFound(err) {
		return models.Document{}, errDocumentNotFound
	}

	return doc, err
}

func atlasDocument(doc models.Document) atlas.Document {
	return atlas.Document{
		ID: doc.Slug, Title: doc.Title, Summary: doc.Summary, Category: doc.Category, Status: doc.Status,
		Format: doc.Format, Tags: doc.Tags.V, Evidence: doc.Evidence.V, Body: doc.Body,
		CreatedByName: doc.CreatedByName, UpdatedByName: doc.UpdatedByName,
		CreatedAt: doc.CreatedAt.UTC().Format(time.RFC3339Nano), UpdatedAt: doc.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func atlasDocuments(docs []models.Document) []atlas.Document {
	out := make([]atlas.Document, 0, len(docs))
	for _, doc := range docs {
		out = append(out, atlasDocument(doc))
	}

	return out
}

// BuildProjectAtlasFromDocuments builds the data and system ER snapshot from already-loaded documents.
func BuildProjectAtlasFromDocuments(ctx context.Context, project *models.Project, docs []models.Document) AtlasSnapshot {
	summary := atlas.ProjectSummary{ID: project.ID, Slug: project.Slug, Name: project.Name, AccentColor: project.AccentColor}

	return atlas.BuildAtlasFromDocuments(atlasDocuments(docs)).Snapshot(summary, date.Now(ctx).UTC().Format(time.RFC3339))
}

// BuildProjectAtlas lays out the project's formal documents as the data and system ER graphs.
func BuildProjectAtlas(ctx context.Context, actor *models.User, project *models.Project) (AtlasSnapshot, error) {
	docs, err := ListProjectDocuments(ctx, actor, project)
	if err != nil {
		return AtlasSnapshot{}, err
	}

	return BuildProjectAtlasFromDocuments(ctx, project, docs), nil
}

func SearchProjectDocuments(ctx context.Context, actor *models.User, project *models.Project, query SearchQuery) (SearchResult, error) {
	docs, err := ListProjectDocuments(ctx, actor, project)
	if err != nil {
		return SearchResult{}, err
	}

	return atlas.SearchDocuments(atlasDocuments(docs), query), nil
}
