package atlas_test

import (
	"reflect"
	"strings"
	"testing"

	"app/internal/atlas"
)

func TestSerializeDocumentAndParseFrontmatterRoundTripMarkdown(t *testing.T) {
	orig := atlas.Document{
		ID:            "fact-spec-roundtrip",
		Title:         `仕様: "Quote" & #Hash [Brackets] — 日本語タイトル`,
		Summary:       "Line 1: colons & \"quotes\"\nLine 2: preserved safely",
		Category:      "spec",
		Status:        "active",
		Format:        atlas.FormatMarkdown,
		Tags:          []string{"atlas", "true", "key: value", "er#2"},
		Evidence:      []string{"docs/design-blueprint.md", "issue:#4 (Phase 1)", `PR #12: "strict fact mode"`},
		CreatedByName: "Alice",
		UpdatedByName: "Alice (via claude-pat)",
		CreatedAt:     "2026-12-10T09:00:00Z",
		UpdatedAt:     "2026-12-10T10:30:00Z",
		Body:          "# Heading\n\nSee [[architecture]].\n\n---\n\nHorizontal rule inside body.\n",
	}

	serialized1 := atlas.SerializeDocument(orig)
	serialized2 := atlas.SerializeDocument(orig)
	if serialized1 != serialized2 {
		t.Fatalf("SerializeDocument is not deterministic")
	}

	// Verify unified frontmatter field ordering.
	expectedOrder := []string{
		"id:", "title:", "summary:", "category:", "status:", "format:",
		"tags:", "evidence:", "createdBy:", "updatedBy:", "createdAt:", "updatedAt:",
	}
	prevIdx := -1
	for _, key := range expectedOrder {
		idx := strings.Index(serialized1, "\n"+key)
		if idx == -1 {
			t.Fatalf("serialized frontmatter missing key %q:\n%s", key, serialized1)
		}
		if idx <= prevIdx {
			t.Fatalf("frontmatter key %q appeared out of canonical order", key)
		}
		prevIdx = idx
	}

	fm, body, err := atlas.ParseFrontmatter(serialized1)
	if err != nil {
		t.Fatalf("ParseFrontmatter failed on serialized markdown document: %v\n%s", err, serialized1)
	}

	if fm.ID != orig.ID {
		t.Errorf("ID: got %q, want %q", fm.ID, orig.ID)
	}
	if fm.Title != orig.Title {
		t.Errorf("Title: got %q, want %q", fm.Title, orig.Title)
	}
	if fm.Summary != orig.Summary {
		t.Errorf("Summary: got %q, want %q", fm.Summary, orig.Summary)
	}
	if fm.Category != orig.Category {
		t.Errorf("Category: got %q, want %q", fm.Category, orig.Category)
	}
	if fm.Status != orig.Status {
		t.Errorf("Status: got %q, want %q", fm.Status, orig.Status)
	}
	if fm.Format != atlas.FormatMarkdown {
		t.Errorf("Format: got %q, want %q", fm.Format, atlas.FormatMarkdown)
	}
	if !reflect.DeepEqual(fm.Tags, orig.Tags) {
		t.Errorf("Tags: got %#v, want %#v", fm.Tags, orig.Tags)
	}
	if !reflect.DeepEqual(fm.Evidence, orig.Evidence) {
		t.Errorf("Evidence: got %#v, want %#v", fm.Evidence, orig.Evidence)
	}
	if fm.CreatedByName != orig.CreatedByName {
		t.Errorf("CreatedByName: got %q, want %q", fm.CreatedByName, orig.CreatedByName)
	}
	if fm.UpdatedByName != orig.UpdatedByName {
		t.Errorf("UpdatedByName: got %q, want %q", fm.UpdatedByName, orig.UpdatedByName)
	}
	if fm.CreatedAt != orig.CreatedAt {
		t.Errorf("CreatedAt: got %q, want %q", fm.CreatedAt, orig.CreatedAt)
	}
	if fm.UpdatedAt != orig.UpdatedAt {
		t.Errorf("UpdatedAt: got %q, want %q", fm.UpdatedAt, orig.UpdatedAt)
	}
	if body != orig.Body {
		t.Errorf("Body mismatch:\ngot:  %q\nwant: %q", body, orig.Body)
	}

	// Re-serialize parsed result and ensure byte-identical idempotence.
	reparsedDoc := atlas.Document{
		ID:            fm.ID,
		Title:         fm.Title,
		Summary:       fm.Summary,
		Category:      fm.Category,
		Status:        fm.Status,
		Format:        fm.Format,
		Tags:          fm.Tags,
		Evidence:      fm.Evidence,
		CreatedByName: fm.CreatedByName,
		UpdatedByName: fm.UpdatedByName,
		CreatedAt:     fm.CreatedAt,
		UpdatedAt:     fm.UpdatedAt,
		Body:          body,
	}
	if reserialized := atlas.SerializeDocument(reparsedDoc); reserialized != serialized1 {
		t.Fatalf("round-trip re-serialization differed:\ngot:\n%s\nwant:\n%s", reserialized, serialized1)
	}
}

