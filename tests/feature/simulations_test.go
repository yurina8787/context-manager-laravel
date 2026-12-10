package feature_test

import (
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/actions"
	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/tests"
)

func simBody(slug string, extra map[string]any) map[string]any {
	body := map[string]any{"slug": slug, "title": "Proposal", "summary": "What if", "format": "markdown", "body": "```er\n" +
		`[{"name":"Ghost","kind":"table","fields":[{"name":"id","type":"int","key":"pk"}]}]` + "\n```\n"}
	for key, value := range extra {
		body[key] = value
	}

	return body
}

func (w workspace) simulate(t *testing.T, slug string) models.Simulation {
	t.Helper()
	sim, err := actions.CreateSimulation(w.client.Context(), &w.editor, &w.project, actions.SimulationInput{
		Slug: slug, Title: "Proposal", Format: "markdown", Body: "A tentative idea.",
	})
	if err != nil {
		t.Fatal(err)
	}

	return sim
}

func TestSimulationsStayOutOfTheFormalRecord(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	path := w.base() + "/simulations"

	w.as(&w.editor).PostJSON(path, simBody("er-idea", nil)).AssertCreated().AssertJSONPath("simulation.format", "markdown")
	w.as(&w.editor).PostJSON(path, simBody("html-idea", map[string]any{"format": "html", "body": "<h1>Idea</h1>"})).AssertCreated().AssertJSONPath("simulation.format", "html")
	w.as(&w.editor).PostJSON(path, simBody("bad-format", map[string]any{"format": "pdf"})).AssertUnprocessable()
	w.as(&w.editor).PostJSON(path, simBody("Bad Slug", nil)).AssertUnprocessable()
	w.as(&w.editor).PostJSON(path, simBody("no-body", map[string]any{"body": "  "})).AssertUnprocessable()

	client.AssertDatabaseCount("ephemeral_simulations", 2)
	client.AssertDatabaseEmpty("documents")
	w.as(&w.viewer).GetJSON(w.base()+"/docs").AssertOK().AssertJSONCount("documents", 0).AssertJSONCount("atlas.atlas.layers.data.entities", 0)
	snapshot, err := actions.BuildProjectAtlas(client.Context(), &w.owner, &w.project)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Atlas.Layers.Data.Entities) != 0 || len(snapshot.Documents) != 0 {
		t.Fatalf("a simulation leaked into the atlas: %+v", snapshot.Atlas.Layers.Data.Entities)
	}
	w.as(&w.viewer).GetJSON(path).AssertOK().AssertJSONCount("simulations", 2)
}

func TestSimulationsAreStampedAndExpireInADay(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	client.TravelTo(time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC))

	w.as(&w.editor).PostJSON(w.base()+"/simulations", simBody("idea", map[string]any{"created_by_name": "Mallory", "expires_at": "2099-01-01T00:00:00Z"})).AssertCreated()

	sim, _ := db.SelectOne[models.Simulation](client.Context(), "select * from ephemeral_simulations where slug = ?", "idea")
	if sim.CreatedByName != w.editor.Name || sim.UpdatedByUserID != w.editor.ID || !sim.CreatedAt.UTC().Equal(stampNow(client)) {
		t.Fatalf("not stamped by the server: %+v", sim)
	}
	if want := stampNow(client).Add(24 * time.Hour); !sim.ExpiresAt.UTC().Equal(want) {
		t.Fatalf("expires_at = %v, want %v", sim.ExpiresAt, want)
	}
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "simulation.created"})
}

