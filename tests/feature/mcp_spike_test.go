package feature_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/authguard"
	"app/bootstrap"
	"app/database/factories"
	"app/mcpserver"
	"app/models"
	"app/tests"
)

type webtestRoundTripper struct {
	client *laraveltest.Client
	token  string
}

func (rt *webtestRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	if rt.token != "" {
		clone.Header.Set("Authorization", "Bearer "+rt.token)
	}
	res := rt.client.Do(clone)

	return &http.Response{
		StatusCode: res.Status,
		Status:     fmt.Sprintf("%d %s", res.Status, http.StatusText(res.Status)),
		Header:     res.Header.Clone(),
		Body:       io.NopCloser(strings.NewReader(res.Body)),
		Request:    clone,
	}, nil
}

type bearerTransport struct {
	base  http.RoundTripper
	token string
}

func (bt *bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	if bt.token != "" {
		clone.Header.Set("Authorization", "Bearer "+bt.token)
	}
	base := bt.base
	if base == nil {
		base = http.DefaultTransport
	}

	return base.RoundTrip(clone)
}

func connectHTTPMCP(t *testing.T, client *laraveltest.Client, rawToken string) *mcp.ClientSession {
	t.Helper()

	mcpClient := mcp.NewClient(&mcp.Implementation{Name: "spike2-test", Version: "0.1.0"}, nil)
	session, err := mcpClient.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint:             "http://example.test/api/mcp",
		HTTPClient:           &http.Client{Transport: &webtestRoundTripper{client: client, token: rawToken}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("connect HTTP MCP: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })

	return session
}

func callToolJSON[Out any](t *testing.T, ctx context.Context, session *mcp.ClientSession, name string, args map[string]any) (*mcp.CallToolResult, Out) {
	t.Helper()

	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      name,
		Arguments: args,
	})
	if err != nil {
		t.Fatalf("CallTool(%s) transport/protocol error: %v", name, err)
	}

	var out Out
	if !res.IsError && len(res.Content) > 0 {
		if text, ok := res.Content[0].(*mcp.TextContent); ok {
			if err := json.Unmarshal([]byte(text.Text), &out); err != nil {
				t.Fatalf("unmarshal %s tool output %q: %v", name, text.Text, err)
			}
		}
	}

	return res, out
}

func toolErrorText(res *mcp.CallToolResult) string {
	if res == nil || len(res.Content) == 0 {
		return ""
	}
	if text, ok := res.Content[0].(*mcp.TextContent); ok {
		return text.Text
	}

	return ""
}

