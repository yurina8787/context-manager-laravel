package atlas_test

import (
	"bytes"
	"encoding/json"
	"go/parser"
	"go/token"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"app/internal/atlas"
)

func loadRealCorpus(t testing.TB) []atlas.RawDocument {
	t.Helper()
	corpusDir := filepath.Join("testdata", "corpus")
	entries, err := os.ReadDir(corpusDir)
	if err != nil {
		t.Fatalf("failed to read corpus dir %s: %v", corpusDir, err)
	}
	var docs []atlas.RawDocument
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(corpusDir, entry.Name()))
		if err != nil {
			t.Fatalf("failed to read corpus file %s: %v", entry.Name(), err)
		}
		docs = append(docs, atlas.RawDocument{
			Filename: entry.Name(),
			Content:  string(data),
		})
	}
	if len(docs) != 8 {
		t.Fatalf("expected 8 real corpus files, got %d", len(docs))
	}
	return docs
}

func TestRealCorpusParsingAndLayers(t *testing.T) {
	rawDocs := loadRealCorpus(t)
	result := atlas.BuildAtlas(rawDocs)

	if len(result.Documents) != 8 {
		t.Fatalf("expected 8 parsed documents, got %d", len(result.Documents))
	}
	for _, doc := range result.Documents {
		if doc.Format != atlas.FormatMarkdown {
			t.Errorf("doc %q: expected default format %q, got %q", doc.ID, atlas.FormatMarkdown, doc.Format)
		}
	}

	if len(result.Atlas.Diagnostics) != 0 {
		for _, d := range result.Atlas.Diagnostics {
			t.Errorf("unexpected diagnostic: %+v", d)
		}
	}
	if len(result.Warnings) != 0 {
		t.Errorf("expected 0 warnings, got %d: %+v", len(result.Warnings), result.Warnings)
	}

	dataLayer := result.Atlas.Layers.Data
	systemLayer := result.Atlas.Layers.System

	if dataLayer.Layer != atlas.LayerData {
		t.Errorf("expected dataLayer.Layer=%q, got %q", atlas.LayerData, dataLayer.Layer)
	}
	if systemLayer.Layer != atlas.LayerSystem {
		t.Errorf("expected systemLayer.Layer=%q, got %q", atlas.LayerSystem, systemLayer.Layer)
	}

	gotDataNames := entityNames(dataLayer.Entities)
	wantDataNames := []string{"AtlasGraph", "ContextDocument", "DocumentFile", "EntityDefinition"}
	if !reflect.DeepEqual(gotDataNames, wantDataNames) {
		t.Fatalf("layers.data entities mismatch: got %v, want %v", gotDataNames, wantDataNames)
	}

	gotSystemNames := entityNames(systemLayer.Entities)
	wantSystemNames := []string{"McpTool"}
	if !reflect.DeepEqual(gotSystemNames, wantSystemNames) {
		t.Fatalf("layers.system entities mismatch: got %v, want %v", gotSystemNames, wantSystemNames)
	}

	assertCanvasBounds(t, "data", dataLayer.Canvas, dataLayer.Entities)
	assertCanvasBounds(t, "system", systemLayer.Canvas, systemLayer.Entities)
	assertCanvasBounds(t, "combined", result.Atlas.Canvas, result.Atlas.Entities)
	assertNoOverlaps(t, "data", dataLayer.Entities)
	assertNoOverlaps(t, "system", systemLayer.Entities)
	assertNoOverlaps(t, "combined", result.Atlas.Entities)

	var crossEdges []atlas.AtlasEdge
	for _, edge := range result.Atlas.Edges {
		if edge.CrossLayer {
			crossEdges = append(crossEdges, edge)
		}
	}
	if len(crossEdges) != 2 {
		t.Fatalf("expected exactly 2 cross-layer edges, got %d: %+v", len(crossEdges), crossEdges)
	}
	wantCross := map[string]struct {
		label       string
		cardinality string
	}{
		"McpTool->AtlasGraph":      {label: "queries", cardinality: "1:1"},
		"McpTool->ContextDocument": {label: "manages", cardinality: "1:N"},
	}
	for _, e := range crossEdges {
		key := e.From + "->" + e.To
		want, ok := wantCross[key]
		if !ok {
			t.Errorf("unexpected cross-layer edge %q", key)
			continue
		}
		if e.Broken {
			t.Errorf("cross-layer edge %q must have Broken == false", key)
		}
		if !e.CrossLayer {
			t.Errorf("cross-layer edge %q must have CrossLayer == true", key)
		}
		if e.FromLayer != atlas.LayerSystem || e.ToLayer != atlas.LayerData {
			t.Errorf("cross-layer edge %q: got layers %q->%q, want system->data", key, e.FromLayer, e.ToLayer)
		}
		if e.Label != want.label || e.Cardinality != want.cardinality {
			t.Errorf("cross-layer edge %q: got (%q, %q), want (%q, %q)", key, e.Label, e.Cardinality, want.label, want.cardinality)
		}
		delete(wantCross, key)
	}
	if len(wantCross) != 0 {
		t.Errorf("missing expected cross-layer edges: %v", wantCross)
	}

	for _, e := range dataLayer.Edges {
		if e.CrossLayer || e.Broken || e.FromLayer != atlas.LayerData || e.ToLayer != atlas.LayerData {
			t.Errorf("layers.data.edges contains non-intra-data edge: %+v", e)
		}
	}
	for _, e := range systemLayer.Edges {
		if e.CrossLayer || e.Broken || e.FromLayer != atlas.LayerSystem || e.ToLayer != atlas.LayerSystem {
			t.Errorf("layers.system.edges contains non-intra-system edge: %+v", e)
		}
	}

	// Verify FK synthesis (DocumentFile.doc_id -> ContextDocument) without duplicating explicit relations.
	foundImplicitFK := false
	for _, e := range dataLayer.Edges {
		if e.From == "DocumentFile" && e.To == "ContextDocument" && e.Label == "doc_id" {
			foundImplicitFK = true
		}
	}
	if !foundImplicitFK {
		t.Errorf("expected synthesized FK edge DocumentFile -> ContextDocument (doc_id) in layers.data.edges")
	}

	// Verify backlinks and connectedDocIds are populated for all 8 docs.
	for _, doc := range result.Documents {
		if len(result.Atlas.ConnectedDocIDs[doc.ID]) == 0 {
			t.Errorf("doc %q unexpectedly has 0 connected docs", doc.ID)
		}
	}
}

