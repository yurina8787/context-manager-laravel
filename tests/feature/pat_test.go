package feature_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/authguard"
	"app/models"
	"app/tests"
)

var allScopes = []string{models.ScopeAtlasRead, models.ScopeDocsWrite, models.ScopeSimulationsWrite, models.ScopeFocusWrite}

func issuePAT(t *testing.T, client *laraveltest.Client, user *models.User, name string, scopes []string, projectIDs ...int64) (string, models.PersonalAccessToken) {
	t.Helper()
	issued, err := actions.CreatePAT(client.Context(), user, actions.PATInput{Name: name, Scopes: scopes, ProjectIDs: projectIDs})
	if err != nil {
		t.Fatal(err)
	}

	return issued.Plaintext, issued.Token
}

func plain(raw string, _ models.PersonalAccessToken) string { return raw }

// bearer is a client that only presents a token: no session, no ActingAs.
func bearer(client *laraveltest.Client, token string) *laraveltest.Client {
	return client.NewBrowser().WithToken(token)
}

func TestATokenIsIssuedListedAndRevokedFromSettings(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)

	issued := w.as(&w.editor).PostJSON("/settings/tokens", map[string]any{
		"name": "Claude", "scopes": []string{models.ScopeAtlasRead, models.ScopeDocsWrite, models.ScopeAtlasRead}, "project_ids": []int64{w.project.ID},
	}).AssertCreated().AssertJSONPath("token.name", "Claude").AssertJSONMissing("token.token_hash").JSON[map[string]any]()

	plaintext := issued["plaintext"].(string)
	token := issued["token"].(map[string]any)
	if !strings.HasPrefix(plaintext, "ctxm_"+token["token_prefix"].(string)+"_") || len(plaintext) != len("ctxm_")+8+1+32 {
		t.Fatalf("token %q is not ctxm_<prefix8>_<secret32>", plaintext)
	}
	if scopes := token["scopes"].([]any); len(scopes) != 2 {
		t.Fatalf("duplicate scopes were kept: %v", scopes)
	}

	// Only the SHA-256 hash is stored, never the plaintext, not even in the audit log.
	client.AssertDatabaseHas("personal_access_tokens", db.Values{"name": "Claude", "token_hash": authguard.HashToken(plaintext)})
	if n := count(t, client, "select count(*) from personal_access_tokens where token_hash = ? or token_prefix = ?", plaintext, plaintext); n != 0 {
		t.Fatal("the plaintext token was stored")
	}
	if n := count(t, client, "select count(*) from audit_logs where metadata like ?", "%"+plaintext[len("ctxm_")+9:]+"%"); n != 0 {
		t.Fatal("the plaintext token was written to the audit log")
	}
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "pat.created", "actor_user_id": w.editor.ID})

	listed := w.as(&w.editor).GetJSON("/settings/tokens").AssertOK().AssertJSONCount("tokens", 1)
	if strings.Contains(listed.Body, plaintext) || strings.Contains(listed.Body, "token_hash") {
		t.Fatal("listing tokens exposed a secret")
	}
	w.as(&w.viewer).GetJSON("/settings/tokens").AssertOK().AssertJSONCount("tokens", 0)

	bearer(client, plaintext).GetJSON("/api/v1/projects").AssertOK().AssertJSONCount("projects", 1)

	id := itoa(int64(token["id"].(float64)))
	w.as(&w.viewer).DeleteJSON("/settings/tokens/" + id).AssertNotFound()
	w.as(&w.editor).DeleteJSON("/settings/tokens/" + id).AssertNoContent()
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "pat.revoked", "target_id": id})
	bearer(client, plaintext).GetJSON("/api/v1/projects").AssertUnauthorized()

	// An administrator may revoke anyone's token.
	other, otherPAT := issuePAT(t, client, &w.viewer, "viewer bot", []string{models.ScopeAtlasRead})
	w.as(&w.admin).DeleteJSON("/settings/tokens/" + itoa(otherPAT.ID)).AssertNoContent()
	bearer(client, other).GetJSON("/api/v1/projects").AssertUnauthorized()
}