func TestStreamableHTTPUnauthenticatedAndInvalidPAT(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	// Missing Bearer token -> 401 JSON.
	client.WithHeader("Accept", "application/json, text/event-stream").
		PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"}).
		AssertUnauthorized().
		AssertJSONPath("message", "Unauthenticated.")

	// Unknown token -> 401.
	client.WithToken("ctxm_invalid_token_value").
		WithHeader("Accept", "application/json, text/event-stream").
		PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"}).
		AssertUnauthorized()

	// Expired token -> 401.
	past := client.Now().Add(-time.Hour)
	expiredRaw, _, err := authguard.IssueToken(client.Context(), &user, "expired", []string{models.ScopeAtlasRead}, nil, &past)
	if err != nil {
		t.Fatal(err)
	}
	client.WithToken(expiredRaw).
		WithHeader("Accept", "application/json, text/event-stream").
		PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"}).
		AssertUnauthorized()

	// Revoked token -> 401.
	revokedRaw, revokedPAT, err := authguard.IssueToken(client.Context(), &user, "revoked", []string{models.ScopeAtlasRead}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	now := client.Now()
	if err := model.Update(client.Context(), &revokedPAT, db.Values{"revoked_at": &now}); err != nil {
		t.Fatal(err)
	}
	client.WithToken(revokedRaw).
		WithHeader("Accept", "application/json, text/event-stream").
		PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"}).
		AssertUnauthorized()
}

func TestStreamableHTTPAuthorizationAndRevocation(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	editor := client.Create(factories.User)
	viewer := client.Create(factories.User)
	admin := client.Create(factories.User.State(factories.Admin))

	p1 := models.Project{Slug: "atlas-core", Name: "Atlas Core"}
	p2 := models.Project{Slug: "atlas-secret", Name: "Atlas Secret"}
	if err := model.Create(ctx, &p1); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &p2); err != nil {
		t.Fatal(err)
	}

	editorM1 := models.ProjectMember{ProjectID: p1.ID, UserID: editor.ID, Role: models.ProjectRoleEditor}
	editorM2 := models.ProjectMember{ProjectID: p2.ID, UserID: editor.ID, Role: models.ProjectRoleOwner}
	viewerM1 := models.ProjectMember{ProjectID: p1.ID, UserID: viewer.ID, Role: models.ProjectRoleViewer}
	for _, m := range []*models.ProjectMember{&editorM1, &editorM2, &viewerM1} {
		if err := model.Create(ctx, m); err != nil {
			t.Fatal(err)
		}
	}

	// PAT scoped ONLY to p1 with both atlas:read and docs:write.
	rwToken, _, err := authguard.IssueToken(ctx, &editor, "editor-ci", []string{models.ScopeAtlasRead, models.ScopeDocsWrite}, []int64{p1.ID}, nil)
	if err != nil {
		t.Fatal(err)
	}

	session := connectHTTPMCP(t, client, rwToken)

	// ListTools returns our 2 tools.
	toolsRes, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	var toolNames []string
	for _, tool := range toolsRes.Tools {
		toolNames = append(toolNames, tool.Name)
	}
	if !slices.Contains(toolNames, "context_list_projects") || !slices.Contains(toolNames, "context_upsert_document") {
		t.Fatalf("expected both tools, got %v", toolNames)
	}

	// context_list_projects enforces user membership ∩ PAT project_ids -> ONLY p1.
	listRes, listOut := callToolJSON[mcpserver.ListProjectsOutput](t, t.Context(), session, "context_list_projects", map[string]any{})
	if listRes.IsError {
		t.Fatalf("unexpected error: %s", toolErrorText(listRes))
	}
	if len(listOut.Projects) != 1 || listOut.Projects[0].Slug != p1.Slug {
		t.Fatalf("expected only %q, got %+v", p1.Slug, listOut.Projects)
	}

	// context_upsert_document succeeds on p1.
	upsertRes, upsertOut := callToolJSON[mcpserver.UpsertDocumentOutput](t, t.Context(), session, "context_upsert_document", map[string]any{
		"project_slug": p1.Slug,
		"slug":         "architecture",
		"title":        "Architecture Overview",
		"body":         "# Overview\nVersion 1",
	})
	if upsertRes.IsError {
		t.Fatalf("unexpected upsert error: %s", toolErrorText(upsertRes))
	}
	expectedActor := fmt.Sprintf("%s (via editor-ci)", editor.Name)
	if upsertOut.UpdatedByName != expectedActor {
		t.Fatalf("expected actor %q, got %q", expectedActor, upsertOut.UpdatedByName)
	}
	client.AssertDatabaseHas("documents", db.Values{
		"project_id":      p1.ID,
		"slug":            "architecture",
		"title":           "Architecture Overview",
		"updated_by_name": expectedActor,
	})

	// context_upsert_document on p2 rejected (outside PAT project_ids even though user is owner!).
	p2Denied, _ := callToolJSON[mcpserver.UpsertDocumentOutput](t, t.Context(), session, "context_upsert_document", map[string]any{
		"project_slug": p2.Slug,
		"slug":         "secret",
		"title":        "Secret",
		"body":         "Denied",
	})
	if !p2Denied.IsError || !strings.Contains(toolErrorText(p2Denied), "PAT is not authorized for this project") {
		t.Fatalf("expected PAT project denial, got isError=%v text=%q", p2Denied.IsError, toolErrorText(p2Denied))
	}

	// PAT scope insufficiency: atlas:read-only token (even for system admin!) cannot upsert.
	readOnlyToken, _, err := authguard.IssueToken(ctx, &admin, "admin-readonly", []string{models.ScopeAtlasRead}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	readOnlySession := connectHTTPMCP(t, client, readOnlyToken)
	scopeDenied, _ := callToolJSON[mcpserver.UpsertDocumentOutput](t, t.Context(), readOnlySession, "context_upsert_document", map[string]any{
		"project_slug": p1.Slug,
		"slug":         "blocked",
		"title":        "Blocked",
		"body":         "No write scope",
	})
	if !scopeDenied.IsError || !strings.Contains(toolErrorText(scopeDenied), "PAT missing required scope: docs:write") {
		t.Fatalf("expected docs:write scope denial, got isError=%v text=%q", scopeDenied.IsError, toolErrorText(scopeDenied))
	}

	// Role insufficiency: viewer with docs:write PAT cannot upsert.
	viewerWriteToken, _, err := authguard.IssueToken(ctx, &viewer, "viewer-write", []string{models.ScopeAtlasRead, models.ScopeDocsWrite}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	viewerSession := connectHTTPMCP(t, client, viewerWriteToken)
	roleDenied, _ := callToolJSON[mcpserver.UpsertDocumentOutput](t, t.Context(), viewerSession, "context_upsert_document", map[string]any{
		"project_slug": p1.Slug,
		"slug":         "viewer-blocked",
		"title":        "Viewer Blocked",
		"body":         "Viewer cannot write",
	})
	if !roleDenied.IsError || !strings.Contains(toolErrorText(roleDenied), "Project editor or owner role is required") {
		t.Fatalf("expected role denial, got isError=%v text=%q", roleDenied.IsError, toolErrorText(roleDenied))
	}

	// Revoke editor's project membership mid-session -> IMMEDIATE rejection on same session!
	if err := model.Delete(ctx, &editorM1); err != nil {
		t.Fatal(err)
	}
	revokedUpsert, _ := callToolJSON[mcpserver.UpsertDocumentOutput](t, t.Context(), session, "context_upsert_document", map[string]any{
		"project_slug": p1.Slug,
		"slug":         "architecture",
		"title":        "After Revocation",
		"body":         "Must fail",
	})
	if !revokedUpsert.IsError || !strings.Contains(toolErrorText(revokedUpsert), "not a member of this project") {
		t.Fatalf("expected membership revocation denial, got isError=%v text=%q", revokedUpsert.IsError, toolErrorText(revokedUpsert))
	}

	revokedList, revokedListOut := callToolJSON[mcpserver.ListProjectsOutput](t, t.Context(), session, "context_list_projects", map[string]any{})
	if revokedList.IsError || len(revokedListOut.Projects) != 0 {
		t.Fatalf("expected empty project list after membership revocation, got isError=%v projects=%+v", revokedList.IsError, revokedListOut.Projects)
	}
}

var (
	buildBinOnce sync.Once
	builtBinPath string
	buildBinErr  error
)

func spikeBinaryPath(t *testing.T) string {
	t.Helper()

	if existing := os.Getenv("SPIKE2_BIN"); existing != "" {
		return existing
	}

	buildBinOnce.Do(func() {
		dir, err := os.MkdirTemp("", "spike2-bin-*")
		if err != nil {
			buildBinErr = err
			return
		}
		bin := filepath.Join(dir, "app")
		cmd := exec.Command("go", "build", "-o", bin, ".")
		cmd.Dir = repoRoot(t)
		out, err := cmd.CombinedOutput()
		if err != nil {
			buildBinErr = fmt.Errorf("go build failed: %w\n%s", err, string(out))
			return
		}
		builtBinPath = bin
	})
	if buildBinErr != nil {
		t.Fatal(buildBinErr)
	}

	return builtBinPath
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// tests/feature -> repo root
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

type spikeEnv struct {
	app           *laravel.App
	dbURL         string
	sqlitePath    string
	editor        models.User
	project1      models.Project
	project2      models.Project
	editorMember1 models.ProjectMember
	rwToken       string
	rwPAT         models.PersonalAccessToken
	readOnlyToken string
}

func setupIsolatedSQLiteEnv(t *testing.T) *spikeEnv {
	t.Helper()

	sqlitePath := filepath.Join(t.TempDir(), "spike2.sqlite")
	dbURL := "sqlite:" + sqlitePath

	t.Setenv("APP_ENV", "testing")
	t.Setenv("APP_DEBUG", "false")
	t.Setenv("APP_URL", "http://127.0.0.1:8000")
	t.Setenv("DATABASE_URL", dbURL)
	t.Setenv("LOG_CHANNEL", "stderr")
	t.Setenv("OTEL_SDK_DISABLED", "true")
	t.Setenv("CACHE_STORE", "memory")
	t.Setenv("SESSION_DRIVER", "memory")
	t.Setenv("QUEUE_CONNECTION", "sync")

	app, err := laravel.New(bootstrap.Options())
	if err != nil {
		t.Fatalf("laravel.New: %v", err)
	}
	t.Cleanup(func() { _ = app.Close() })

	var outBuf, errBuf bytes.Buffer
	if err := app.Call(t.Context(), console.New(nil, &outBuf, &errBuf), "migrate", "--force"); err != nil {
		t.Fatalf("migrate failed: %v\nstdout: %s\nstderr: %s", err, outBuf.String(), errBuf.String())
	}

	ctx := app.Context(t.Context())

	editor := models.User{
		Name:     "Spike Editor",
		Email:    "editor@spike2.test",
		Password: "hashed-password",
		Role:     models.SystemRoleMember,
	}
	if err := model.Create(ctx, &editor); err != nil {
		t.Fatal(err)
	}

	p1 := models.Project{Slug: "atlas-core", Name: "Atlas Core"}
	p2 := models.Project{Slug: "atlas-restricted", Name: "Atlas Restricted"}
	if err := model.Create(ctx, &p1); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &p2); err != nil {
		t.Fatal(err)
	}

	m1 := models.ProjectMember{ProjectID: p1.ID, UserID: editor.ID, Role: models.ProjectRoleEditor}
	m2 := models.ProjectMember{ProjectID: p2.ID, UserID: editor.ID, Role: models.ProjectRoleOwner}
	if err := model.Create(ctx, &m1); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &m2); err != nil {
		t.Fatal(err)
	}

	rwToken, rwPAT, err := authguard.IssueToken(ctx, &editor, "stdio-rw", []string{models.ScopeAtlasRead, models.ScopeDocsWrite}, []int64{p1.ID}, nil)
	if err != nil {
		t.Fatal(err)
	}
	readOnlyToken, _, err := authguard.IssueToken(ctx, &editor, "stdio-ro", []string{models.ScopeAtlasRead}, []int64{p1.ID}, nil)
	if err != nil {
		t.Fatal(err)
	}

	return &spikeEnv{
		app:           app,
		dbURL:         dbURL,
		sqlitePath:    sqlitePath,
		editor:        editor,
		project1:      p1,
		project2:      p2,
		editorMember1: m1,
		rwToken:       rwToken,
		rwPAT:         rwPAT,
		readOnlyToken: readOnlyToken,
	}
}

func buildStdioCmd(t *testing.T, bin string, dbURL string, token string, extraEnv ...string) *exec.Cmd {
	t.Helper()

	cmd := exec.Command(bin, "mcp", "--token-env", "CONTEXT_ATLAS_TOKEN")
	cmd.Dir = repoRoot(t)
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"APP_ENV=testing",
		"APP_DEBUG=false",
		"LOG_CHANNEL=stderr",
		"OTEL_SDK_DISABLED=true",
		"DATABASE_URL=" + dbURL,
		"CACHE_STORE=memory",
		"SESSION_DRIVER=memory",
		"QUEUE_CONNECTION=sync",
	}
	if token != "" {
		env = append(env, "CONTEXT_ATLAS_TOKEN="+token)
	}
	env = append(env, extraEnv...)
	cmd.Env = env

	return cmd
}

