// Package mcpserver exposes Context Atlas to AI agents over the Model Context Protocol. Every
// tool authenticates with a personal access token and then runs the same policies and actions
// as the web app, so an agent can never do more than its owner.
package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/actions"
	"app/authguard"
	"app/models"
)

const instructions = `Context Atlas keeps a project's agreed facts as documents with data and system ER diagrams.
Explain visually: prefer Mermaid use-case, state and sequence diagrams, separated data/system ER blocks
and self-contained HTML mock-ups over long prose. Every document write must cite evidence.
Use context_present_simulation for anything not yet decided, and context_focus_highlight to show people what you mean.`

// New returns a server with every Context Atlas tool registered.
func New() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "context-atlas", Version: "1.0.0"}, &mcp.ServerOptions{Instructions: instructions})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "context_list_projects",
		Description: "List the projects this token can read. Requires atlas:read.",
	}, listProjects)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "context_list_documents",
		Description: "List a project's formal documents without their bodies. Requires atlas:read.",
	}, listDocuments)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "context_get_document",
		Description: "Read one formal document, including its body and evidence. Requires atlas:read.",
	}, getDocument)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "context_get_atlas",
		Description: "Get the project's ContextAtlasSnapshot: documents plus the separated data (layers.data) and system (layers.system) ER graphs and diagnostics. Requires atlas:read.",
	}, getAtlas)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "context_render_t3_view",
		Description: "Render the project's atlas as one self-contained, offline HTML page (no external URLs) to show inline. Requires atlas:read.",
	}, renderT3View)
	mcp.AddTool(server, &mcp.Tool{
		Name: "context_upsert_document",
		Description: "Create a formal, fact-based document or update the fields you pass (omitted fields keep their value). " +
			"evidence is required when creating a document (and preserved on partial updates when omitted; clearing it is refused): file paths, commits, issues/PRs or decision records. Private notes are refused; " +
			"use context_present_simulation for proposals. Pass expectedUpdatedAt to fail with 409 if someone changed the document since you read it. " +
			"Requires docs:write and the editor or owner role.",
	}, upsertDocument)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "context_delete_document",
		Description: "Delete a formal document and its comments. Requires docs:write and the editor or owner role.",
	}, deleteDocument)
	mcp.AddTool(server, &mcp.Tool{
		Name: "context_present_simulation",
		Description: "Show people an undecided proposal, tentative diagram or HTML mock-up. It is kept apart from the formal documents " +
			"and expires after 24 hours unless a person promotes it. Requires simulations:write and the editor or owner role.",
	}, presentSimulation)
	mcp.AddTool(server, &mcp.Tool{
		Name: "context_focus_highlight",
		Description: "Point the people following the project in their browser at a document, diagram tab or nodes (state names, ER tables, headings). " +
			"Delivered live to browsers served by the same web server, so use the HTTP endpoint for Follow AI. Requires focus:write.",
	}, focusHighlight)

	return server
}

// agent is the token and its owner, re-read from the database for every call.
type agent struct {
	user *models.User
	pat  *models.PersonalAccessToken
}

func authenticated(ctx context.Context, scope string) (agent, error) {
	pat := authguard.PATFrom(ctx)
	if err := authguard.AuthorizePAT(ctx, pat, scope, 0); err != nil {
		return agent{}, err
	}

	return agent{user: models.CurrentUser(ctx), pat: pat}, nil
}

// inProject authenticates the call and finds a project the token and its owner may both reach.
func inProject(ctx context.Context, scope, slug string) (agent, models.Project, error) {
	a, err := authenticated(ctx, scope)
	if err != nil {
		return agent{}, models.Project{}, err
	}
	project, err := actions.FindProject(ctx, a.user, slug)
	if err != nil {
		return agent{}, models.Project{}, err
	}
	if err := authguard.AuthorizePAT(ctx, a.pat, scope, project.ID); err != nil {
		return agent{}, models.Project{}, err
	}

	return a, project, nil
}

// failure turns a refusal into a tool error that names its HTTP status, so an agent can tell a
// conflict (409) from a validation error (422) or a missing permission (403/404).
func failure(err error) error {
	var rejection *actions.Rejection
	var denial *auth.Denial
	if errors.As(err, &rejection) || errors.As(err, &denial) || errors.Is(err, auth.ErrUnauthenticated) {
		status := web.StatusOf(err)

		return fmt.Errorf("%d %s: %w", status, http.StatusText(status), err)
	}

	return fmt.Errorf("500 Internal Server Error: an unexpected error occurred")
}

func parseTime(value *string) (*time.Time, error) {
	if value == nil || *value == "" {
		return nil, nil
	}
	at, err := time.Parse(time.RFC3339Nano, *value)
	if err != nil {
		return nil, &actions.Rejection{Status: http.StatusUnprocessableEntity, Field: "expectedUpdatedAt", Message: "Use an RFC 3339 time, as updatedAt returns it."}
	}

	return &at, nil
}
