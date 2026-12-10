package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/actions"
)

type ListProjectsInput struct{}

type ProjectSummary struct {
	ID          int64   `json:"id"`
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
}

type ListProjectsOutput struct {
	Projects []ProjectSummary `json:"projects"`
}

type UpsertDocumentInput struct {
	ProjectSlug string `json:"project_slug" jsonschema:"Target project slug"`
	Slug        string `json:"slug" jsonschema:"Document slug within the project"`
	Title       string `json:"title" jsonschema:"Document title"`
	Body        string `json:"body" jsonschema:"Markdown document body"`
}

type UpsertDocumentOutput struct {
	ID            int64  `json:"id"`
	ProjectID     int64  `json:"project_id"`
	Slug          string `json:"slug"`
	Title         string `json:"title"`
	UpdatedByName string `json:"updated_by_name"`
}

func New() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "context-atlas",
		Version: "0.1.0-spike2",
	}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "context_list_projects",
		Description: "List projects accessible to the authenticated user and PAT (requires atlas:read scope).",
	}, handleListProjects)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "context_upsert_document",
		Description: "Create or update a project document (requires docs:write scope and editor/owner/admin role).",
	}, handleUpsertDocument)

	return server
}

func handleListProjects(
	ctx context.Context,
	_ *mcp.CallToolRequest,
	_ ListProjectsInput,
) (*mcp.CallToolResult, ListProjectsOutput, error) {
	projects, err := actions.ListProjects(ctx)
	if err != nil {
		return nil, ListProjectsOutput{}, err
	}

	summaries := make([]ProjectSummary, len(projects))
	for i, project := range projects {
		summaries[i] = ProjectSummary{
			ID:          project.ID,
			Slug:        project.Slug,
			Name:        project.Name,
			Description: project.Description,
		}
	}

	return nil, ListProjectsOutput{Projects: summaries}, nil
}

func handleUpsertDocument(
	ctx context.Context,
	_ *mcp.CallToolRequest,
	input UpsertDocumentInput,
) (*mcp.CallToolResult, UpsertDocumentOutput, error) {
	doc, err := actions.UpsertDocument(ctx, actions.UpsertDocumentInput{
		ProjectSlug: input.ProjectSlug,
		Slug:        input.Slug,
		Title:       input.Title,
		Body:        input.Body,
	})
	if err != nil {
		return nil, UpsertDocumentOutput{}, err
	}

	return nil, UpsertDocumentOutput{
		ID:            doc.ID,
		ProjectID:     doc.ProjectID,
		Slug:          doc.Slug,
		Title:         doc.Title,
		UpdatedByName: doc.UpdatedByName,
	}, nil
}
