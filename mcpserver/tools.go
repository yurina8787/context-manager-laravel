package mcpserver

import (
	"context"
	"slices"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/actions"
	"app/models"
)

// Outputs are typed as any: the SDK would otherwise validate them against a schema inferred
// from Go types, which cannot express the atlas snapshot's maps and optional lists.

type ProjectSummary struct {
	ID          int64   `json:"id"`
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	AccentColor string  `json:"accentColor"`
}

type DocumentSummary struct {
	Slug          string    `json:"slug"`
	Title         string    `json:"title"`
	Summary       string    `json:"summary"`
	Category      string    `json:"category"`
	Status        string    `json:"status"`
	Format        string    `json:"format"`
	Tags          []string  `json:"tags"`
	UpdatedByName string    `json:"updatedByName"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type DocumentView struct {
	DocumentSummary
	Evidence      []string  `json:"evidence"`
	Body          string    `json:"body"`
	CreatedByName string    `json:"createdByName"`
	CreatedAt     time.Time `json:"createdAt"`
}

func summarize(doc models.Document) DocumentSummary {
	return DocumentSummary{
		Slug: doc.Slug, Title: doc.Title, Summary: doc.Summary, Category: doc.Category, Status: doc.Status,
		Format: doc.Format, Tags: orEmpty(doc.Tags.V), UpdatedByName: doc.UpdatedByName, UpdatedAt: doc.UpdatedAt.UTC(),
	}
}

func view(doc models.Document) DocumentView {
	return DocumentView{
		DocumentSummary: summarize(doc), Evidence: orEmpty(doc.Evidence.V), Body: doc.Body,
		CreatedByName: doc.CreatedByName, CreatedAt: doc.CreatedAt.UTC(),
	}
}

func orEmpty(items []string) []string {
	if items == nil {
		return []string{}
	}

	return items
}

type ProjectInput struct {
	Project string `json:"project" jsonschema:"the project's slug, from context_list_projects"`
}

type DocumentRef struct {
	Project string `json:"project" jsonschema:"the project's slug"`
	Slug    string `json:"slug" jsonschema:"the document's slug"`
}

func listProjects(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	a, err := authenticated(ctx, models.ScopeAtlasRead)
	if err != nil {
		return nil, nil, failure(err)
	}
	projects, err := actions.ListViewableProjects(ctx, a.user)
	if err != nil {
		return nil, nil, failure(err)
	}

	out := []ProjectSummary{}
	for _, p := range projects {
		if a.pat.AllowsProject(p.ID) {
			out = append(out, ProjectSummary{ID: p.ID, Slug: p.Slug, Name: p.Name, Description: p.Description, AccentColor: p.AccentColor})
		}
	}

	return nil, map[string]any{"projects": out}, nil
}

func listDocuments(ctx context.Context, _ *mcp.CallToolRequest, in ProjectInput) (*mcp.CallToolResult, any, error) {
	a, project, err := inProject(ctx, models.ScopeAtlasRead, in.Project)
	if err != nil {
		return nil, nil, failure(err)
	}
	docs, err := actions.ListProjectDocuments(ctx, a.user, &project)
	if err != nil {
		return nil, nil, failure(err)
	}

	out := make([]DocumentSummary, 0, len(docs))
	for _, doc := range docs {
		out = append(out, summarize(doc))
	}

	return nil, map[string]any{"documents": out}, nil
}

func getDocument(ctx context.Context, _ *mcp.CallToolRequest, in DocumentRef) (*mcp.CallToolResult, any, error) {
	a, project, err := inProject(ctx, models.ScopeAtlasRead, in.Project)
	if err != nil {
		return nil, nil, failure(err)
	}
	doc, err := actions.GetProjectDocumentBySlug(ctx, a.user, &project, in.Slug)
	if err != nil {
		return nil, nil, failure(err)
	}

	return nil, map[string]any{"document": view(doc)}, nil
}

func getAtlas(ctx context.Context, _ *mcp.CallToolRequest, in ProjectInput) (*mcp.CallToolResult, any, error) {
	a, project, err := inProject(ctx, models.ScopeAtlasRead, in.Project)
	if err != nil {
		return nil, nil, failure(err)
	}
	snapshot, err := actions.BuildProjectAtlas(ctx, a.user, &project)
	if err != nil {
		return nil, nil, failure(err)
	}

	return nil, snapshot, nil
}

type RenderT3ViewInput struct {
	Project string `json:"project" jsonschema:"the project's slug"`
	DocID   string `json:"docId,omitempty" jsonschema:"a document slug to feature; omit for the project overview"`
}

func renderT3View(ctx context.Context, _ *mcp.CallToolRequest, in RenderT3ViewInput) (*mcp.CallToolResult, any, error) {
	a, project, err := inProject(ctx, models.ScopeAtlasRead, in.Project)
	if err != nil {
		return nil, nil, failure(err)
	}
	html, err := actions.RenderT3View(ctx, a.user, &project, actions.RenderT3ViewInput{DocID: in.DocID})
	if err != nil {
		return nil, nil, failure(err)
	}

	return nil, map[string]any{"html": html}, nil
}

type UpsertDocumentInput struct {
	Project           string    `json:"project" jsonschema:"the project's slug"`
	Slug              string    `json:"slug" jsonschema:"the document's slug, lowercase words joined by hyphens"`
	Evidence          *[]string `json:"evidence,omitempty" jsonschema:"at least one fact this is based on, such as file:src/app.go, commit:abc123, issue:#12 or decision:ADR-3; required when creating, preserved on partial update if omitted"`
	Title             *string   `json:"title,omitempty" jsonschema:"required when creating"`
	Summary           *string   `json:"summary,omitempty"`
	Category          *string   `json:"category,omitempty" jsonschema:"a factual category such as spec, architecture, data-model, decision or mockup; required when creating"`
	Status            *string   `json:"status,omitempty" jsonschema:"draft, active, deprecated or archived; required when creating"`
	Format            *string   `json:"format,omitempty" jsonschema:"markdown (default) or html"`
	Tags              *[]string `json:"tags,omitempty"`
	Body              *string   `json:"body,omitempty" jsonschema:"Markdown with Mermaid and er blocks, or a self-contained HTML page without external URLs"`
	ExpectedUpdatedAt *string   `json:"expectedUpdatedAt,omitempty" jsonschema:"the updatedAt you last read; the call fails with 409 if the document changed since"`
}

func upsertDocument(ctx context.Context, _ *mcp.CallToolRequest, in UpsertDocumentInput) (*mcp.CallToolResult, any, error) {
	a, project, err := inProject(ctx, models.ScopeDocsWrite, in.Project)
	if err != nil {
		return nil, nil, failure(err)
	}
	expected, err := parseTime(in.ExpectedUpdatedAt)
	if err != nil {
		return nil, nil, failure(err)
	}
	result, err := actions.PartialUpsertDocument(ctx, a.user, &project, actions.PartialDocumentInput{
		Slug: in.Slug, Title: in.Title, Summary: in.Summary, Category: in.Category, Status: in.Status, Format: in.Format,
		Tags: in.Tags, Evidence: in.Evidence, Body: in.Body, ExpectedUpdatedAt: expected, ViaPATName: a.pat.Name,
	})
	if err != nil {
		return nil, nil, failure(err)
	}

	return nil, map[string]any{"document": view(result.Document), "created": result.Created}, nil
}

func deleteDocument(ctx context.Context, _ *mcp.CallToolRequest, in DocumentRef) (*mcp.CallToolResult, any, error) {
	a, project, err := inProject(ctx, models.ScopeDocsWrite, in.Project)
	if err != nil {
		return nil, nil, failure(err)
	}
	doc, err := actions.GetProjectDocumentBySlug(ctx, a.user, &project, in.Slug)
	if err != nil {
		return nil, nil, failure(err)
	}
	if err := actions.DeleteDocument(ctx, a.user, &project, &doc); err != nil {
		return nil, nil, failure(err)
	}

	return nil, map[string]any{"deleted": doc.Slug}, nil
}

type PresentSimulationInput struct {
	Project string `json:"project" jsonschema:"the project's slug"`
	Slug    string `json:"slug" jsonschema:"a slug for the proposal"`
	Title   string `json:"title"`
	Summary string `json:"summary,omitempty"`
	Format  string `json:"format,omitempty" jsonschema:"markdown (default) or html"`
	Body    string `json:"body" jsonschema:"the proposal: Mermaid diagrams, er blocks or a self-contained HTML mock-up"`
}

func presentSimulation(ctx context.Context, _ *mcp.CallToolRequest, in PresentSimulationInput) (*mcp.CallToolResult, any, error) {
	a, project, err := inProject(ctx, models.ScopeSimulationsWrite, in.Project)
	if err != nil {
		return nil, nil, failure(err)
	}
	sim, err := actions.CreateSimulation(ctx, a.user, &project, actions.SimulationInput{
		Slug: in.Slug, Title: in.Title, Summary: in.Summary, Format: in.Format, Body: in.Body, ViaPATName: a.pat.Name,
	})
	if err != nil {
		return nil, nil, failure(err)
	}

	return nil, map[string]any{"simulation": map[string]any{
		"id": sim.ID, "slug": sim.Slug, "title": sim.Title, "format": sim.Format,
		"createdByName": sim.CreatedByName, "expiresAt": sim.ExpiresAt.UTC(),
	}}, nil
}

type FocusHighlightInput struct {
	Project    string   `json:"project" jsonschema:"the project's slug"`
	View       string   `json:"view" jsonschema:"the tab to show: document, diagram, data (database ER), system (system ER) or tasks (Kanban board)"`
	DocID      string   `json:"docId,omitempty" jsonschema:"the document's slug; required for the document view"`
	Targets    []string `json:"targets,omitempty" jsonschema:"nodes to outline, such as a state name, an ER table or column, or a heading"`
	Message    string   `json:"message,omitempty" jsonschema:"a short explanation shown next to the highlight"`
	TTLSeconds int      `json:"ttlSeconds,omitempty" jsonschema:"how long the highlight stays, 1 to 600 seconds (default 60)"`
}

func focusHighlight(ctx context.Context, _ *mcp.CallToolRequest, in FocusHighlightInput) (*mcp.CallToolResult, any, error) {
	a, project, err := inProject(ctx, models.ScopeFocusWrite, in.Project)
	if err != nil {
		return nil, nil, failure(err)
	}
	event, err := actions.PublishFocusHighlight(ctx, a.user, &project, actions.FocusHighlightInput{
		DocID: in.DocID, View: in.View, Targets: slices.Clone(in.Targets), Message: in.Message,
		TTLSeconds: in.TTLSeconds, ViaPATName: a.pat.Name,
	})
	if err != nil {
		return nil, nil, failure(err)
	}

	return nil, map[string]any{"highlight": event}, nil
}
