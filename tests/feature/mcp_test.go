package feature_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

// throughClient sends the MCP client's HTTP requests to the application under test.
type throughClient struct {
	client *laraveltest.Client
	token  string
}

func (rt throughClient) RoundTrip(req *http.Request) (*http.Response, error) {
	res := rt.client.WithToken(rt.token).Do(req)

	return &http.Response{
		StatusCode: res.Status,
		Status:     fmt.Sprintf("%d %s", res.Status, http.StatusText(res.Status)),
		Header:     res.Header.Clone(),
		Body:       io.NopCloser(strings.NewReader(res.Body)),
		Request:    req,
	}, nil
}

func connectMCP(t *testing.T, client *laraveltest.Client, token string) *mcp.ClientSession {
	t.Helper()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "feature-test", Version: "1.0.0"}, nil).Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint:             "http://localhost/api/mcp",
		HTTPClient:           &http.Client{Transport: throughClient{client.NewBrowser(), token}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })

	return session
}

// callTool returns the tool's structured output, or its error text when the tool failed.
func callTool(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) (map[string]any, string) {
	t.Helper()
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	text := ""
	if len(res.Content) > 0 {
		if content, ok := res.Content[0].(*mcp.TextContent); ok {
			text = content.Text
		}
	}
	if res.IsError {
		return nil, text
	}

	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("%s returned %q: %v", name, text, err)
	}

	return out, ""
}

func mustCall(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	out, failure := callTool(t, session, name, args)
	if failure != "" {
		t.Fatalf("%s failed: %s", name, failure)
	}

	return out
}

func mustFail(t *testing.T, session *mcp.ClientSession, name string, args map[string]any, want ...string) {
	t.Helper()
	_, failure := callTool(t, session, name, args)
	if failure == "" {
		t.Fatalf("%s succeeded, want a failure mentioning %q", name, want)
	}
	for _, part := range want {
		if !strings.Contains(failure, part) {
			t.Fatalf("%s failed with %q, want it to mention %q", name, failure, part)
		}
	}
}

func path(value any, keys ...string) any {
	for _, key := range keys {
		value = value.(map[string]any)[key]
	}

	return value
}

func upsertArgs(project, slug string, extra map[string]any) map[string]any {
	args := map[string]any{
		"project": project, "slug": slug, "title": "Checkout flow", "summary": "How checkout works", "category": "spec",
		"status": "active", "evidence": []string{"file:src/checkout.go"},
		"body": "# Checkout\n\n```er\n" + `[{"name":"Order","kind":"table","fields":[{"name":"id","type":"int","key":"pk"}]},` +
			`{"name":"Checkout","kind":"service","relations":[{"to":"Order","label":"writes"}]}]` + "\n```\n",
	}
	for key, value := range extra {
		args[key] = value
	}

	return args
}

func TestEveryToolIsServedOverStreamableHTTP(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	token, _ := issuePAT(t, client, &w.editor, "claude", allScopes)
	session := connectMCP(t, client, token)

	listed, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	want := []string{
		"context_delete_document", "context_focus_highlight", "context_get_atlas", "context_get_document", "context_list_documents",
		"context_list_projects", "context_present_simulation", "context_render_t3_view", "context_upsert_document",
	}
	if !slices.Equal(names, want) {
		t.Fatalf("tools = %v, want %v", names, want)
	}

	projects := mustCall(t, session, "context_list_projects", nil)["projects"].([]any)
	if len(projects) != 1 || path(projects[0], "slug") != w.project.Slug {
		t.Fatalf("projects = %v", projects)
	}

	created := mustCall(t, session, "context_upsert_document", upsertArgs(w.project.Slug, "checkout-flow", nil))
	if created["created"] != true || path(created, "document", "updatedByName") != w.editor.Name+" (via claude)" {
		t.Fatalf("upsert = %v", created)
	}

	docs := mustCall(t, session, "context_list_documents", map[string]any{"project": w.project.Slug})["documents"].([]any)
	if len(docs) != 1 || path(docs[0], "slug") != "checkout-flow" || path(docs[0], "body") != nil {
		t.Fatalf("documents = %v", docs)
	}
	doc := mustCall(t, session, "context_get_document", map[string]any{"project": w.project.Slug, "slug": "checkout-flow"})
	if !strings.Contains(path(doc, "document", "body").(string), "```er") || len(path(doc, "document", "evidence").([]any)) != 1 {
		t.Fatalf("document = %v", doc)
	}
	mustFail(t, session, "context_get_document", map[string]any{"project": w.project.Slug, "slug": "missing"}, "404")

	snapshot := mustCall(t, session, "context_get_atlas", map[string]any{"project": w.project.Slug})
	if len(path(snapshot, "atlas", "layers", "data", "entities").([]any)) != 1 || len(path(snapshot, "atlas", "layers", "system", "entities").([]any)) != 1 {
		t.Fatalf("atlas layers = %v", path(snapshot, "atlas", "layers"))
	}

	html := mustCall(t, session, "context_render_t3_view", map[string]any{"project": w.project.Slug, "docId": "checkout-flow"})["html"].(string)
	if !strings.HasPrefix(html, "<!DOCTYPE html>") || !strings.Contains(html, "Checkout flow") ||
		strings.Contains(html, `src="http`) || strings.Contains(html, `href="http`) || strings.Contains(html, "<script src") {
		t.Fatalf("the T3 view is not a self-contained page: %.200s", html)
	}

	mustCall(t, session, "context_delete_document", map[string]any{"project": w.project.Slug, "slug": "checkout-flow"})
	client.AssertDatabaseEmpty("documents")
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "document.deleted", "actor_user_id": w.editor.ID})
	mustFail(t, session, "context_delete_document", map[string]any{"project": w.project.Slug, "slug": "checkout-flow"}, "404")
}