func TestBuildAtlasFromDocumentsMatchesBuildAtlas(t *testing.T) {
	rawDocs := loadRealCorpus(t)
	fromRaw := atlas.BuildAtlas(rawDocs)

	// Simulate DB-backed Document rows (without pre-populated WikiLinks or Entities).
	dbDocs := make([]atlas.Document, len(fromRaw.Documents))
	for i, d := range fromRaw.Documents {
		dbDocs[i] = atlas.Document{
			Filename:      d.Filename,
			ID:            d.ID,
			Title:         d.Title,
			Summary:       d.Summary,
			Category:      d.Category,
			Status:        d.Status,
			Format:        d.Format,
			Tags:          d.Tags,
			Evidence:      d.Evidence,
			CreatedByName: d.CreatedByName,
			UpdatedByName: d.UpdatedByName,
			CreatedAt:     d.CreatedAt,
			UpdatedAt:     d.UpdatedAt,
			Body:          d.Body,
		}
	}

	fromDB := atlas.BuildAtlasFromDocuments(dbDocs)

	rawJSON, err := json.Marshal(fromRaw)
	if err != nil {
		t.Fatalf("marshal fromRaw: %v", err)
	}
	dbJSON, err := json.Marshal(fromDB)
	if err != nil {
		t.Fatalf("marshal fromDB: %v", err)
	}
	if !bytes.Equal(rawJSON, dbJSON) {
		t.Fatalf("BuildAtlasFromDocuments diverged from BuildAtlas on real corpus")
	}

	// Verify Snapshot helper matches Section 5.1 required top-level contract keys.
	snap := fromDB.Snapshot(atlas.ProjectSummary{
		ID:          1,
		Slug:        "context-atlas",
		Name:        "Context Atlas",
		AccentColor: "#2563eb",
	}, "2026-12-10T12:00:00Z")

	snapBytes, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	var generic map[string]any
	if err := json.Unmarshal(snapBytes, &generic); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	for _, key := range []string{"project", "documents", "atlas", "warnings", "generatedAt"} {
		if _, ok := generic[key]; !ok {
			t.Errorf("ContextAtlasSnapshot JSON missing required Section 5.1 key %q", key)
		}
	}
}

