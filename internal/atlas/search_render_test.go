package atlas_test

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	"app/internal/atlas"
)

func TestSearchDocumentsRankingAndFacets(t *testing.T) {
	docs := []atlas.Document{
		{
			ID:       "doc-body-match",
			Title:    "General Overview",
			Summary:  "Unrelated summary",
			Category: "guide",
			Status:   "active",
			Format:   atlas.FormatMarkdown,
			Tags:     []string{"general"},
			Body:     "This body mentions passkey authentication several times: passkey passkey.",
		},
		{
			ID:       "doc-summary-match",
			Title:    "Security Notes",
			Summary:  "Explains passkey enrollment flow",
			Category: "spec",
			Status:   "active",
			Format:   atlas.FormatMarkdown,
			Tags:     []string{"security"},
			Body:     "Details about ceremonies.",
		},
		{
			ID:       "doc-tag-match",
			Title:    "Authentication Architecture",
			Summary:  "Session and guard layers",
			Category: "architecture",
			Status:   "active",
			Format:   atlas.FormatMarkdown,
			Tags:     []string{"passkey", "auth"},
			Body:     "Session architecture.",
		},
		{
			ID:       "passkey-protocol",
			Title:    "WebAuthn Ceremony Protocol",
			Summary:  "Challenge and verification steps",
			Category: "spec",
			Status:   "draft",
			Format:   atlas.FormatMarkdown,
			Tags:     []string{"webauthn"},
			Body:     "Challenge verification.",
		},
		{
			ID:       "auth-ui-mock",
			Title:    "Passkey Login Screen Mockup",
			Summary:  "Interactive login state preview",
			Category: "guide",
			Status:   "draft",
			Format:   atlas.FormatHTML,
			Tags:     []string{"ui", "mockup"},
			Body:     "<html><body>Login UI</body></html>",
		},
	}

	// Verify strict ranking order: title > id > tags > summary > body.
	res := atlas.SearchDocuments(docs, atlas.SearchQuery{Query: "passkey"})
	if res.TotalCount != 5 || len(res.Hits) != 5 {
		t.Fatalf("expected 5 hits for 'passkey', got total=%d hits=%d", res.TotalCount, len(res.Hits))
	}

	gotOrder := make([]string, len(res.Hits))
	for i, h := range res.Hits {
		gotOrder[i] = h.Document.ID
	}
	wantOrder := []string{
		"auth-ui-mock",      // title match
		"passkey-protocol",  // id match
		"doc-tag-match",     // tags match
		"doc-summary-match", // summary match
		"doc-body-match",    // body match
	}
	if !reflect.DeepEqual(gotOrder, wantOrder) {
		t.Fatalf("ranking order mismatch:\ngot:  %v\nwant: %v", gotOrder, wantOrder)
	}
	for i := 0; i < len(res.Hits)-1; i++ {
		if res.Hits[i].Score <= res.Hits[i+1].Score {
			t.Errorf("expected strictly descending score at index %d: %d <= %d",
				i, res.Hits[i].Score, res.Hits[i+1].Score)
		}
	}

	// Verify facets across all 5 matched documents.
	wantCatFacets := map[string]int{"architecture": 1, "guide": 2, "spec": 2}
	if !reflect.DeepEqual(res.Facets.Categories, wantCatFacets) {
		t.Errorf("category facets mismatch: got %v, want %v", res.Facets.Categories, wantCatFacets)
	}
	wantStatusFacets := map[string]int{"active": 3, "draft": 2}
	if !reflect.DeepEqual(res.Facets.Statuses, wantStatusFacets) {
		t.Errorf("status facets mismatch: got %v, want %v", res.Facets.Statuses, wantStatusFacets)
	}
	wantFormatFacets := map[string]int{"markdown": 4, "html": 1}
	if !reflect.DeepEqual(res.Facets.Formats, wantFormatFacets) {
		t.Errorf("format facets mismatch: got %v, want %v", res.Facets.Formats, wantFormatFacets)
	}

	// Verify combined filters + Limit vs TotalCount.
	filtered := atlas.SearchDocuments(docs, atlas.SearchQuery{
		Query:    "passkey",
		Category: "spec",
		Status:   "active",
	})
	if filtered.TotalCount != 1 || filtered.Hits[0].Document.ID != "doc-summary-match" {
		t.Fatalf("unexpected filtered result: %+v", filtered)
	}

	htmlOnly := atlas.SearchDocuments(docs, atlas.SearchQuery{
		Format: atlas.FormatHTML,
		Tag:    "mockup",
	})
	if htmlOnly.TotalCount != 1 || htmlOnly.Hits[0].Document.ID != "auth-ui-mock" {
		t.Fatalf("unexpected html+tag filter result: %+v", htmlOnly)
	}

	limited := atlas.SearchDocuments(docs, atlas.SearchQuery{Query: "passkey", Limit: 2})
	if limited.TotalCount != 5 || len(limited.Hits) != 2 {
		t.Fatalf("expected TotalCount=5 and len(Hits)=2, got total=%d hits=%d", limited.TotalCount, len(limited.Hits))
	}
}