func TestStdioSubprocessEndToEndAndRevocation(t *testing.T) {
	bin := spikeBinaryPath(t)
	env := setupIsolatedSQLiteEnv(t)
	ctx := env.app.Context(t.Context())

	// 1. Missing PAT fails fast with non-zero exit, stderr message, and ZERO stdout bytes.
	{
		cmd := buildStdioCmd(t, bin, env.dbURL, "")
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		if err == nil {
			t.Fatal("expected error when PAT env is missing")
		}
		if stdout.Len() != 0 {
			t.Fatalf("expected 0 stdout bytes on error, got %q", stdout.String())
		}
		if !strings.Contains(stderr.String(), "missing PAT") {
			t.Fatalf("expected stderr to mention missing PAT, got %q", stderr.String())
		}
	}

	// 2. Scope insufficiency (atlas:read token calling context_upsert_document) over real stdio subprocess.
	{
		cmd := buildStdioCmd(t, bin, env.dbURL, env.readOnlyToken)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr

		mcpClient := mcp.NewClient(&mcp.Implementation{Name: "spike2-stdio-ro", Version: "0.1.0"}, nil)
		session, err := mcpClient.Connect(t.Context(), &mcp.CommandTransport{Command: cmd}, nil)
		if err != nil {
			t.Fatalf("connect stdio (ro): %v (stderr=%q)", err, stderr.String())
		}

		res, _ := callToolJSON[mcpserver.UpsertDocumentOutput](t, t.Context(), session, "context_upsert_document", map[string]any{
			"project_slug": env.project1.Slug,
			"slug":         "denied-doc",
			"title":        "Denied",
			"body":         "No write scope",
		})
		if !res.IsError || !strings.Contains(toolErrorText(res), "PAT missing required scope: docs:write") {
			t.Fatalf("expected docs:write scope denial, got isError=%v text=%q", res.IsError, toolErrorText(res))
		}
		_ = session.Close()
	}

	// 3. Happy path + live mid-session project membership revocation + live mid-session PAT revocation.
	{
		cmd := buildStdioCmd(t, bin, env.dbURL, env.rwToken)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr

		mcpClient := mcp.NewClient(&mcp.Implementation{Name: "spike2-stdio-rw", Version: "0.1.0"}, nil)
		session, err := mcpClient.Connect(t.Context(), &mcp.CommandTransport{Command: cmd}, nil)
		if err != nil {
			t.Fatalf("connect stdio (rw): %v (stderr=%q)", err, stderr.String())
		}
		defer func() { _ = session.Close() }()

		// List projects -> only project1 (PAT project_ids intersection).
		listRes, listOut := callToolJSON[mcpserver.ListProjectsOutput](t, t.Context(), session, "context_list_projects", map[string]any{})
		if listRes.IsError || len(listOut.Projects) != 1 || listOut.Projects[0].Slug != env.project1.Slug {
			t.Fatalf("expected only %q, got isError=%v projects=%+v", env.project1.Slug, listRes.IsError, listOut.Projects)
		}

		// Upsert document -> succeeds and persists to SQLite.
		upsertRes, upsertOut := callToolJSON[mcpserver.UpsertDocumentOutput](t, t.Context(), session, "context_upsert_document", map[string]any{
			"project_slug": env.project1.Slug,
			"slug":         "stdio-doc",
			"title":        "Stdio Doc",
			"body":         "Written over stdio",
		})
		if upsertRes.IsError || upsertOut.Slug != "stdio-doc" {
			t.Fatalf("unexpected upsert result: isError=%v text=%q out=%+v", upsertRes.IsError, toolErrorText(upsertRes), upsertOut)
		}

		// Revoke project membership in SQLite while stdio process stays warm.
		if err := model.Delete(ctx, &env.editorMember1); err != nil {
			t.Fatal(err)
		}
		revokedRes, _ := callToolJSON[mcpserver.UpsertDocumentOutput](t, t.Context(), session, "context_upsert_document", map[string]any{
			"project_slug": env.project1.Slug,
			"slug":         "stdio-doc",
			"title":        "After Revocation",
			"body":         "Must fail immediately",
		})
		if !revokedRes.IsError || !strings.Contains(toolErrorText(revokedRes), "not a member of this project") {
			t.Fatalf("expected immediate membership revocation denial, got isError=%v text=%q", revokedRes.IsError, toolErrorText(revokedRes))
		}

		// Revoke PAT itself in SQLite while stdio process stays warm -> immediate rejection.
		now := time.Now().UTC()
		if err := model.Update(ctx, &env.rwPAT, db.Values{"revoked_at": &now}); err != nil {
			t.Fatal(err)
		}
		_, callErr := session.CallTool(t.Context(), &mcp.CallToolParams{
			Name:      "context_list_projects",
			Arguments: map[string]any{},
		})
		if callErr == nil {
			t.Fatal("expected error after PAT revocation mid-session, got nil")
		}
	}
}