func TestUpsertMergesPartialUpdatesAndRetriesSafely(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	token, _ := issuePAT(t, client, &w.editor, "claude", []string{models.ScopeAtlasRead, models.ScopeDocsWrite})
	session := connectMCP(t, client, token)
	slug := w.project.Slug

	// Evidence is required on every write, and a new document needs its fact fields.
	mustFail(t, session, "context_upsert_document", upsertArgs(slug, "checkout-flow", map[string]any{"evidence": []string{}}), "422", "evidence")
	noEvidence := upsertArgs(slug, "checkout-flow", nil)
	delete(noEvidence, "evidence")
	mustFail(t, session, "context_upsert_document", noEvidence, "evidence")
	mustFail(t, session, "context_upsert_document", map[string]any{"project": slug, "slug": "checkout-flow", "evidence": []string{"file:a.go"}}, "422")
	mustFail(t, session, "context_upsert_document", upsertArgs(slug, "my-notes", map[string]any{"category": "note"}), "422")
	mustFail(t, session, "context_upsert_document", upsertArgs(slug, "checkout-flow", map[string]any{"expectedUpdatedAt": "2026-01-01T00:00:00Z"}), "409")
	client.AssertDatabaseEmpty("documents")

	first := mustCall(t, session, "context_upsert_document", upsertArgs(slug, "checkout-flow", nil))
	seen := path(first, "document", "updatedAt").(string)

	// A retry of the same call, without expectedUpdatedAt, succeeds instead of conflicting.
	client.Travel(time.Minute)
	retried := mustCall(t, session, "context_upsert_document", upsertArgs(slug, "checkout-flow", nil))
	if retried["created"] != false {
		t.Fatalf("retry = %v", retried)
	}

	// Only the fields passed change.
	client.Travel(time.Minute)
	partial := mustCall(t, session, "context_upsert_document", map[string]any{
		"project": slug, "slug": "checkout-flow", "title": "Checkout v2", "evidence": []string{"commit:abc123"},
	})
	if path(partial, "document", "title") != "Checkout v2" || path(partial, "document", "category") != "spec" ||
		!strings.Contains(path(partial, "document", "body").(string), "```er") || path(partial, "document", "summary") != "How checkout works" {
		t.Fatalf("partial update = %v", partial)
	}

	// Omitting evidence on a partial update preserves stored evidence, while explicitly clearing it fails 422.
	client.Travel(time.Minute)
	preserved := mustCall(t, session, "context_upsert_document", map[string]any{
		"project": slug, "slug": "checkout-flow", "summary": "Updated summary only",
	})
	if gotEv := path(preserved, "document", "evidence").([]any); len(gotEv) != 1 || gotEv[0] != "commit:abc123" {
		t.Fatalf("partial update without evidence lost stored evidence: %v", preserved)
	}
	mustFail(t, session, "context_upsert_document", map[string]any{
		"project": slug, "slug": "checkout-flow", "evidence": []string{},
	}, "422", "evidence")

	// A stale expectedUpdatedAt is a conflict and changes nothing.
	mustFail(t, session, "context_upsert_document", map[string]any{
		"project": slug, "slug": "checkout-flow", "title": "Late", "evidence": []string{"commit:late"}, "expectedUpdatedAt": seen,
	}, "409")
	current := path(preserved, "document", "updatedAt").(string)
	mustCall(t, session, "context_upsert_document", map[string]any{
		"project": slug, "slug": "checkout-flow", "status": "deprecated", "evidence": []string{"decision:ADR-9"}, "expectedUpdatedAt": current,
	})
	client.AssertDatabaseHas("documents", db.Values{
		"slug": "checkout-flow", "title": "Checkout v2", "status": "deprecated",
		"created_by_name": w.editor.Name + " (via claude)", "updated_by_name": w.editor.Name + " (via claude)",
	})
	client.AssertDatabaseCount("documents", 1)
}