func TestSerializeDocumentAndParseFrontmatterRoundTripHTML(t *testing.T) {
	rawHTML := `<!doctype html>
<html lang="ja">
<head><meta charset="utf-8"><style>body{margin:0;color:#111;}</style></head>
<body>
  <main data-test="a:b"><h1>Interactive Mock</h1></main>
  <!-- --- not a frontmatter delimiter --- -->
  <script>const pairs = [[1, 2], ["a", "b"]]; console.log(pairs);</script>
</body>
</html>`

	orig := atlas.Document{
		ID:            "ui-state-mockup",
		Title:         "UI State Simulator Mockup",
		Summary:       "Offline HTML interactive prototype",
		Category:      "guide",
		Status:        "draft",
		Format:        atlas.FormatHTML,
		Tags:          []string{"mockup", "html"},
		Evidence:      []string{"docs/ui-mockup.html", "issue:#4"},
		CreatedByName: "Bob",
		UpdatedByName: "Bob",
		CreatedAt:     "2026-12-10T11:00:00Z",
		UpdatedAt:     "2026-12-10T11:05:00Z",
		Body:          rawHTML,
	}

	serialized := atlas.SerializeDocument(orig)
	fm, body, err := atlas.ParseFrontmatter(serialized)
	if err != nil {
		t.Fatalf("ParseFrontmatter failed for HTML doc: %v", err)
	}
	if fm.Format != atlas.FormatHTML {
		t.Errorf("expected format %q, got %q", atlas.FormatHTML, fm.Format)
	}
	if body != rawHTML {
		t.Errorf("HTML body was not preserved intact!\ngot:\n%q\nwant:\n%q", body, rawHTML)
	}

	// Ensure BuildAtlas does not extract JS [[1, 2]] or ER blocks from HTML documents.
	res := atlas.BuildAtlas([]atlas.RawDocument{{Filename: "ui-state-mockup.md", Content: serialized}})
	if len(res.Documents) != 1 {
		t.Fatalf("expected 1 HTML document, got %d (warnings=%+v)", len(res.Documents), res.Warnings)
	}
	if len(res.Documents[0].WikiLinks) != 0 {
		t.Errorf("expected 0 wikiLinks in HTML document, got %v", res.Documents[0].WikiLinks)
	}
	if len(res.Documents[0].Entities) != 0 {
		t.Errorf("expected 0 entities in HTML document, got %v", res.Documents[0].Entities)
	}
}