func TestSearchDocumentsJapaneseUTF8Snippet(t *testing.T) {
	rawDocs := loadRealCorpus(t)
	result := atlas.BuildAtlas(rawDocs)

	searchRes := atlas.SearchDocuments(result.Documents, atlas.SearchQuery{
		Query: "楽観ロック",
	})
	if searchRes.TotalCount == 0 {
		t.Fatalf("expected Japanese query to match real corpus documents")
	}
	for _, hit := range searchRes.Hits {
		if hit.Snippet == "" {
			t.Errorf("expected non-empty snippet for %q", hit.Document.ID)
		}
	}
}

func TestRenderT3ViewOfflineAndContent(t *testing.T) {
	rawDocs := loadRealCorpus(t)
	result := atlas.BuildAtlas(rawDocs)

	// Enrich selected doc with evidence and author metadata to verify rendering.
	for i := range result.Documents {
		if result.Documents[i].ID == "atlas-graph-spec" {
			result.Documents[i].Evidence = []string{"docs/design-blueprint.md", "issue:#4"}
			result.Documents[i].CreatedByName = "Alice"
			result.Documents[i].UpdatedByName = "Alice (via mcp)"
		}
	}

	snap := result.Snapshot(atlas.ProjectSummary{
		ID:          42,
		Slug:        "context-atlas",
		Name:        "Context Atlas Production",
		AccentColor: "#0f766e",
	}, "2026-12-10T12:00:00Z")

	rendered := atlas.RenderT3View(snap, "atlas-graph-spec")

	// Determinism check.
	if rendered2 := atlas.RenderT3View(snap, "atlas-graph-spec"); rendered != rendered2 {
		t.Fatalf("RenderT3View output is not deterministic")
	}

	// Valid HTML shell and inline SVG.
	for _, token := range []string{"<!DOCTYPE html>", "<html", "</html>", "<style>", "</style>", "<svg", "</svg>"} {
		if !strings.Contains(rendered, token) {
			t.Errorf("RenderT3View missing expected HTML token %q", token)
		}
	}

	// Zero external resource loads (http:// or https:// in src/href/url/@import).
	externalResourcePattern := regexp.MustCompile(`(?i)(?:src|href)\s*=\s*["']https?://|url\(\s*["']?https?://|@import\s+["']?https?://`)
	if loc := externalResourcePattern.FindString(rendered); loc != "" {
		t.Fatalf("RenderT3View contains forbidden external resource load: %q", loc)
	}

	// Contains project info, all 5 entities, cross-layer links, and selected doc details.
	mustContain := []string{
		"Context Atlas Production",
		"AtlasGraph",
		"ContextDocument",
		"DocumentFile",
		"EntityDefinition",
		"McpTool",
		"Cross-Layer Links",
		"Context Atlas グラフ・ER・診断仕様",
		"docs/design-blueprint.md",
		"Alice (via mcp)",
	}
	for _, want := range mustContain {
		if !strings.Contains(rendered, want) {
			t.Errorf("RenderT3View missing expected content %q", want)
		}
	}
}

func TestRenderT3ViewZeroURLsAndXSSEscaping(t *testing.T) {
	maliciousDoc := atlas.Document{
		ID:            "xss-test",
		Title:         `<script>alert("xss")</script>`,
		Summary:       `"><img src=x onerror=alert(1)>`,
		Category:      "spec",
		Status:        "active",
		Format:        atlas.FormatMarkdown,
		Evidence:      []string{`<b>evidence</b>`},
		CreatedByName: `<svg onload=alert(1)>`,
		Body:          "Body with </script><script>evil()</script>",
	}
	res := atlas.BuildAtlasFromDocuments([]atlas.Document{maliciousDoc})
	snap := res.Snapshot(atlas.ProjectSummary{
		ID:          1,
		Slug:        "safe-project",
		Name:        `Project <script>bad()</script>`,
		AccentColor: `red; background: url(https://evil.example/a.png)`,
	}, "2026-12-10T12:00:00Z")

	out := atlas.RenderT3View(snap, "xss-test")

	// When snapshot data has no URLs (and malicious accentColor is sanitized), ZERO http:// or https:// may appear anywhere.
	if strings.Contains(strings.ToLower(out), "http://") || strings.Contains(strings.ToLower(out), "https://") {
		t.Fatalf("RenderT3View emitted unexpected http:// or https:// string")
	}

	// Raw unescaped XSS tags must never appear.
	for _, rawTag := range []string{
		`<script>alert("xss")</script>`,
		`<script>bad()</script>`,
		`<script>evil()</script>`,
		`<img src=x onerror=alert(1)>`,
		`<svg onload=alert(1)>`,
	} {
		if strings.Contains(out, rawTag) {
			t.Errorf("RenderT3View leaked unescaped XSS payload %q", rawTag)
		}
	}
}