func TestBuildAtlasDeterminismAcross20Permutations(t *testing.T) {
	baseDocs := loadRealCorpus(t)
	baseline := atlas.BuildAtlas(baseDocs)
	baselineJSON, err := json.Marshal(baseline)
	if err != nil {
		t.Fatalf("marshal baseline: %v", err)
	}

	rng := rand.New(rand.NewSource(20261210))
	for i := 0; i < 20; i++ {
		perm := make([]atlas.RawDocument, len(baseDocs))
		copy(perm, baseDocs)
		if i == 0 {
			slices.Reverse(perm)
		} else {
			rng.Shuffle(len(perm), func(a, b int) {
				perm[a], perm[b] = perm[b], perm[a]
			})
		}

		got := atlas.BuildAtlas(perm)
		gotJSON, err := json.Marshal(got)
		if err != nil {
			t.Fatalf("permutation %d: marshal error: %v", i, err)
		}
		if !bytes.Equal(baselineJSON, gotJSON) {
			t.Fatalf("permutation %d produced different JSON output from baseline", i)
		}
	}

	// Also verify 20 permutations for BuildAtlasFromDocuments.
	dbBaseline := atlas.BuildAtlasFromDocuments(baseline.Documents)
	dbBaselineJSON, _ := json.Marshal(dbBaseline)
	for i := 0; i < 20; i++ {
		permDocs := make([]atlas.Document, len(baseline.Documents))
		copy(permDocs, baseline.Documents)
		if i == 0 {
			slices.Reverse(permDocs)
		} else {
			rng.Shuffle(len(permDocs), func(a, b int) {
				permDocs[a], permDocs[b] = permDocs[b], permDocs[a]
			})
		}
		got := atlas.BuildAtlasFromDocuments(permDocs)
		gotJSON, _ := json.Marshal(got)
		if !bytes.Equal(dbBaselineJSON, gotJSON) {
			t.Fatalf("BuildAtlasFromDocuments permutation %d diverged from baseline", i)
		}
	}
}