func TestATokenRequestIsValidated(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	elsewhere, err := actions.CreateProject(client.Context(), &w.outsider, actions.ProjectInput{Name: "Elsewhere"})
	if err != nil {
		t.Fatal(err)
	}
	valid := func(extra map[string]any) map[string]any {
		body := map[string]any{"name": "Agent", "scopes": []string{models.ScopeAtlasRead}}
		for key, value := range extra {
			body[key] = value
		}

		return body
	}

	w.as(&w.editor).PostJSON("/settings/tokens", valid(map[string]any{"name": ""})).AssertUnprocessable()
	w.as(&w.editor).PostJSON("/settings/tokens", valid(map[string]any{"scopes": []string{}})).AssertUnprocessable()
	w.as(&w.editor).PostJSON("/settings/tokens", valid(map[string]any{"scopes": []string{"admin:all"}})).AssertInvalid("scopes")
	w.as(&w.editor).PostJSON("/settings/tokens", valid(map[string]any{"project_ids": []int64{elsewhere.ID}})).AssertInvalid("project_ids")
	w.as(&w.editor).PostJSON("/settings/tokens", valid(map[string]any{"project_ids": []int64{999999}})).AssertInvalid("project_ids")
	w.as(&w.editor).PostJSON("/settings/tokens", valid(map[string]any{"expires_at": client.Now().Add(-time.Minute)})).AssertInvalid("expires_at")
	client.AssertDatabaseEmpty("personal_access_tokens")

	client.NewBrowser().PostJSON("/settings/tokens", valid(nil)).AssertUnauthorized()
}

func TestOnlyALiveTokenOfAnActiveUserAuthenticates(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	ctx := client.Context()

	live, _ := issuePAT(t, client, &w.editor, "live", allScopes)
	bearer(client, live).GetJSON("/api/v1/projects").AssertOK()
	client.AssertDatabaseHas("personal_access_tokens", db.Values{"name": "live"})
	if n := count(t, client, "select count(*) from personal_access_tokens where name = 'live' and last_used_at is not null"); n != 1 {
		t.Fatal("last_used_at was not recorded")
	}

	expiring, err := actions.CreatePAT(ctx, &w.editor, actions.PATInput{Name: "short", Scopes: allScopes, ExpiresAt: new(client.Now().Add(time.Hour))})
	if err != nil {
		t.Fatal(err)
	}
	bearer(client, expiring.Plaintext).GetJSON("/api/v1/projects").AssertOK()
	client.Travel(2 * time.Hour)
	bearer(client, expiring.Plaintext).GetJSON("/api/v1/projects").AssertUnauthorized()

	for _, token := range []string{"", "ctxm_nope", "ctxm_00000000_00000000000000000000000000000000", strings.ToUpper(live), live + "x"} {
		bearer(client, token).GetJSON("/api/v1/projects").AssertUnauthorized()
	}

	// A suspended or pending owner loses access at once, whatever the token says.
	suspended, _ := issuePAT(t, client, &w.viewer, "viewer", allScopes)
	exec(t, client, "update users set status = ?, suspended_at = ? where id = ?", models.StatusSuspended, client.Now(), w.viewer.ID)
	bearer(client, suspended).GetJSON("/api/v1/projects").AssertUnauthorized()

	pending, _ := issuePAT(t, client, &w.owner, "owner", allScopes)
	exec(t, client, "update users set status = ? where id = ?", models.StatusPending, w.owner.ID)
	bearer(client, pending).GetJSON("/api/v1/projects").AssertUnauthorized()
}

