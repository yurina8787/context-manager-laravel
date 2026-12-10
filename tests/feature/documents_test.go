package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestDocumentsNeedEvidenceAndAFactualCategory(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)

	w.as(&w.editor).PostJSON(w.base()+"/docs", factBody("no-evidence", map[string]any{"evidence": []string{}})).AssertUnprocessable()
	w.as(&w.editor).PostJSON(w.base()+"/docs", factBody("blank-evidence", map[string]any{"evidence": []string{"  ", ""}})).AssertUnprocessable()
	for _, category := range []string{"note", "memo", "Notes", "scratchpad", "private-note"} {
		w.as(&w.editor).PostJSON(w.base()+"/docs", factBody("memo-doc", map[string]any{"category": category})).AssertUnprocessable()
	}
	w.as(&w.editor).PostJSON(w.base()+"/docs", factBody("Bad Slug", nil)).AssertUnprocessable()
	w.as(&w.editor).PostJSON(w.base()+"/docs", factBody("bad-status", map[string]any{"status": "wip"})).AssertUnprocessable()
	w.as(&w.editor).PostJSON(w.base()+"/docs", factBody("bad-format", map[string]any{"format": "pdf"})).AssertUnprocessable()

	client.AssertDatabaseEmpty("documents")
}

func TestMarkdownAndHTMLDocumentsAreSavedAndReturnTheAtlas(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	er := "```er\n" + `[{"name":"Order","kind":"table","fields":[{"name":"id","type":"int","key":"pk"}]},` +
		`{"name":"Checkout","kind":"service","relations":[{"to":"Order","label":"writes","cardinality":"1:N"}]}]` + "\n```\n"

	w.as(&w.editor).PostJSON(w.base()+"/docs", factBody("checkout-model", map[string]any{"body": er})).
		AssertCreated().
		AssertJSONPath("document.format", "markdown").
		AssertJSONCount("atlas.atlas.layers.data.entities", 1).
		AssertJSONCount("atlas.atlas.layers.system.entities", 1).
		AssertJSONPath("atlas.project.slug", w.project.Slug)

	created := w.as(&w.editor).PostJSON(w.base()+"/docs", factBody("checkout-mock", map[string]any{
		"category": "mockup", "format": "html", "body": "<!doctype html><h1>Mock</h1>",
	})).AssertCreated().AssertJSONPath("document.format", "html").JSON[map[string]any]()
	updatedAt := created["document"].(map[string]any)["updated_at"].(string)

	// Updating an existing slug without expectedUpdatedAt is refused to prevent silent clobbering.
	w.as(&w.editor).PostJSON(w.base()+"/docs", factBody("checkout-mock", map[string]any{"category": "mockup", "format": "html", "title": "Silent overwrite"})).
		AssertStatus(409)

	// Passing the current expectedUpdatedAt updates in place.
	w.as(&w.editor).PostJSON(w.base()+"/docs", factBody("checkout-mock", map[string]any{
		"category": "mockup", "format": "html", "title": "Renamed", "expectedUpdatedAt": updatedAt,
	})).AssertOK().AssertJSONPath("document.title", "Renamed")

	client.AssertDatabaseCount("documents", 2)
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "document.created"})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "document.updated"})
	w.as(&w.viewer).GetJSON(w.base()+"/docs").AssertOK().AssertJSONCount("documents", 2).AssertJSONCount("atlas.atlas.layers.data.entities", 1)
	w.as(&w.viewer).GetJSON(w.base()+"/docs/checkout-mock").AssertOK().AssertJSONPath("document.title", "Renamed")
	w.as(&w.viewer).GetJSON(w.base() + "/docs/missing").AssertNotFound()
}

func TestAStaleExpectedUpdatedAtIsAConflict(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	doc := w.createDoc(t, "checkout-flow", nil)
	seen := doc.UpdatedAt.UTC().Format(time.RFC3339Nano)

	client.Travel(time.Minute)
	w.as(&w.owner).PostJSON(w.base()+"/docs", factBody("checkout-flow", map[string]any{"title": "Owner edit", "expectedUpdatedAt": seen})).
		AssertOK().AssertJSONPath("document.title", "Owner edit")

	// The editor still holds the first timestamp.
	w.as(&w.editor).PostJSON(w.base()+"/docs", factBody("checkout-flow", map[string]any{"title": "Late edit", "expectedUpdatedAt": seen})).
		AssertStatus(409)
	client.AssertDatabaseHas("documents", db.Values{"slug": "checkout-flow", "title": "Owner edit"})

	// A document that does not exist yet cannot match an expected timestamp either.
	w.as(&w.editor).PostJSON(w.base()+"/docs", factBody("brand-new", map[string]any{"expectedUpdatedAt": seen})).AssertStatus(409)
	client.AssertDatabaseMissing("documents", db.Values{"slug": "brand-new"})
}