func TestLayerIsolationZeroImpactOnDataLayer(t *testing.T) {
	baseDocs := loadRealCorpus(t)
	baseline := atlas.BuildAtlas(baseDocs)
	baselineDataJSON, err := json.Marshal(baseline.Atlas.Layers.Data)
	if err != nil {
		t.Fatalf("marshal baseline data layer: %v", err)
	}

	// Case 1: Remove McpTool by removing cli-and-mcp-reference.md.
	withoutMcp := make([]atlas.RawDocument, 0, len(baseDocs))
	for _, d := range baseDocs {
		if d.Filename == "cli-and-mcp-reference.md" {
			continue
		}
		withoutMcp = append(withoutMcp, d)
	}
	resWithoutMcp := atlas.BuildAtlas(withoutMcp)
	if len(resWithoutMcp.Atlas.Layers.System.Entities) != 0 {
		t.Fatalf("expected 0 system entities after removing McpTool, got %d", len(resWithoutMcp.Atlas.Layers.System.Entities))
	}
	gotWithoutMcpJSON, err := json.Marshal(resWithoutMcp.Atlas.Layers.Data)
	if err != nil {
		t.Fatalf("marshal withoutMcp data layer: %v", err)
	}
	if !bytes.Equal(baselineDataJSON, gotWithoutMcpJSON) {
		t.Fatalf("removing McpTool altered layers.data!\nwant: %s\ngot:  %s", baselineDataJSON, gotWithoutMcpJSON)
	}

	// Case 2: Add 5 synthetic service/stream entities with cross-layer edges to data entities.
	syntheticDoc := atlas.RawDocument{
		Filename: "synthetic-system-services.md",
		Content: `---
id: synthetic-system-services
title: "Synthetic System Services & Streams"
summary: "Tests layer isolation with 5 synthetic system entities and cross-layer edges."
category: architecture
status: active
tags: ["synthetic", "system"]
---

See [[architecture]] and [[atlas-graph-spec]].

` + "```er" + `
[
  {
    "name": "SyncWorker",
    "kind": "service",
    "fields": [{ "name": "job_id", "type": "uuid", "key": "pk" }],
    "relations": [
      { "to": "DocumentFile", "label": "syncs", "cardinality": "1:N" },
      { "to": "ContextDocument", "label": "updates", "cardinality": "1:N" }
    ]
  },
  {
    "name": "ChangeStream",
    "kind": "stream",
    "fields": [{ "name": "event_id", "type": "bigint", "key": "pk" }],
    "relations": [
      { "to": "AtlasGraph", "label": "invalidates", "cardinality": "1:1" },
      { "to": "SyncWorker", "label": "emitted_by", "cardinality": "N:1" }
    ]
  },
  {
    "name": "SearchIndexer",
    "kind": "service",
    "fields": [{ "name": "index_name", "type": "varchar(64)", "key": "pk" }],
    "relations": [
      { "to": "ContextDocument", "label": "indexes", "cardinality": "1:N" },
      { "to": "EntityDefinition", "label": "indexes", "cardinality": "1:N" },
      { "to": "ChangeStream", "label": "subscribes", "cardinality": "N:1" }
    ]
  },
  {
    "name": "AuditStream",
    "kind": "stream",
    "fields": [{ "name": "seq", "type": "bigint", "key": "pk" }],
    "relations": [
      { "to": "McpTool", "label": "records", "cardinality": "1:N" }
    ]
  },
  {
    "name": "HtmlSandboxService",
    "kind": "service",
    "fields": [{ "name": "csp_policy", "type": "text", "key": "none" }],
    "relations": [
      { "to": "ContextDocument", "label": "renders", "cardinality": "1:N" },
      { "to": "AuditStream", "label": "logs_to", "cardinality": "1:N" }
    ]
  }
]
` + "```" + `
`,
	}

	withExtraSystem := append(slices.Clone(baseDocs), syntheticDoc)
	resWithExtra := atlas.BuildAtlas(withExtraSystem)

	if len(resWithExtra.Atlas.Layers.System.Entities) != 6 {
		t.Fatalf("expected 6 system entities (McpTool + 5 synthetic), got %d", len(resWithExtra.Atlas.Layers.System.Entities))
	}
	for _, d := range resWithExtra.Atlas.Diagnostics {
		if d.Kind == atlas.DiagnosticBrokenRelation {
			t.Errorf("unexpected broken_relation diagnostic with synthetic cross-layer edges: %+v", d)
		}
	}

	gotWithExtraJSON, err := json.Marshal(resWithExtra.Atlas.Layers.Data)
	if err != nil {
		t.Fatalf("marshal withExtra data layer: %v", err)
	}
	if !bytes.Equal(baselineDataJSON, gotWithExtraJSON) {
		t.Fatalf("adding 5 synthetic system entities altered layers.data!\nwant: %s\ngot:  %s", baselineDataJSON, gotWithExtraJSON)
	}
	assertNoOverlaps(t, "system-with-extra", resWithExtra.Atlas.Layers.System.Entities)
}