func TestATokensRightsAreItsOwnersRoleIntersectedWithItsScopesAndProjects(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	other, err := actions.CreateProject(client.Context(), &w.editor, actions.ProjectInput{Name: "Other"})
	if err != nil {
		t.Fatal(err)
	}
	w.createDoc(t, "checkout-flow", nil)
	doc := func(title string) map[string]any {
		return map[string]any{"title": title, "category": "spec", "status": "active", "evidence": []string{"file:src/checkout.go"}, "body": "# Checkout\n"}
	}

	scoped, _ := issuePAT(t, client, &w.editor, "scoped", allScopes, w.project.ID)
	bearer(client, scoped).GetJSON("/api/v1/projects").AssertOK().AssertJSONCount("projects", 1).AssertJSONPath("projects.0.slug", w.project.Slug)
	bearer(client, scoped).GetJSON("/api/v1/projects/" + other.Slug + "/atlas").AssertNotFound()
	bearer(client, scoped).PutJSON("/api/v1/projects/"+other.Slug+"/documents/spec", doc("Spec")).AssertNotFound()
	bearer(client, scoped).GetJSON("/api/v1/projects/"+w.project.Slug+"/atlas").AssertOK().
		AssertJSONPath("project.slug", w.project.Slug).AssertJSONCount("documents", 1)

	unscoped, _ := issuePAT(t, client, &w.editor, "every project", []string{models.ScopeAtlasRead})
	bearer(client, unscoped).GetJSON("/api/v1/projects").AssertOK().AssertJSONCount("projects", 2)
	bearer(client, unscoped).PutJSON("/api/v1/projects/"+w.project.Slug+"/documents/spec", doc("Spec")).AssertForbidden()
	bearer(client, unscoped).DeleteJSON("/api/v1/projects/" + w.project.Slug + "/documents/checkout-flow").AssertForbidden()

	// The token's scopes never raise its owner's role: a viewer cannot write with docs:write.
	viewer, _ := issuePAT(t, client, &w.viewer, "viewer", allScopes)
	bearer(client, viewer).GetJSON("/api/v1/projects/" + w.project.Slug + "/atlas").AssertOK()
	bearer(client, viewer).PutJSON("/api/v1/projects/"+w.project.Slug+"/documents/spec", doc("Spec")).AssertForbidden()
	outsider, _ := issuePAT(t, client, &w.outsider, "outsider", allScopes)
	bearer(client, outsider).GetJSON("/api/v1/projects/" + w.project.Slug + "/atlas").AssertNotFound()

	bearer(client, scoped).PutJSON("/api/v1/projects/"+w.project.Slug+"/documents/spec", doc("Spec")).AssertCreated().
		AssertJSONPath("document.created_by_name", w.editor.Name+" (via scoped)")

	// Demotion and removal take effect on the next request with the same token.
	members, err := model.Query[models.ProjectMember]().Where("project_id", "=", w.project.ID).Where("user_id", "=", w.editor.ID).Get(client.Context())
	if err != nil || len(members) != 1 {
		t.Fatal(err)
	}
	if err := actions.ChangeProjectMemberRole(client.Context(), &w.owner, &w.project, &members[0], models.ProjectViewer); err != nil {
		t.Fatal(err)
	}
	bearer(client, scoped).PutJSON("/api/v1/projects/"+w.project.Slug+"/documents/spec", doc("Demoted")).AssertForbidden()
	if err := actions.RemoveProjectMember(client.Context(), &w.owner, &w.project, &members[0]); err != nil {
		t.Fatal(err)
	}
	bearer(client, scoped).GetJSON("/api/v1/projects/" + w.project.Slug + "/atlas").AssertNotFound()
	bearer(client, scoped).GetJSON("/api/v1/projects").AssertOK().AssertJSONCount("projects", 0)
}

func TestTheRESTAPIUpsertsPartiallyAndDeletes(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	token, _ := issuePAT(t, client, &w.editor, "ci-bot", allScopes)
	path := "/api/v1/projects/" + w.project.Slug + "/documents/checkout-flow"

	bearer(client, token).PutJSON(path, map[string]any{"title": "Checkout", "category": "spec", "status": "active", "body": "v1"}).AssertInvalid("evidence")
	created := bearer(client, token).PutJSON(path, map[string]any{
		"title": "Checkout", "category": "spec", "status": "active", "evidence": []string{"file:src/checkout.go"}, "body": "v1",
	}).AssertCreated().AssertJSONPath("document.updated_by_name", w.editor.Name+" (via ci-bot)").JSON[map[string]any]()
	seen := created["document"].(map[string]any)["updated_at"].(string)

	client.Travel(time.Minute)
	bearer(client, token).PutJSON(path, map[string]any{"title": "Checkout v2", "evidence": []string{"commit:abc123"}}).AssertOK().
		AssertJSONPath("document.title", "Checkout v2").AssertJSONPath("document.body", "v1").AssertJSONPath("document.category", "spec")
	bearer(client, token).PutJSON(path, map[string]any{"body": "v3", "evidence": []string{"commit:def456"}, "expectedUpdatedAt": seen}).AssertStatus(409)
	client.AssertDatabaseHas("documents", db.Values{"slug": "checkout-flow", "title": "Checkout v2", "body": "v1"})

	bearer(client, token).DeleteJSON(path).AssertNoContent()
	client.AssertDatabaseEmpty("documents")
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "document.deleted", "actor_user_id": w.editor.ID})
}

func TestTheAPIIgnoresSessionCookies(t *testing.T) {
	client := tests.New(t)
	browser, _ := registeredUser(t, client, "ada@example.com")
	browser.GetJSON("/settings/tokens").AssertOK()

	browser.WithHeader("Accept", "application/json, text/event-stream").
		PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"}).AssertUnauthorized()
	browser.GetJSON("/api/v1/projects").AssertUnauthorized()
	browser.PutJSON("/api/v1/projects/any/documents/any", map[string]any{"evidence": []string{"file:x"}}).AssertUnauthorized()
	browser.DeleteJSON("/api/v1/projects/any/documents/any").AssertUnauthorized()
}