func TestSimulationsFromAgentsStayOutOfTheFormalRecord(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	token, _ := issuePAT(t, client, &w.editor, "claude", allScopes)
	session := connectMCP(t, client, token)

	out := mustCall(t, session, "context_present_simulation", map[string]any{
		"project": w.project.Slug, "slug": "new-checkout", "title": "What if checkout were one page", "format": "html",
		"body": "<!doctype html><h1>One page checkout</h1>",
	})
	if path(out, "simulation", "createdByName") != w.editor.Name+" (via claude)" {
		t.Fatalf("simulation = %v", out)
	}
	client.AssertDatabaseHas("ephemeral_simulations", db.Values{"slug": "new-checkout", "created_by_name": w.editor.Name + " (via claude)"})
	client.AssertDatabaseEmpty("documents")
	docs := mustCall(t, session, "context_list_documents", map[string]any{"project": w.project.Slug})["documents"].([]any)
	snapshot := mustCall(t, session, "context_get_atlas", map[string]any{"project": w.project.Slug})
	if len(docs) != 0 || len(snapshot["documents"].([]any)) != 0 {
		t.Fatal("a simulation leaked into the formal documents")
	}
}

func TestToolsEnforceScopesProjectsAndRoles(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	other := client.Create(factories.Project)
	exec(t, client, "insert into project_members (project_id, user_id, role, created_at, updated_at) values (?, ?, ?, ?, ?)",
		other.ID, w.editor.ID, models.ProjectOwner, client.Now(), client.Now())

	readOnly := connectMCP(t, client, plain(issuePAT(t, client, &w.editor, "reader", []string{models.ScopeAtlasRead})))
	mustFail(t, readOnly, "context_upsert_document", upsertArgs(w.project.Slug, "checkout-flow", nil), "403", "docs:write")
	mustFail(t, readOnly, "context_present_simulation", map[string]any{"project": w.project.Slug, "slug": "x", "title": "X", "body": "x"}, "403", "simulations:write")
	mustFail(t, readOnly, "context_focus_highlight", map[string]any{"project": w.project.Slug, "view": "data"}, "403", "focus:write")

	pinned := connectMCP(t, client, plain(issuePAT(t, client, &w.editor, "pinned", allScopes, w.project.ID)))
	if projects := mustCall(t, pinned, "context_list_projects", nil)["projects"].([]any); len(projects) != 1 {
		t.Fatalf("a pinned token saw %d projects", len(projects))
	}
	mustFail(t, pinned, "context_get_atlas", map[string]any{"project": other.Slug}, "404")
	mustFail(t, pinned, "context_upsert_document", upsertArgs(other.Slug, "checkout-flow", nil), "404")

	viewer := connectMCP(t, client, plain(issuePAT(t, client, &w.viewer, "viewer", allScopes)))
	mustCall(t, viewer, "context_get_atlas", map[string]any{"project": w.project.Slug})
	mustFail(t, viewer, "context_upsert_document", upsertArgs(w.project.Slug, "checkout-flow", nil), "403")
	mustFail(t, viewer, "context_present_simulation", map[string]any{"project": w.project.Slug, "slug": "x", "title": "X", "body": "x"}, "403")

	outsider := connectMCP(t, client, plain(issuePAT(t, client, &w.outsider, "outsider", allScopes)))
	mustFail(t, outsider, "context_get_atlas", map[string]any{"project": w.project.Slug}, "404")
	mustFail(t, outsider, "context_get_atlas", map[string]any{"project": "does-not-exist"}, "404")
	client.AssertDatabaseEmpty("documents")
	client.AssertDatabaseEmpty("ephemeral_simulations")
}

func TestTheMCPEndpointNeedsALiveToken(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	initialize := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"}

	client.NewBrowser().WithHeader("Accept", "application/json, text/event-stream").PostJSON("/api/mcp", initialize).AssertUnauthorized()
	bearer(client, "ctxm_00000000_00000000000000000000000000000000").WithHeader("Accept", "application/json, text/event-stream").
		PostJSON("/api/mcp", initialize).AssertUnauthorized()

	token, pat := issuePAT(t, client, &w.editor, "claude", allScopes)
	session := connectMCP(t, client, token)
	mustCall(t, session, "context_list_projects", nil)
	exec(t, client, "update personal_access_tokens set revoked_at = ? where id = ?", client.Now(), pat.ID)
	if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "context_list_projects"}); err == nil {
		t.Fatal("a revoked token kept working")
	}
}