func TestFrontmatterDefaultsAndLegacyCompatibility(t *testing.T) {
	input := `---
id: legacy-doc
title: "Legacy Deprecated Spec"
category: spec
status: deprecated
author:
  name: "Carol"
  role: "architect"
evidence:
  - type: issue
    ref: "#2"
    summary: "Phase 0 spike"
---
Body content
`
	fm, body, err := atlas.ParseFrontmatter(input)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if fm.Format != atlas.FormatMarkdown {
		t.Errorf("omitted format should default to markdown, got %q", fm.Format)
	}
	if fm.Status != "deprecated" {
		t.Errorf("expected status deprecated, got %q", fm.Status)
	}
	if fm.CreatedByName != "Carol" {
		t.Errorf("expected CreatedByName=Carol from author mapping, got %q", fm.CreatedByName)
	}
	if len(fm.Evidence) != 1 || fm.Evidence[0] != "issue:#2 (Phase 0 spike)" {
		t.Errorf("unexpected parsed structured evidence: %#v", fm.Evidence)
	}
	if body != "Body content\n" {
		t.Errorf("unexpected body: %q", body)
	}
}

func TestValidateFactDocument(t *testing.T) {
	validDoc := atlas.Document{
		ID:       "auth-policy-spec",
		Title:    "RBAC Authorization Policy Specification",
		Category: "spec",
		Status:   "active",
		Format:   atlas.FormatMarkdown,
		Evidence: []string{"docs/design-blueprint.md", "issue:#4"},
	}
	if errs := atlas.ValidateFactDocument(validDoc); len(errs) != 0 {
		t.Fatalf("expected valid fact document to pass, got errors: %v", errs)
	}

	// HTML format with evidence should also pass.
	validHTML := validDoc
	validHTML.Format = atlas.FormatHTML
	if errs := atlas.ValidateFactDocument(validHTML); len(errs) != 0 {
		t.Fatalf("expected valid HTML fact document to pass, got errors: %v", errs)
	}

	// Missing evidence must be rejected.
	noEvidence := validDoc
	noEvidence.Evidence = nil
	if errs := atlas.ValidateFactDocument(noEvidence); len(errs) == 0 {
		t.Errorf("expected error for empty evidence, got none")
	}

	// Whitespace-only evidence must be rejected.
	blankEvidence := validDoc
	blankEvidence.Evidence = []string{"   ", "\t"}
	if errs := atlas.ValidateFactDocument(blankEvidence); len(errs) == 0 {
		t.Errorf("expected error for whitespace-only evidence, got none")
	}

	// Private-memo and non-allowlisted categories must be rejected.
	for _, forbiddenCat := range []string{"note", "Note", "Notes", "memo", "memos", "private-note", "scratch", "scratchpad", "comment"} {
		badCat := validDoc
		badCat.Category = forbiddenCat
		errs := atlas.ValidateFactDocument(badCat)
		if len(errs) == 0 {
			t.Errorf("expected category %q to be rejected for formal fact document", forbiddenCat)
		}
	}

	// Invalid ID, title, status, and format must be rejected.
	broken := atlas.Document{
		ID:       "Invalid_ID",
		Title:    "   ",
		Category: "note",
		Status:   "unknown",
		Format:   "pdf",
		Evidence: []string{},
	}
	errs := atlas.ValidateFactDocument(broken)
	if len(errs) < 6 {
		t.Errorf("expected at least 6 validation errors on completely invalid document, got %d: %v", len(errs), errs)
	}
}

func TestParseFrontmatterZeroIndentSequences(t *testing.T) {
	raw := `---
id: zero-indent-spec
title: "Zero Indent YAML List"
category: spec
status: active
tags:
- alpha
- beta
evidence:
- docs/design-blueprint.md
- issue:#4
---
Hello body.
`
	fm, body, err := atlas.ParseFrontmatter(raw)
	if err != nil {
		t.Fatalf("ParseFrontmatter failed on zero-indent sequences: %v", err)
	}
	if len(fm.Tags) != 2 || fm.Tags[0] != "alpha" || fm.Tags[1] != "beta" {
		t.Fatalf("unexpected tags: %#v", fm.Tags)
	}
	if len(fm.Evidence) != 2 || fm.Evidence[0] != "docs/design-blueprint.md" || fm.Evidence[1] != "issue:#4" {
		t.Fatalf("unexpected evidence: %#v", fm.Evidence)
	}
	if body != "Hello body.\n" {
		t.Fatalf("unexpected body: %q", body)
	}
}