func TestTheServerStampsAuthorsAndTimes(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	client.TravelTo(time.Date(2026, 12, 20, 9, 30, 0, 0, time.UTC))

	w.as(&w.editor).PostJSON(w.base()+"/docs", factBody("checkout-flow", map[string]any{
		"created_by_name": "Mallory", "updated_by_name": "Mallory", "createdBy": "Mallory",
		"created_at": "2001-01-01T00:00:00Z", "updated_at": "2001-01-01T00:00:00Z", "created_by_user_id": w.owner.ID,
	})).AssertCreated()

	doc, err := db.SelectOne[models.Document](client.Context(), "select * from documents where slug = ?", "checkout-flow")
	if err != nil {
		t.Fatal(err)
	}
	if doc.CreatedByName != w.editor.Name || doc.UpdatedByName != w.editor.Name || doc.CreatedByUserID != w.editor.ID || doc.UpdatedByUserID != w.editor.ID {
		t.Fatalf("author was not stamped from the session: %+v", doc)
	}
	if want := stampNow(client); !doc.CreatedAt.UTC().Equal(want) || !doc.UpdatedAt.UTC().Equal(want) {
		t.Fatalf("times = %v / %v, want %v", doc.CreatedAt, doc.UpdatedAt, want)
	}

	// An update keeps the creator and moves only the updater and the time.
	client.Travel(2 * time.Hour)
	w.as(&w.owner).PostJSON(w.base()+"/docs", factBody("checkout-flow", map[string]any{
		"title": "Changed", "created_by_name": "Mallory", "expectedUpdatedAt": doc.UpdatedAt.UTC().Format(time.RFC3339Nano),
	})).AssertOK()
	updated, _ := db.SelectOne[models.Document](client.Context(), "select * from documents where slug = ?", "checkout-flow")
	if updated.CreatedByName != w.editor.Name || updated.CreatedByUserID != w.editor.ID || !updated.CreatedAt.Equal(doc.CreatedAt) {
		t.Fatalf("creation details changed: %+v", updated)
	}
	if updated.UpdatedByName != w.owner.Name || updated.UpdatedByUserID != w.owner.ID || !updated.UpdatedAt.UTC().Equal(stampNow(client)) {
		t.Fatalf("update details wrong: %+v", updated)
	}
}

func TestAgentWritesNameTheTokenThatMadeThem(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	ada := client.Create(factories.User, func(user *models.User) { user.Name = "Ada" })

	if got := actions.FormatActorName(&ada, ""); got != "Ada" {
		t.Fatalf("session name = %q", got)
	}
	if got := actions.FormatActorName(&ada, "T3 Bot"); got != "Ada (via T3 Bot)" {
		t.Fatalf("token name = %q", got)
	}

	if _, err := actions.AddProjectMember(client.Context(), &w.owner, &w.project, actions.MemberInput{Email: ada.Email, Role: models.ProjectEditor}); err != nil {
		t.Fatal(err)
	}
	input := docInput("agent-doc", nil)
	input.ViaPATName = "T3 Bot"
	if _, err := actions.UpsertDocument(client.Context(), &ada, &w.project, input); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("documents", db.Values{"slug": "agent-doc", "created_by_name": "Ada (via T3 Bot)", "updated_by_name": "Ada (via T3 Bot)", "created_by_user_id": ada.ID})
}

func TestDocumentRolesAreEnforced(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	w.createDoc(t, "existing", nil)
	path := w.base() + "/docs"

	// Outsiders cannot even learn the project exists.
	w.as(&w.outsider).GetJSON(path).AssertNotFound()
	w.as(&w.outsider).GetJSON(path + "/existing").AssertNotFound()
	w.as(&w.outsider).PostJSON(path, factBody("sneaky", nil)).AssertNotFound()
	w.as(&w.outsider).DeleteJSON(path + "/existing").AssertNotFound()

	// Viewers read but never write.
	w.as(&w.viewer).GetJSON(path).AssertOK()
	w.as(&w.viewer).GetJSON(path + "/existing").AssertOK()
	w.as(&w.viewer).PostJSON(path, factBody("viewer-doc", nil)).AssertForbidden()
	w.as(&w.viewer).DeleteJSON(path + "/existing").AssertForbidden()
	client.AssertDatabaseHas("documents", db.Values{"slug": "existing"})

	for name, user := range map[string]*models.User{"editor": &w.editor, "owner": &w.owner, "admin": &w.admin} {
		slug := name + "-doc"
		w.as(user).PostJSON(path, factBody(slug, nil)).AssertCreated()
		w.as(user).DeleteJSON(path + "/" + slug).AssertNoContent()
		client.AssertDatabaseMissing("documents", db.Values{"slug": slug})
	}
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "document.deleted"})
}

func TestADocumentOfAnotherProjectIsNotReachable(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	other := newWorkspace(t, client)
	w.createDoc(t, "private-spec", nil)

	other.as(&other.owner).GetJSON(other.base() + "/docs/private-spec").AssertNotFound()
	other.as(&other.owner).GetJSON(w.base() + "/docs/private-spec").AssertNotFound()
}

func TestRawHTMLIsServedInATightSandbox(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	w.createDoc(t, "markdown-doc", nil)
	w.createDoc(t, "mock-screen", map[string]any{"category": "mockup", "format": "html", "body": "<h1>Mock</h1><script>1</script>"})

	w.as(&w.outsider).Get(w.base() + "/docs/mock-screen/raw-html").AssertNotFound()
	w.as(&w.viewer).Get(w.base() + "/docs/markdown-doc/raw-html").AssertNotFound()
	w.as(&w.viewer).Get(w.base() + "/docs/missing/raw-html").AssertNotFound()

	res := w.as(&w.viewer).Get(w.base() + "/docs/mock-screen/raw-html").AssertOK().AssertSee("<h1>Mock</h1>")
	wantPolicy := "sandbox allow-scripts; default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:; font-src data:; connect-src 'none'; form-action 'none'; base-uri 'none'; frame-ancestors 'self'"
	if got := res.Header.Values("Content-Security-Policy"); len(got) != 1 || got[0] != wantPolicy {
		t.Fatalf("Content-Security-Policy = %q, want exactly %q", got, wantPolicy)
	}
	for header, want := range map[string]string{
		"Content-Type":           "text/html; charset=utf-8",
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
		"Cache-Control":          "no-store",
	} {
		if got := res.Header.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}

	// Other pages keep the shared frame policy.
	res = w.as(&w.viewer).Get("/projects")
	if got := res.Header.Values("Content-Security-Policy"); len(got) != 1 || !strings.Contains(got[0], "frame-src") {
		t.Fatalf("regular page policy = %q", got)
	}
}