func TestSpike2Benchmarks(t *testing.T) {
	if os.Getenv("SPIKE2_BENCH") != "1" {
		t.Skip("set SPIKE2_BENCH=1 to run Spike 2 latency and hygiene benchmarks")
	}

	bin := spikeBinaryPath(t)
	env := setupIsolatedSQLiteEnv(t)

	// Start real TCP HTTP server serving the exact same Laravel app + SQLite DB.
	ts := httptest.NewServer(env.app)
	defer ts.Close()

	const coldRuns = 10
	const warmCalls = 50

	// 1. Topology A cold start: process spawn -> MCP initialize -> first tools/call.
	coldDurations := make([]time.Duration, 0, coldRuns)
	for i := range coldRuns {
		start := time.Now()
		cmd := buildStdioCmd(t, bin, env.dbURL, env.rwToken)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr

		mcpClient := mcp.NewClient(&mcp.Implementation{Name: "bench-cold", Version: "0.1.0"}, nil)
		session, err := mcpClient.Connect(t.Context(), &mcp.CommandTransport{Command: cmd}, nil)
		if err != nil {
			t.Fatalf("cold run %d connect: %v (stderr=%q)", i, err, stderr.String())
		}
		res, out := callToolJSON[mcpserver.ListProjectsOutput](t, t.Context(), session, "context_list_projects", map[string]any{})
		elapsed := time.Since(start)
		_ = session.Close()
		if res.IsError || len(out.Projects) != 1 {
			t.Fatalf("cold run %d unexpected response: isError=%v out=%+v", i, res.IsError, out)
		}
		coldDurations = append(coldDurations, elapsed)
	}

	// 2. Topology A warm tools/call (read + write mix, 50 calls).
	warmStdioRead := make([]time.Duration, 0, warmCalls)
	warmStdioWrite := make([]time.Duration, 0, warmCalls)
	{
		cmd := buildStdioCmd(t, bin, env.dbURL, env.rwToken)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		mcpClient := mcp.NewClient(&mcp.Implementation{Name: "bench-stdio-warm", Version: "0.1.0"}, nil)
		session, err := mcpClient.Connect(t.Context(), &mcp.CommandTransport{Command: cmd}, nil)
		if err != nil {
			t.Fatalf("stdio warm connect: %v (stderr=%q)", err, stderr.String())
		}
		defer func() { _ = session.Close() }()

		// 1 warmup call
		callToolJSON[mcpserver.ListProjectsOutput](t, t.Context(), session, "context_list_projects", map[string]any{})

		for i := range warmCalls {
			start := time.Now()
			res, _ := callToolJSON[mcpserver.ListProjectsOutput](t, t.Context(), session, "context_list_projects", map[string]any{})
			warmStdioRead = append(warmStdioRead, time.Since(start))
			if res.IsError {
				t.Fatalf("stdio warm read %d failed", i)
			}
		}
		for i := range warmCalls {
			start := time.Now()
			res, _ := callToolJSON[mcpserver.UpsertDocumentOutput](t, t.Context(), session, "context_upsert_document", map[string]any{
				"project_slug": env.project1.Slug,
				"slug":         "bench-stdio",
				"title":        fmt.Sprintf("Stdio Bench %d", i),
				"body":         fmt.Sprintf("Iteration %d", i),
			})
			warmStdioWrite = append(warmStdioWrite, time.Since(start))
			if res.IsError {
				t.Fatalf("stdio warm write %d failed: %s", i, toolErrorText(res))
			}
		}
	}

	// 3. Topology B warm tools/call over real loopback TCP HTTP (Streamable HTTP + Bearer PAT).
	warmHTTPRead := make([]time.Duration, 0, warmCalls)
	warmHTTPWrite := make([]time.Duration, 0, warmCalls)
	httpColdInit := make([]time.Duration, 0, coldRuns)
	{
		httpClient := &http.Client{
			Transport: &bearerTransport{
				base:  ts.Client().Transport,
				token: env.rwToken,
			},
		}

		// Measure HTTP initialize + first tools/call (warm server, new client session).
		for i := range coldRuns {
			start := time.Now()
			mcpClient := mcp.NewClient(&mcp.Implementation{Name: "bench-http-init", Version: "0.1.0"}, nil)
			session, err := mcpClient.Connect(t.Context(), &mcp.StreamableClientTransport{
				Endpoint:             ts.URL + "/api/mcp",
				HTTPClient:           httpClient,
				DisableStandaloneSSE: true,
			}, nil)
			if err != nil {
				t.Fatalf("http init %d connect: %v", i, err)
			}
			res, out := callToolJSON[mcpserver.ListProjectsOutput](t, t.Context(), session, "context_list_projects", map[string]any{})
			httpColdInit = append(httpColdInit, time.Since(start))
			_ = session.Close()
			if res.IsError || len(out.Projects) != 1 {
				t.Fatalf("http init %d failed", i)
			}
		}

		mcpClient := mcp.NewClient(&mcp.Implementation{Name: "bench-http-warm", Version: "0.1.0"}, nil)
		session, err := mcpClient.Connect(t.Context(), &mcp.StreamableClientTransport{
			Endpoint:             ts.URL + "/api/mcp",
			HTTPClient:           httpClient,
			DisableStandaloneSSE: true,
		}, nil)
		if err != nil {
			t.Fatalf("http warm connect: %v", err)
		}
		defer func() { _ = session.Close() }()

		// 1 warmup call
		callToolJSON[mcpserver.ListProjectsOutput](t, t.Context(), session, "context_list_projects", map[string]any{})

		for i := range warmCalls {
			start := time.Now()
			res, _ := callToolJSON[mcpserver.ListProjectsOutput](t, t.Context(), session, "context_list_projects", map[string]any{})
			warmHTTPRead = append(warmHTTPRead, time.Since(start))
			if res.IsError {
				t.Fatalf("http warm read %d failed", i)
			}
		}
		for i := range warmCalls {
			start := time.Now()
			res, _ := callToolJSON[mcpserver.UpsertDocumentOutput](t, t.Context(), session, "context_upsert_document", map[string]any{
				"project_slug": env.project1.Slug,
				"slug":         "bench-http",
				"title":        fmt.Sprintf("HTTP Bench %d", i),
				"body":         fmt.Sprintf("Iteration %d", i),
			})
			warmHTTPWrite = append(warmHTTPWrite, time.Since(start))
			if res.IsError {
				t.Fatalf("http warm write %d failed: %s", i, toolErrorText(res))
			}
		}
	}

	// 4. Observe LOG_CHANNEL=stdout pollution on ./app mcp exit (finishCommand slog line).
	var stdoutLogLeak string
	{
		cmd := buildStdioCmd(t, bin, env.dbURL, env.rwToken, "LOG_CHANNEL=stdout", "LOG_LEVEL=info")
		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		// Immediately close stdin so the stdio MCP server exits cleanly via EOF, triggering finishCommand().
		_ = stdin.Close()
		_ = cmd.Wait()
		stdoutLogLeak = strings.TrimSpace(stdout.String())
	}

	// 5. Also verify StreamableClientTransport with default DisableStandaloneSSE=false against Stateless=true.
	var defaultSSEErr error
	{
		httpClient := &http.Client{
			Transport: &bearerTransport{
				base:  ts.Client().Transport,
				token: env.rwToken,
			},
		}
		mcpClient := mcp.NewClient(&mcp.Implementation{Name: "bench-http-default-sse", Version: "0.1.0"}, nil)
		session, err := mcpClient.Connect(t.Context(), &mcp.StreamableClientTransport{
			Endpoint:             ts.URL + "/api/mcp",
			HTTPClient:           httpClient,
			DisableStandaloneSSE: false,
		}, nil)
		if err != nil {
			defaultSSEErr = err
		} else {
			res, _ := callToolJSON[mcpserver.ListProjectsOutput](t, t.Context(), session, "context_list_projects", map[string]any{})
			if res.IsError {
				defaultSSEErr = errors.New(toolErrorText(res))
			}
			_ = session.Close()
		}
	}

	// Print raw stats cleanly.
	t.Logf("BENCHMARK_SUMMARY:")
	t.Logf("  Topology A (stdio) Cold Start (n=%d):       %s", len(coldDurations), formatStats(coldDurations))
	t.Logf("  Topology B (HTTP)  Session Init (n=%d):     %s", len(httpColdInit), formatStats(httpColdInit))
	t.Logf("  Topology A (stdio) Warm Read (n=%d):        %s", len(warmStdioRead), formatStats(warmStdioRead))
	t.Logf("  Topology B (HTTP)  Warm Read (n=%d):        %s", len(warmHTTPRead), formatStats(warmHTTPRead))
	t.Logf("  Topology A (stdio) Warm Write (n=%d):       %s", len(warmStdioWrite), formatStats(warmStdioWrite))
	t.Logf("  Topology B (HTTP)  Warm Write (n=%d):       %s", len(warmHTTPWrite), formatStats(warmHTTPWrite))
	t.Logf("  LOG_CHANNEL=stdout leak on clean EOF:       %q", stdoutLogLeak)
	t.Logf("  Stateless HTTP w/ DisableStandaloneSSE=false: err=%v", defaultSSEErr)

	// Verify HTTP 401 exact body on real TCP server.
	resp, err := http.Post(ts.URL+"/api/mcp", "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	t.Logf("  HTTP unauthenticated /api/mcp:              status=%d body=%s", resp.StatusCode, strings.TrimSpace(string(body)))
}

func formatStats(samples []time.Duration) string {
	sorted := slices.Clone(samples)
	slices.Sort(sorted)
	n := len(sorted)
	minVal := sorted[0]
	medianVal := sorted[n/2]
	if n%2 == 0 {
		medianVal = (sorted[n/2-1] + sorted[n/2]) / 2
	}
	p95Idx := (95*n + 99) / 100
	if p95Idx >= n {
		p95Idx = n - 1
	}
	p95Val := sorted[p95Idx]
	maxVal := sorted[n-1]

	return fmt.Sprintf("min=%v median=%v p95=%v max=%v",
		minVal.Round(time.Microsecond),
		medianVal.Round(time.Microsecond),
		p95Val.Round(time.Microsecond),
		maxVal.Round(time.Microsecond),
	)
}