func TestAPIRateLimitsAreScopedPerUserNotSharedByIP(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	editorToken, _ := issuePAT(t, client, &w.editor, "editor-bot", allScopes)
	viewerToken, _ := issuePAT(t, client, &w.viewer, "viewer-bot", allScopes)

	// Invalid tokens from the same IP must not exhaust an authenticated user's rate limit.
	for range 125 {
		bearer(client, "ctxm_00000000_00000000000000000000000000000000").GetJSON("/api/v1/projects").AssertUnauthorized()
	}
	bearer(client, editorToken).GetJSON("/api/v1/projects").AssertOK()

	// Exhausting editor's 120/min budget from the same IP must not throttle viewer.
	for range 119 {
		bearer(client, editorToken).GetJSON("/api/v1/projects").AssertOK()
	}
	bearer(client, editorToken).GetJSON("/api/v1/projects").AssertStatus(429)
	bearer(client, viewerToken).GetJSON("/api/v1/projects").AssertOK()
}

func TestRESTAndMCPEnforceSameDocumentBodyLimitAsWeb(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	token, _ := issuePAT(t, client, &w.editor, "writer", allScopes)
	oversized := strings.Repeat("a", actions.MaxDocumentBodyChars+1)

	bearer(client, token).PutJSON("/api/v1/projects/"+w.project.Slug+"/documents/too-big", map[string]any{
		"title": "Too big", "category": "spec", "status": "active", "evidence": []string{"file:big.go"}, "body": oversized,
	}).AssertInvalid("body")

	session := connectMCP(t, client, token)
	mustFail(t, session, "context_upsert_document", upsertArgs(w.project.Slug, "too-big", map[string]any{"body": oversized}), "422")
	mustFail(t, session, "context_present_simulation", map[string]any{
		"project": w.project.Slug, "slug": "too-big-sim", "title": "Too big", "body": oversized,
	}, "422")
	client.AssertDatabaseEmpty("documents")
	client.AssertDatabaseEmpty("ephemeral_simulations")
}

// The evidence cap once lived only in the REST handler, so the web app and MCP accepted any number.
func TestEveryEntryPointEnforcesTheEvidenceLimit(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	token, _ := issuePAT(t, client, &w.editor, "writer", allScopes)
	tooMany := make([]string, actions.MaxEvidenceEntries+1)
	for i := range tooMany {
		tooMany[i] = "file:src/" + strconv.Itoa(i) + ".go"
	}

	w.as(&w.editor).PostJSON(w.base()+"/docs", factBody("web-evidence", map[string]any{"evidence": tooMany})).AssertInvalid("evidence")
	bearer(client, token).PutJSON("/api/v1/projects/"+w.project.Slug+"/documents/rest-evidence", map[string]any{
		"title": "Too much", "category": "spec", "status": "active", "evidence": tooMany,
	}).AssertInvalid("evidence")
	session := connectMCP(t, client, token)
	mustFail(t, session, "context_upsert_document", upsertArgs(w.project.Slug, "mcp-evidence", map[string]any{"evidence": tooMany}), "422")

	client.AssertDatabaseEmpty("documents")
}

// Web and MCP accepted any number of evidence entries before the cap reached them, so stored
// documents may hold more. They stay editable as long as an update does not add entries.
func TestLegacyDocumentsOverTheEvidenceLimitStayEditable(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	token, _ := issuePAT(t, client, &w.editor, "writer", allScopes)
	legacy := make([]string, actions.MaxEvidenceEntries+1)
	for i := range legacy {
		legacy[i] = "file:src/" + strconv.Itoa(i) + ".go"
	}
	docs := map[string]models.Document{}
	for _, slug := range []string{"legacy-rest", "legacy-mcp", "legacy-web"} {
		doc := w.createDoc(t, slug, nil)
		if err := model.Update(client.Context(), &doc, db.Values{"evidence": db.NewJSON(legacy)}); err != nil {
			t.Fatal(err)
		}
		docs[slug] = doc
	}

	bearer(client, token).PutJSON("/api/v1/projects/"+w.project.Slug+"/documents/legacy-rest", map[string]any{"body": "# Updated\n"}).AssertOK()
	mustCall(t, connectMCP(t, client, token), "context_upsert_document", map[string]any{"project": w.project.Slug, "slug": "legacy-mcp", "body": "# Updated\n"})

	web := docs["legacy-web"]
	w.as(&w.editor).PostJSON(w.base()+"/docs", factBody("legacy-web", map[string]any{
		"evidence": append(legacy, "file:src/extra.go"), "expectedUpdatedAt": web.UpdatedAt,
	})).AssertInvalid("evidence")
	w.as(&w.editor).PostJSON(w.base()+"/docs", factBody("legacy-web", map[string]any{
		"evidence": legacy, "expectedUpdatedAt": web.UpdatedAt,
	})).AssertOK()
}
