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

const realCorpusDir = "/home/neko/.t3/userdata/providers/antigravity/ac0a3dfd6dddb20962cecff6ee5fe65e19d3923be20e52c5ab52ff877f7e4c32/antigravity-acp/brain/46de27c5-102a-47b2-81f6-77f868442ba7/scratch/corpus"

func loadRealCorpus(t testing.TB) []atlas.RawDocument {
	t.Helper()
	entries, err := os.ReadDir(realCorpusDir)
	if err != nil {
		t.Fatalf("failed to read corpus dir %s: %v", realCorpusDir, err)
	}
	var docs []atlas.RawDocument
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(realCorpusDir, entry.Name()))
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

	// (a) All 8 files parse cleanly with 0 invalid_document / invalid_filename diagnostics.
	if len(result.Documents) != 8 {
		t.Fatalf("expected 8 parsed documents, got %d", len(result.Documents))
	}
	for _, doc := range result.Documents {
		if doc.Format != atlas.FormatMarkdown {
			t.Errorf("doc %q: expected default format %q, got %q", doc.ID, atlas.FormatMarkdown, doc.Format)
		}
	}

	diagCounts := map[atlas.DiagnosticKind]int{}
	for _, d := range result.Atlas.Diagnostics {
		diagCounts[d.Kind]++
		t.Logf("diagnostic: kind=%s severity=%s doc=%s target=%s msg=%s", d.Kind, d.Severity, d.DocID, d.Target, d.Message)
	}
	if diagCounts[atlas.DiagnosticInvalidDocument] != 0 {
		t.Errorf("expected 0 invalid_document diagnostics, got %d", diagCounts[atlas.DiagnosticInvalidDocument])
	}
	if diagCounts[atlas.DiagnosticInvalidFilename] != 0 {
		t.Errorf("expected 0 invalid_filename diagnostics, got %d", diagCounts[atlas.DiagnosticInvalidFilename])
	}
	if diagCounts[atlas.DiagnosticBrokenRelation] != 0 {
		t.Errorf("expected 0 broken_relation diagnostics, got %d", diagCounts[atlas.DiagnosticBrokenRelation])
	}
	if diagCounts[atlas.DiagnosticBrokenWikiLink] != 0 {
		t.Errorf("expected 0 broken_wiki_link diagnostics, got %d", diagCounts[atlas.DiagnosticBrokenWikiLink])
	}
	if diagCounts[atlas.DiagnosticOrphanDocument] != 0 {
		t.Errorf("expected 0 orphan_document diagnostics, got %d", diagCounts[atlas.DiagnosticOrphanDocument])
	}
	if len(result.Warnings) != 0 {
		t.Errorf("expected 0 warnings, got %d", len(result.Warnings))
	}

	// (b) layers.data has 4 entities, layers.system has 1 entity.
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

	// Verify minimum canvas sizes and zero overlaps on each layer.
	assertCanvasBounds(t, "data", dataLayer.Canvas, dataLayer.Entities)
	assertCanvasBounds(t, "system", systemLayer.Canvas, systemLayer.Entities)
	assertCanvasBounds(t, "combined", result.Atlas.Canvas, result.Atlas.Entities)
	assertNoOverlaps(t, "data", dataLayer.Entities)
	assertNoOverlaps(t, "system", systemLayer.Entities)
	assertNoOverlaps(t, "combined", result.Atlas.Entities)

	// Log exact coordinates and canvas dimensions for spike report.
	t.Logf("layers.data canvas: %.0fx%.0f (entities=%d, intraEdges=%d)",
		dataLayer.Canvas.Width, dataLayer.Canvas.Height, len(dataLayer.Entities), len(dataLayer.Edges))
	for _, e := range dataLayer.Entities {
		t.Logf("  [data]   %-18s kind=%-7s col=%d row=%d x=%-5.0f y=%-5.0f w=%.0f h=%.0f doc=%s",
			e.Name, e.Kind, e.Column, e.Row, e.X, e.Y, e.Width, e.Height, e.DocID)
	}
	t.Logf("layers.system canvas: %.0fx%.0f (entities=%d, intraEdges=%d)",
		systemLayer.Canvas.Width, systemLayer.Canvas.Height, len(systemLayer.Entities), len(systemLayer.Edges))
	for _, e := range systemLayer.Entities {
		t.Logf("  [system] %-18s kind=%-7s col=%d row=%d x=%-5.0f y=%-5.0f w=%.0f h=%.0f doc=%s",
			e.Name, e.Kind, e.Column, e.Row, e.X, e.Y, e.Width, e.Height, e.DocID)
	}

	// (c) Verify cross-layer edges and intra-layer edge isolation.
	var crossEdges []atlas.AtlasEdge
	for _, edge := range result.Atlas.Edges {
		if edge.CrossLayer {
			crossEdges = append(crossEdges, edge)
		}
		t.Logf("  [edge] %s -> %s label=%q card=%q cross=%v broken=%v fromLayer=%s toLayer=%s",
			edge.From, edge.To, edge.Label, edge.Cardinality, edge.CrossLayer, edge.Broken, edge.FromLayer, edge.ToLayer)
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

	// Verify layer edges contain ONLY intra-layer edges.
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

	// Verify backlinks and connectedDocIds are populated for all 8 docs.
	for _, doc := range result.Documents {
		if len(result.Atlas.ConnectedDocIDs[doc.ID]) == 0 {
			t.Errorf("doc %q unexpectedly has 0 connected docs", doc.ID)
		}
		t.Logf("  [doc] %-26s wikiLinks=%d backlinks=%d connected=%d entities=%d",
			doc.ID, len(doc.WikiLinks), len(result.Atlas.BacklinksByDoc[doc.ID]),
			len(result.Atlas.ConnectedDocIDs[doc.ID]), len(doc.Entities))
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

func TestImportBoundaryZeroForbiddenImports(t *testing.T) {
	forbiddenExact := map[string]bool{
		"database/sql": true,
		"net/http":     true,
		"os":           true,
		"app/models":   true,
		"app/handlers": true,
	}
	forbiddenPrefixes := []string{
		"go.laravel.com",
		"app/models/",
		"app/handlers/",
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
				if importPath == prefix || strings.HasPrefix(importPath, prefix+"/") || strings.HasPrefix(importPath, prefix) {
					t.Errorf("%s imports forbidden package %q (prefix %q)", name, importPath, prefix)
				}
			}
		}
	}

	if checkedFiles < 5 {
		t.Fatalf("expected at least 5 non-test Go files in internal/atlas, checked %d", checkedFiles)
	}
	t.Logf("AST import boundary verified across %d non-test Go files: 0 forbidden imports", checkedFiles)
}