func TestPromotingASimulationNeedsEvidenceAndMakesAFormalDocument(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	sim := w.simulate(t, "idea")
	path := w.base() + "/simulations/" + strconv.FormatInt(sim.ID, 10) + "/promote"
	decision := map[string]any{"slug": "checkout-decision", "category": "decision", "status": "active", "evidence": []string{"issue:#4"}}

	w.as(&w.editor).PostJSON(path, map[string]any{"slug": "checkout-decision", "category": "decision", "status": "active"}).AssertUnprocessable()
	w.as(&w.editor).PostJSON(path, map[string]any{"slug": "checkout-decision", "category": "note", "status": "active", "evidence": []string{"issue:#4"}}).AssertUnprocessable()
	w.as(&w.editor).PostJSON(path, map[string]any{"slug": "Bad Slug", "category": "decision", "status": "active", "evidence": []string{"issue:#4"}}).AssertUnprocessable()
	client.AssertDatabaseEmpty("documents")

	client.Travel(time.Minute)
	w.as(&w.editor).PostJSON(path, decision).AssertCreated().AssertJSONPath("document.slug", "checkout-decision")

	doc, err := db.SelectOne[models.Document](client.Context(), "select * from documents where slug = ?", "checkout-decision")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Title != sim.Title || doc.CreatedByUserID != w.editor.ID || doc.Format != "markdown" {
		t.Fatalf("promoted document = %+v", doc)
	}
	client.AssertDatabaseHas("ephemeral_simulations", db.Values{"id": sim.ID, "promoted_document_id": doc.ID})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "simulation.promoted", "target_id": strconv.FormatInt(sim.ID, 10)})

	// Promoting twice is a conflict, and the promoted proposal leaves the active list even if
	// the promoted formal document is later deleted.
	w.as(&w.editor).PostJSON(path, map[string]any{"slug": "second-copy", "category": "decision", "status": "active", "evidence": []string{"issue:#4"}}).AssertStatus(409)
	client.AssertDatabaseCount("documents", 1)
	w.as(&w.viewer).GetJSON(w.base()+"/simulations").AssertOK().AssertJSONCount("simulations", 0)

	w.as(&w.editor).DeleteJSON(w.base() + "/docs/checkout-decision").AssertNoContent()
	w.as(&w.viewer).GetJSON(w.base()+"/simulations").AssertOK().AssertJSONCount("simulations", 0)
	w.as(&w.editor).PostJSON(path, map[string]any{"slug": "resurrected", "category": "decision", "status": "active", "evidence": []string{"issue:#4"}}).AssertStatus(409)
}

func TestPromotingOntoAnExistingSlugRequiresExpectedUpdatedAt(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	existing := w.createDoc(t, "checkout-decision", map[string]any{"title": "Original"})
	sim := w.simulate(t, "idea")
	path := w.base() + "/simulations/" + strconv.FormatInt(sim.ID, 10) + "/promote"

	// Promoting without expectedUpdatedAt must not silently clobber an existing formal document.
	w.as(&w.editor).PostJSON(path, map[string]any{
		"slug": "checkout-decision", "category": "decision", "status": "active", "evidence": []string{"issue:#4"},
	}).AssertStatus(409)
	client.AssertDatabaseHas("documents", db.Values{"slug": "checkout-decision", "title": "Original"})

	// Passing the current expectedUpdatedAt allows an intentional replacement.
	w.as(&w.editor).PostJSON(path, map[string]any{
		"slug": "checkout-decision", "category": "decision", "status": "active", "evidence": []string{"issue:#4"},
		"expectedUpdatedAt": existing.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}).AssertCreated().AssertJSONPath("document.title", sim.Title)
}

func TestSimulationRawHTMLIsServedInATightSandbox(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	mdSim := w.simulate(t, "md-idea")
	htmlSim, err := actions.CreateSimulation(client.Context(), &w.editor, &w.project, actions.SimulationInput{
		Slug: "html-idea", Title: "HTML Proposal", Format: "html", Body: "<h1>Sim Mock</h1>",
	})
	if err != nil {
		t.Fatal(err)
	}

	htmlPath := w.base() + "/simulations/" + strconv.FormatInt(htmlSim.ID, 10) + "/raw-html"
	mdPath := w.base() + "/simulations/" + strconv.FormatInt(mdSim.ID, 10) + "/raw-html"
	w.as(&w.outsider).Get(htmlPath).AssertNotFound()
	w.as(&w.viewer).Get(mdPath).AssertNotFound()

	res := w.as(&w.viewer).Get(htmlPath).AssertOK().AssertSee("<h1>Sim Mock</h1>")
	wantPolicy := "sandbox allow-scripts; default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:; font-src data:; connect-src 'none'; form-action 'none'; base-uri 'none'; frame-ancestors 'self'"
	if got := res.Header.Values("Content-Security-Policy"); len(got) != 1 || got[0] != wantPolicy {
		t.Fatalf("Content-Security-Policy = %q, want exactly %q", got, wantPolicy)
	}
}

func TestAnExpiredSimulationCannotBePromoted(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	sim := w.simulate(t, "stale-idea")

	client.Travel(25 * time.Hour)
	path := w.base() + "/simulations/" + strconv.FormatInt(sim.ID, 10)
	w.as(&w.editor).PostJSON(path+"/promote", map[string]any{"slug": "late", "category": "decision", "status": "active", "evidence": []string{"issue:#4"}}).AssertStatus(409)
	w.as(&w.viewer).GetJSON(path).AssertNotFound()
	w.as(&w.viewer).GetJSON(w.base()+"/simulations").AssertOK().AssertJSONCount("simulations", 0)
	client.AssertDatabaseEmpty("documents")
}