func TestERAndWikiLinksEdgeCasesAndDiagnostics(t *testing.T) {
	// Verify literal ```er inside JSON string does not close fence prematurely.
	bodyWithLiteralFence := "```er\n" + `{
  "name": "DocParser",
  "kind": "service",
  "summary": "Extracts ` + "```er" + ` blocks safely",
  "fields": [{ "name": "id", "type": "uuid", "key": "pk" }]
}` + "\n```\n"
	ents, diags := atlas.ExtractERBlocks(bodyWithLiteralFence, "parser-doc")
	if len(diags) != 0 {
		t.Fatalf("unexpected ER diagnostics: %+v", diags)
	}
	if len(ents) != 1 || ents[0].Name != "DocParser" || !strings.Contains(ents[0].Summary, "```er") {
		t.Fatalf("failed to preserve literal fence inside ER JSON string: %+v", ents)
	}

	// Verify wiki-link extraction: skips fenced code + inline backticks, handles aliases & anchors.
	md := "See [[alpha|Alpha Doc]], [[beta#overview]], [[gamma#sec|Gamma]], and local [[#local-only]].\n" +
		"Ignore `[[inline-single]]` and `` `[[inline-double]]` ``.\n" +
		"```markdown\n[[inside-fence]]\n```\n"
	gotLinks := atlas.ExtractWikiLinks(md)
	wantLinks := []string{"alpha", "beta", "gamma"}
	if !reflect.DeepEqual(gotLinks, wantLinks) {
		t.Fatalf("ExtractWikiLinks mismatch: got %v, want %v", gotLinks, wantLinks)
	}

	// Verify all 5 diagnostic kinds and HTML ignoring JS brackets.
	rawDocs := []atlas.RawDocument{
		{
			Filename: "Bad_FileName.md",
			Content:  "---\nid: bad\ntitle: Bad\ncategory: spec\nstatus: active\n---\n",
		},
		{
			Filename: "broken-frontmatter.md",
			Content:  "no frontmatter here",
		},
		{
			Filename: "id-mismatch.md",
			Content:  "---\nid: different-id\ntitle: Mismatch\ncategory: spec\nstatus: active\n---\nBody",
		},
		{
			Filename: "rich-doc.md",
			Content: `---
id: rich-doc
title: "Rich Document"
category: spec
status: active
tags:
  - alpha
  - beta
evidence:
  - "docs/design-blueprint.md"
  - type: issue
    ref: "#4"
createdBy: "Alice"
updatedBy: "Alice (via mcp)"
createdAt: 2026-12-10T00:00:00Z
updatedAt: 2026-12-10T01:00:00Z
---

Valid link to [[html-mockup|Mockup]] and broken link to [[does-not-exist]].
Inline code ` + "`[[ignored-link]]`" + ` must be ignored.

` + "```er" + `
{
  "name": "OrderService",
  "kind": "service",
  "fields": [
    { "name": "order_id", "type": "uuid", "key": "fk", "references": "MissingTable.id" }
  ],
  "relations": [
    { "to": "GhostEntity", "label": "calls", "cardinality": "1:1" }
  ]
}
` + "```" + `
`,
		},
		{
			Filename: "html-mockup.md",
			Content: `---
id: html-mockup
title: "HTML Mockup"
category: guide
status: draft
format: html
createdBy: "Bob"
---
<!doctype html><html><body><script>const x = [[1, 2]];</script></body></html>
`,
		},
		{
			Filename: "lonely-orphan.md",
			Content: `---
id: lonely-orphan
title: "Orphan Doc"
category: spec
status: deprecated
---
This document links to nobody and nobody links to it.
`,
		},
	}

	res := atlas.BuildAtlas(rawDocs)
	if len(res.Documents) != 3 {
		t.Fatalf("expected 3 valid documents, got %d", len(res.Documents))
	}

	counts := map[atlas.DiagnosticKind]int{}
	for _, d := range res.Atlas.Diagnostics {
		counts[d.Kind]++
	}
	if counts[atlas.DiagnosticInvalidFilename] != 1 {
		t.Errorf("expected 1 invalid_filename, got %d", counts[atlas.DiagnosticInvalidFilename])
	}
	if counts[atlas.DiagnosticInvalidDocument] != 2 {
		t.Errorf("expected 2 invalid_document, got %d", counts[atlas.DiagnosticInvalidDocument])
	}
	if counts[atlas.DiagnosticBrokenWikiLink] != 1 {
		t.Errorf("expected 1 broken_wiki_link, got %d", counts[atlas.DiagnosticBrokenWikiLink])
	}
	if counts[atlas.DiagnosticBrokenRelation] != 2 {
		t.Errorf("expected 2 broken_relation, got %d", counts[atlas.DiagnosticBrokenRelation])
	}
	if counts[atlas.DiagnosticOrphanDocument] != 1 {
		t.Errorf("expected 1 orphan_document, got %d", counts[atlas.DiagnosticOrphanDocument])
	}
}