func TestExtendedFrontmatterAndDiagnostics(t *testing.T) {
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
summary: "Exercises evidence, author metadata, block tags, and HTML/Markdown rules."
category: spec
status: active
tags:
  - alpha
  - beta
format: markdown
evidence:
  - type: issue
    ref: "#2"
    url: "https://example.com/issues/2"
    summary: "Phase 0 spike"
  - "docs/design-blueprint.md"
createdAt: 2026-12-10T00:00:00Z
updatedAt: 2026-12-10T01:00:00Z
author:
  name: "Alice"
  email: "alice@example.com"
  role: "architect"
---

Valid link to [[html-mockup]] and broken link to [[does-not-exist]].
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
author: "Bob"
---
<!doctype html><html><body><script>const x = [[1, 2]];</script></body></html>
`,
		},
		{
			Filename: "lonely-orphan.md",
			Content: `---
id: lonely-orphan
title: "Orphan Doc"
category: note
status: active
---
This document links to nobody and nobody links to it.
`,
		},
	}

	res := atlas.BuildAtlas(rawDocs)

	if len(res.Documents) != 3 {
		t.Fatalf("expected 3 valid documents, got %d", len(res.Documents))
	}

	// Verify rich-doc extended frontmatter parsing.
	docMap := map[string]atlas.Document{}
	for _, d := range res.Documents {
		docMap[d.ID] = d
	}

	rich := docMap["rich-doc"]
	if rich.Format != atlas.FormatMarkdown {
		t.Errorf("rich-doc format: got %q, want markdown", rich.Format)
	}
	if !reflect.DeepEqual(rich.Tags, []string{"alpha", "beta"}) {
		t.Errorf("rich-doc tags: got %v", rich.Tags)
	}
	if rich.Author == nil || rich.Author.Name != "Alice" || rich.Author.Email != "alice@example.com" || rich.Author.Role != "architect" {
		t.Errorf("rich-doc author mismatch: %+v", rich.Author)
	}
	if len(rich.Evidence) != 2 || rich.Evidence[0].Type != "issue" || rich.Evidence[0].Ref != "#2" || rich.Evidence[1].Ref != "docs/design-blueprint.md" {
		t.Errorf("rich-doc evidence mismatch: %+v", rich.Evidence)
	}

	mockup := docMap["html-mockup"]
	if mockup.Format != atlas.FormatHTML {
		t.Errorf("html-mockup format: got %q, want html", mockup.Format)
	}
	if mockup.Author == nil || mockup.Author.Name != "Bob" {
		t.Errorf("html-mockup author mismatch: %+v", mockup.Author)
	}
	if len(mockup.WikiLinks) != 0 {
		t.Errorf("html-mockup should not parse JS brackets as wiki-links, got %v", mockup.WikiLinks)
	}

	// Verify all 5 diagnostic kinds are present with expected counts.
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
		t.Errorf("expected 1 broken_wiki_link (only does-not-exist), got %d", counts[atlas.DiagnosticBrokenWikiLink])
	}
	if counts[atlas.DiagnosticBrokenRelation] != 2 {
		t.Errorf("expected 2 broken_relation (GhostEntity + MissingTable FK), got %d", counts[atlas.DiagnosticBrokenRelation])
	}
	if counts[atlas.DiagnosticOrphanDocument] != 1 {
		t.Errorf("expected 1 orphan_document (lonely-orphan), got %d", counts[atlas.DiagnosticOrphanDocument])
	}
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