func TestSimulationRolesAreEnforced(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	sim := w.simulate(t, "idea")
	id := strconv.FormatInt(sim.ID, 10)
	path := w.base() + "/simulations"
	promote := map[string]any{"slug": "from-idea", "category": "decision", "status": "active", "evidence": []string{"issue:#4"}}

	w.as(&w.outsider).GetJSON(path).AssertNotFound()
	w.as(&w.outsider).GetJSON(path + "/" + id).AssertNotFound()
	w.as(&w.outsider).PostJSON(path, simBody("x", nil)).AssertNotFound()
	w.as(&w.outsider).PostJSON(path+"/"+id+"/promote", promote).AssertNotFound()

	w.as(&w.viewer).GetJSON(path).AssertOK()
	w.as(&w.viewer).GetJSON(path + "/" + id).AssertOK()
	w.as(&w.viewer).PostJSON(path, simBody("viewer-idea", nil)).AssertForbidden()
	w.as(&w.viewer).PostJSON(path+"/"+id+"/promote", promote).AssertForbidden()
	w.as(&w.viewer).DeleteJSON(path + "/" + id).AssertForbidden()
	client.AssertDatabaseEmpty("documents")

	w.as(&w.owner).PostJSON(path+"/"+id+"/promote", promote).AssertCreated()
	other := w.simulate(t, "other-idea")
	w.as(&w.editor).DeleteJSON(path + "/" + strconv.FormatInt(other.ID, 10)).AssertNoContent()
	client.AssertDatabaseMissing("ephemeral_simulations", db.Values{"id": other.ID})
}

func TestASimulationOfAnotherProjectIsNotReachable(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	other := newWorkspace(t, client)
	sim := w.simulate(t, "idea")

	other.as(&other.owner).GetJSON(other.base() + "/simulations/" + strconv.FormatInt(sim.ID, 10)).AssertNotFound()
	other.as(&other.owner).PostJSON(other.base()+"/simulations/"+strconv.FormatInt(sim.ID, 10)+"/promote",
		map[string]any{"slug": "stolen", "category": "decision", "status": "active", "evidence": []string{"x"}}).AssertNotFound()
}

func TestTheHourlyJobPrunesOnlyExpiredSimulations(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	old := w.simulate(t, "old-idea")
	client.Travel(20 * time.Hour)
	fresh := w.simulate(t, "fresh-idea")

	client.Attempt(jobs.PruneSimulations{}).AssertSucceeded()
	client.AssertDatabaseCount("ephemeral_simulations", 2)

	client.Travel(5 * time.Hour) // the old one is now 25 hours old, the fresh one 5
	client.Attempt(jobs.PruneSimulations{}).AssertSucceeded()
	client.AssertDatabaseMissing("ephemeral_simulations", db.Values{"id": old.ID})
	client.AssertDatabaseHas("ephemeral_simulations", db.Values{"id": fresh.ID})

	removed, err := actions.PruneExpiredSimulations(client.Context())
	if err != nil || removed != 0 {
		t.Fatalf("second prune = %d, %v", removed, err)
	}
}

func TestPruningLeavesFormalDocumentsAlone(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	sim := w.simulate(t, "idea")
	if _, err := actions.PromoteSimulation(client.Context(), &w.editor, &w.project, &sim, actions.PromoteInput{
		Slug: "kept", Category: "decision", Status: "active", Evidence: []string{"issue:#4"},
	}); err != nil {
		t.Fatal(err)
	}

	client.Travel(48 * time.Hour)
	client.Attempt(jobs.PruneSimulations{}).AssertSucceeded()
	client.AssertDatabaseEmpty("ephemeral_simulations")
	client.AssertDatabaseHas("documents", db.Values{"slug": "kept"})
}

func TestSimulationFactoriesAreUsable(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	sim := client.Create(factories.Simulation, func(s *models.Simulation) {
		s.ProjectID = w.project.ID
		s.CreatedByUserID, s.CreatedByName = w.editor.ID, w.editor.Name
		s.UpdatedByUserID, s.UpdatedByName = w.editor.ID, w.editor.Name
		s.ExpiresAt = client.Now().Add(time.Hour)
	})
	w.as(&w.viewer).GetJSON(w.base() + "/simulations/" + strconv.FormatInt(sim.ID, 10)).AssertOK()
}