func TestImportBoundaryPureStdlibOnly(t *testing.T) {
	forbiddenExact := map[string]bool{
		"database/sql": true,
		"net/http":     true,
		"os":           true,
		"app/models":   true,
		"app/handlers": true,
		"app/actions":  true,
		"app/policies": true,
	}
	forbiddenPrefixes := []string{
		"go.laravel.com",
		"app/models/",
		"app/handlers/",
		"app/actions/",
		"app/policies/",
		"app/",
	}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("failed to read internal/atlas dir: %v", err)
	}

	fset := token.NewFileSet()
	checkedFiles := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		checkedFiles++
		file, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("failed to parse %s: %v", name, err)
		}
		for _, imp := range file.Imports {
			importPath := strings.Trim(imp.Path.Value, `"`)
			if forbiddenExact[importPath] {
				t.Errorf("%s imports forbidden package %q", name, importPath)
			}
			for _, prefix := range forbiddenPrefixes {
				if importPath == prefix || strings.HasPrefix(importPath, prefix) {
					t.Errorf("%s imports forbidden package %q (prefix %q)", name, importPath, prefix)
				}
			}
			// Reject any external third-party module (first path segment contains a dot).
			firstSeg := importPath
			if slash := strings.IndexByte(importPath, '/'); slash != -1 {
				firstSeg = importPath[:slash]
			}
			if strings.Contains(firstSeg, ".") {
				t.Errorf("%s imports non-stdlib external package %q", name, importPath)
			}
		}
	}

	if checkedFiles < 7 {
		t.Fatalf("expected at least 7 non-test Go files in internal/atlas, checked %d", checkedFiles)
	}
	t.Logf("AST import boundary verified across %d non-test Go files: Go stdlib only, 0 forbidden imports", checkedFiles)
}

func BenchmarkBuildAtlasRealCorpus(b *testing.B) {
	rawDocs := loadRealCorpus(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := atlas.BuildAtlas(rawDocs)
		if len(res.Documents) != 8 {
			b.Fatalf("unexpected doc count: %d", len(res.Documents))
		}
	}
}

func entityNames(entities []atlas.PositionedEntity) []string {
	out := make([]string, len(entities))
	for i, e := range entities {
		out[i] = e.Name
	}
	slices.Sort(out)
	return out
}

func assertCanvasBounds(t *testing.T, label string, canvas atlas.CanvasSize, entities []atlas.PositionedEntity) {
	t.Helper()
	if canvas.Width < 680 {
		t.Errorf("%s canvas width %.1f < 680", label, canvas.Width)
	}
	if canvas.Height < 400 {
		t.Errorf("%s canvas height %.1f < 400", label, canvas.Height)
	}
	for _, e := range entities {
		if e.X < 0 || e.Y < 0 {
			t.Errorf("%s entity %q has negative coordinate (%.1f, %.1f)", label, e.Name, e.X, e.Y)
		}
		if e.X+e.Width > canvas.Width {
			t.Errorf("%s entity %q exceeds canvas width: %.1f > %.1f", label, e.Name, e.X+e.Width, canvas.Width)
		}
		if e.Y+e.Height > canvas.Height {
			t.Errorf("%s entity %q exceeds canvas height: %.1f > %.1f", label, e.Name, e.Y+e.Height, canvas.Height)
		}
	}
}

func assertNoOverlaps(t *testing.T, label string, entities []atlas.PositionedEntity) {
	t.Helper()
	for i := 0; i < len(entities); i++ {
		a := entities[i]
		for j := i + 1; j < len(entities); j++ {
			b := entities[j]
			overlapX := a.X < b.X+b.Width && b.X < a.X+a.Width
			overlapY := a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
			if overlapX && overlapY {
				t.Errorf("%s overlap between %q (%.0f,%.0f %.0fx%.0f) and %q (%.0f,%.0f %.0fx%.0f)",
					label, a.Name, a.X, a.Y, a.Width, a.Height, b.Name, b.X, b.Y, b.Width, b.Height)
			}
		}
	}
}
