package atlas

import (
	"encoding/json"
	"fmt"
	"html"
	"math"
	"regexp"
	"strings"
)

var hexColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type t3ViewDocPayload struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Summary       string   `json:"summary"`
	Category      string   `json:"category"`
	Status        string   `json:"status"`
	Format        string   `json:"format"`
	Tags          []string `json:"tags"`
	Evidence      []string `json:"evidence"`
	CreatedByName string   `json:"createdByName"`
	UpdatedByName string   `json:"updatedByName"`
	CreatedAt     string   `json:"createdAt"`
	UpdatedAt     string   `json:"updatedAt"`
	Backlinks     []string `json:"backlinks"`
	Connected     []string `json:"connected"`
	BodyPreview   string   `json:"bodyPreview"`
	EntityCount   int      `json:"entityCount"`
}

type t3ViewEntityPayload struct {
	Name        string           `json:"name"`
	Kind        EntityKind       `json:"kind"`
	Layer       EntityLayer      `json:"layer"`
	LogicalName string           `json:"logicalName"`
	Summary     string           `json:"summary"`
	DocID       string           `json:"docId"`
	Fields      []EntityField    `json:"fields"`
	Relations   []EntityRelation `json:"relations"`
	CrossEdges  []AtlasEdge      `json:"crossEdges"`
}

// RenderT3View generates a self-contained, 100% offline HTML document (zero external URLs/CDNs)
// with inline CSS, interactive Data/System ER SVG diagrams, cross-layer link badges, and
// document summary/navigation suitable for context_render_t3_view and T3 html_render.
func RenderT3View(snapshot ContextAtlasSnapshot, selectedDocID string) string {
	accent := sanitizeAccentColor(snapshot.Project.AccentColor)

	selectedDoc, hasSelected := findSelectedDocument(snapshot.Documents, selectedDocID)
	crossEdges := collectCrossLayerEdges(snapshot.Atlas.Edges)

	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"ja\">\n<head>\n")
	b.WriteString("<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<title>")
	if snapshot.Project.Name != "" {
		b.WriteString(html.EscapeString(snapshot.Project.Name))
		b.WriteString(" — ")
	}
	b.WriteString("Context Atlas</title>\n")
	writeT3Styles(&b, accent)
	b.WriteString("</head>\n<body>\n")

	// Header
	b.WriteString("<header class=\"atlas-header\">\n")
	b.WriteString("  <div class=\"brand\">\n")
	b.WriteString("    <span class=\"brand-dot\" aria-hidden=\"true\"></span>\n")
	b.WriteString("    <div>\n")
	b.WriteString("      <h1>")
	projectName := snapshot.Project.Name
	if projectName == "" {
		projectName = "Context Atlas"
	}
	b.WriteString(html.EscapeString(projectName))
	b.WriteString("</h1>\n")
	if snapshot.Project.Slug != "" {
		b.WriteString("      <span class=\"slug\">")
		b.WriteString(html.EscapeString(snapshot.Project.Slug))
		b.WriteString("</span>\n")
	}
	b.WriteString("    </div>\n")
	b.WriteString("  </div>\n")
	b.WriteString("  <div class=\"stats\">\n")
	writeStatPill(&b, "Docs", len(snapshot.Documents))
	writeStatPill(&b, "Data ER", len(snapshot.Atlas.Layers.Data.Entities))
	writeStatPill(&b, "System ER", len(snapshot.Atlas.Layers.System.Entities))
	writeStatPill(&b, "Cross-Layer", len(crossEdges))
	writeStatPill(&b, "Diagnostics", len(snapshot.Atlas.Diagnostics))
	b.WriteString("  </div>\n")
	b.WriteString("</header>\n")

	// Main grid
	b.WriteString("<main class=\"atlas-layout\">\n")

	// ER Layers Panel
	b.WriteString("<section class=\"panel er-panel\">\n")
	b.WriteString("  <div class=\"panel-head\">\n")
	b.WriteString("    <div class=\"tabs\" role=\"tablist\">\n")
	fmt.Fprintf(&b, "      <button type=\"button\" class=\"tab active\" data-layer-tab=\"data\" role=\"tab\" aria-selected=\"true\">Data ER (%d)</button>\n", len(snapshot.Atlas.Layers.Data.Entities))
	fmt.Fprintf(&b, "      <button type=\"button\" class=\"tab\" data-layer-tab=\"system\" role=\"tab\" aria-selected=\"false\">System ER (%d)</button>\n", len(snapshot.Atlas.Layers.System.Entities))
	b.WriteString("    </div>\n")
	b.WriteString("    <span class=\"hint\">Click an entity card to inspect fields &amp; cross-layer links</span>\n")
	b.WriteString("  </div>\n")

	b.WriteString("  <div class=\"canvas-wrap\" data-layer-panel=\"data\">\n")
	writeLayerSVG(&b, snapshot.Atlas.Layers.Data)
	b.WriteString("  </div>\n")

	b.WriteString("  <div class=\"canvas-wrap hidden\" data-layer-panel=\"system\">\n")
	writeLayerSVG(&b, snapshot.Atlas.Layers.System)
	b.WriteString("  </div>\n")

	if len(crossEdges) > 0 {
		b.WriteString("  <div class=\"cross-strip\">\n")
		b.WriteString("    <span class=\"cross-title\">Cross-Layer Links</span>\n")
		for _, e := range crossEdges {
			b.WriteString("    <span class=\"cross-badge\">")
			b.WriteString(html.EscapeString(e.From))
			b.WriteString(" [")
			b.WriteString(html.EscapeString(string(e.FromLayer)))
			b.WriteString("] &rarr; ")
			b.WriteString(html.EscapeString(e.To))
			b.WriteString(" [")
			b.WriteString(html.EscapeString(string(e.ToLayer)))
			b.WriteString("]")
			if e.Label != "" {
				b.WriteString(" : ")
				b.WriteString(html.EscapeString(e.Label))
			}
			b.WriteString("</span>\n")
		}
		b.WriteString("  </div>\n")
	}

	b.WriteString("  <div id=\"entity-inspector\" class=\"inspector hidden\" aria-live=\"polite\"></div>\n")
	b.WriteString("</section>\n")

	// Document Index & Selected Document Panel
	b.WriteString("<aside class=\"panel doc-panel\">\n")
	b.WriteString("  <div class=\"panel-head\"><h2>Documents</h2></div>\n")
	b.WriteString("  <div class=\"doc-list\" role=\"list\">\n")
	for _, doc := range snapshot.Documents {
		activeClass := ""
		if hasSelected && doc.ID == selectedDoc.ID {
			activeClass = " active"
		}
		fmt.Fprintf(&b, "    <button type=\"button\" class=\"doc-item%s\" data-doc-id=\"%s\">\n", activeClass, html.EscapeString(doc.ID))
		fmt.Fprintf(&b, "      <span class=\"doc-item-title\">%s</span>\n", html.EscapeString(doc.Title))
		fmt.Fprintf(&b, "      <span class=\"doc-item-meta\">%s &middot; %s &middot; %s</span>\n",
			html.EscapeString(doc.Category), html.EscapeString(doc.Status), html.EscapeString(doc.ID))
		b.WriteString("    </button>\n")
	}
	b.WriteString("  </div>\n")

	b.WriteString("  <article id=\"doc-detail\" class=\"doc-detail\">\n")
	if hasSelected {
		writeSelectedDocHTML(&b, selectedDoc, snapshot.Atlas.BacklinksByDoc[selectedDoc.ID], snapshot.Atlas.ConnectedDocIDs[selectedDoc.ID])
	} else {
		b.WriteString("    <p class=\"muted\">No documents available in this snapshot.</p>\n")
	}
	b.WriteString("  </article>\n")

	if len(snapshot.Atlas.Diagnostics) > 0 {
		b.WriteString("  <section class=\"diagnostics\">\n")
		b.WriteString("    <h3>Diagnostics</h3>\n")
		b.WriteString("    <ul>\n")
		for _, diag := range snapshot.Atlas.Diagnostics {
			fmt.Fprintf(&b, "      <li class=\"diag-%s\"><strong>%s</strong> (%s): %s</li>\n",
				html.EscapeString(string(diag.Severity)),
				html.EscapeString(string(diag.Kind)),
				html.EscapeString(diag.DocID),
				html.EscapeString(diag.Message))
		}
		b.WriteString("    </ul>\n")
		b.WriteString("  </section>\n")
	}
	b.WriteString("</aside>\n")

	b.WriteString("</main>\n")

	writeT3Script(&b, snapshot, crossEdges)
	b.WriteString("</body>\n</html>\n")
	return b.String()
}

func sanitizeAccentColor(color string) string {
	trimmed := strings.TrimSpace(color)
	if hexColorPattern.MatchString(trimmed) {
		return trimmed
	}
	return "#2563eb"
}

func findSelectedDocument(docs []Document, selectedDocID string) (Document, bool) {
	if len(docs) == 0 {
		return Document{}, false
	}
	target := strings.TrimSpace(selectedDocID)
	if target != "" {
		for _, d := range docs {
			if d.ID == target {
				return d, true
			}
		}
	}
	return docs[0], true
}

func collectCrossLayerEdges(edges []AtlasEdge) []AtlasEdge {
	out := []AtlasEdge{}
	for _, e := range edges {
		if e.CrossLayer && !e.Broken {
			out = append(out, e)
		}
	}
	return out
}

func writeStatPill(b *strings.Builder, label string, count int) {
	fmt.Fprintf(b, "    <span class=\"stat\"><strong>%d</strong> %s</span>\n", count, html.EscapeString(label))
}

func writeLayerSVG(b *strings.Builder, layer AtlasLayerGraph) {
	if len(layer.Entities) == 0 {
		fmt.Fprintf(b, "    <div class=\"empty-layer\">No %s entities defined.</div>\n", html.EscapeString(string(layer.Layer)))
		return
	}

	w := math.Max(minCanvasWidth, layer.Canvas.Width)
	h := math.Max(minCanvasHeight, layer.Canvas.Height)

	byName := make(map[string]PositionedEntity, len(layer.Entities))
	for _, e := range layer.Entities {
		byName[e.Name] = e
	}

	fmt.Fprintf(b, "    <svg class=\"er-svg\" viewBox=\"0 0 %.0f %.0f\" role=\"img\" aria-label=\"%s ER diagram\">\n",
		w, h, html.EscapeString(string(layer.Layer)))
	b.WriteString("      <defs>\n")
	fmt.Fprintf(b, "        <marker id=\"arrow-%s\" viewBox=\"0 0 10 10\" refX=\"9\" refY=\"5\" markerWidth=\"6\" markerHeight=\"6\" orient=\"auto-start-reverse\">\n",
		html.EscapeString(string(layer.Layer)))
	b.WriteString("          <path d=\"M 0 1 L 10 5 L 0 9 z\" class=\"edge-arrow\"></path>\n")
	b.WriteString("        </marker>\n")
	b.WriteString("      </defs>\n")

	// Render intra-layer edges beneath entity cards.
	b.WriteString("      <g class=\"er-edges\">\n")
	for _, edge := range layer.Edges {
		fromEnt, okFrom := byName[edge.From]
		toEnt, okTo := byName[edge.To]
		if !okFrom || !okTo {
			continue
		}
		x1, y1, x2, y2 := edgeAnchorPoints(fromEnt, toEnt)
		dx := math.Max(48, math.Abs(x2-x1)*0.45)
		c1x := x1 + dx
		c2x := x2 - dx
		if x2 < x1 {
			c1x = x1 - dx
			c2x = x2 + dx
		}
		midX := (x1 + x2) / 2
		midY := (y1 + y2) / 2

		labelText := edge.Label
		if edge.Cardinality != "" {
			labelText = labelText + " (" + edge.Cardinality + ")"
		}

		fmt.Fprintf(b, "        <g class=\"er-edge\" data-from=\"%s\" data-to=\"%s\">\n",
			html.EscapeString(edge.From), html.EscapeString(edge.To))
		fmt.Fprintf(b, "          <path d=\"M %.1f %.1f C %.1f %.1f, %.1f %.1f, %.1f %.1f\" marker-end=\"url(#arrow-%s)\"></path>\n",
			x1, y1, c1x, y1, c2x, y2, x2, y2, html.EscapeString(string(layer.Layer)))
		fmt.Fprintf(b, "          <text x=\"%.1f\" y=\"%.1f\" text-anchor=\"middle\" class=\"edge-label\">%s</text>\n",
			midX, midY-6, html.EscapeString(labelText))
		b.WriteString("        </g>\n")
	}
	b.WriteString("      </g>\n")

	// Render entity cards.
	b.WriteString("      <g class=\"er-nodes\">\n")
	for _, ent := range layer.Entities {
		fmt.Fprintf(b, "        <g class=\"er-node kind-%s\" data-entity=\"%s\" transform=\"translate(%.0f, %.0f)\">\n",
			html.EscapeString(string(ent.Kind)), html.EscapeString(ent.Name), ent.X, ent.Y)
		fmt.Fprintf(b, "          <rect class=\"node-box\" width=\"%.0f\" height=\"%.0f\" rx=\"8\"></rect>\n", ent.Width, ent.Height)
		fmt.Fprintf(b, "          <rect class=\"node-head\" width=\"%.0f\" height=\"%.0f\" rx=\"8\"></rect>\n", ent.Width, cardHeaderH)
		fmt.Fprintf(b, "          <text x=\"12\" y=\"22\" class=\"node-title\">%s</text>\n", html.EscapeString(truncateRunes(ent.Name, 24)))
		sub := string(ent.Kind)
		if ent.LogicalName != "" {
			sub = ent.LogicalName + " · " + sub
		}
		fmt.Fprintf(b, "          <text x=\"12\" y=\"40\" class=\"node-sub\">%s</text>\n", html.EscapeString(truncateRunes(sub, 30)))

		for i, field := range ent.Fields {
			fy := cardHeaderH + float64(i)*cardRowH + 17
			keyTag := ""
			if field.Key == "pk" {
				keyTag = "PK "
			} else if field.Key == "fk" {
				keyTag = "FK "
			}
			fmt.Fprintf(b, "          <text x=\"12\" y=\"%.0f\" class=\"field-name\">%s%s</text>\n",
				fy, html.EscapeString(keyTag), html.EscapeString(truncateRunes(field.Name, 18)))
			if field.Type != "" {
				fmt.Fprintf(b, "          <text x=\"%.0f\" y=\"%.0f\" text-anchor=\"end\" class=\"field-type\">%s</text>\n",
					ent.Width-12, fy, html.EscapeString(truncateRunes(field.Type, 14)))
			}
		}
		b.WriteString("        </g>\n")
	}
	b.WriteString("      </g>\n")
	b.WriteString("    </svg>\n")
}

func edgeAnchorPoints(from, to PositionedEntity) (float64, float64, float64, float64) {
	fromCY := from.Y + from.Height/2
	toCY := to.Y + to.Height/2
	if from.X+from.Width <= to.X {
		return from.X + from.Width, fromCY, to.X, toCY
	}
	if to.X+to.Width <= from.X {
		return from.X, fromCY, to.X + to.Width, toCY
	}
	return from.X + from.Width/2, from.Y + from.Height, to.X + to.Width/2, to.Y
}

func writeSelectedDocHTML(b *strings.Builder, doc Document, backlinks []string, connected []string) {
	fmt.Fprintf(b, "    <h3>%s</h3>\n", html.EscapeString(doc.Title))
	fmt.Fprintf(b, "    <div class=\"meta-row\"><span>ID: <code>%s</code></span><span>Category: %s</span><span>Status: %s</span><span>Format: %s</span></div>\n",
		html.EscapeString(doc.ID), html.EscapeString(doc.Category), html.EscapeString(doc.Status), html.EscapeString(doc.Format))

	if doc.Summary != "" {
		fmt.Fprintf(b, "    <p class=\"summary\">%s</p>\n", html.EscapeString(doc.Summary))
	}

	if doc.CreatedByName != "" || doc.UpdatedByName != "" || doc.UpdatedAt != "" {
		b.WriteString("    <div class=\"provenance\">")
		if doc.CreatedByName != "" {
			fmt.Fprintf(b, "<span>Created by: %s</span>", html.EscapeString(doc.CreatedByName))
		}
		if doc.UpdatedByName != "" {
			fmt.Fprintf(b, "<span>Updated by: %s</span>", html.EscapeString(doc.UpdatedByName))
		}
		if doc.UpdatedAt != "" {
			fmt.Fprintf(b, "<span>Updated: %s</span>", html.EscapeString(doc.UpdatedAt))
		}
		b.WriteString("</div>\n")
	}

	if len(doc.Tags) > 0 {
		b.WriteString("    <div class=\"tag-row\">")
		for _, tag := range doc.Tags {
			fmt.Fprintf(b, "<span class=\"tag\">#%s</span>", html.EscapeString(tag))
		}
		b.WriteString("</div>\n")
	}

	if len(doc.Evidence) > 0 {
		b.WriteString("    <div class=\"evidence-box\"><strong>Evidence</strong><ul>")
		for _, ev := range doc.Evidence {
			fmt.Fprintf(b, "<li>%s</li>", html.EscapeString(ev))
		}
		b.WriteString("</ul></div>\n")
	}

	if len(backlinks) > 0 {
		b.WriteString("    <div class=\"links-row\"><strong>Backlinks:</strong> ")
		for i, bl := range backlinks {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(b, "<code>%s</code>", html.EscapeString(bl))
		}
		b.WriteString("</div>\n")
	}

	if len(connected) > 0 {
		b.WriteString("    <div class=\"links-row\"><strong>Connected:</strong> ")
		for i, cid := range connected {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(b, "<code>%s</code>", html.EscapeString(cid))
		}
		b.WriteString("</div>\n")
	}

	preview := truncateRunes(strings.TrimSpace(doc.Body), 1200)
	if doc.Format == FormatHTML {
		b.WriteString("    <p class=\"muted\">HTML mockup document (rendered in isolated sandbox iframe in Context Atlas web UI).</p>\n")
	} else if preview != "" {
		fmt.Fprintf(b, "    <pre class=\"body-preview\">%s</pre>\n", html.EscapeString(preview))
	}
}

func writeT3Script(b *strings.Builder, snapshot ContextAtlasSnapshot, crossEdges []AtlasEdge) {
	docPayloads := make(map[string]t3ViewDocPayload, len(snapshot.Documents))
	for _, doc := range snapshot.Documents {
		docPayloads[doc.ID] = t3ViewDocPayload{
			ID:            doc.ID,
			Title:         doc.Title,
			Summary:       doc.Summary,
			Category:      doc.Category,
			Status:        doc.Status,
			Format:        doc.Format,
			Tags:          cloneNonNilStrings(doc.Tags),
			Evidence:      cloneNonNilStrings(doc.Evidence),
			CreatedByName: doc.CreatedByName,
			UpdatedByName: doc.UpdatedByName,
			CreatedAt:     doc.CreatedAt,
			UpdatedAt:     doc.UpdatedAt,
			Backlinks:     cloneNonNilStrings(snapshot.Atlas.BacklinksByDoc[doc.ID]),
			Connected:     cloneNonNilStrings(snapshot.Atlas.ConnectedDocIDs[doc.ID]),
			BodyPreview:   truncateRunes(strings.TrimSpace(doc.Body), 1200),
			EntityCount:   len(doc.Entities),
		}
	}

	entityPayloads := make(map[string]t3ViewEntityPayload, len(snapshot.Atlas.Entities))
	for _, ent := range snapshot.Atlas.Entities {
		relatedCross := []AtlasEdge{}
		for _, ce := range crossEdges {
			if ce.From == ent.Name || ce.To == ent.Name {
				relatedCross = append(relatedCross, ce)
			}
		}
		entityPayloads[ent.Name] = t3ViewEntityPayload{
			Name:        ent.Name,
			Kind:        ent.Kind,
			Layer:       ent.Layer,
			LogicalName: ent.LogicalName,
			Summary:     ent.Summary,
			DocID:       ent.DocID,
			Fields:      ent.Fields,
			Relations:   ent.Relations,
			CrossEdges:  relatedCross,
		}
	}

	payloadJSON, _ := json.Marshal(struct {
		Docs     map[string]t3ViewDocPayload    `json:"docs"`
		Entities map[string]t3ViewEntityPayload `json:"entities"`
	}{
		Docs:     docPayloads,
		Entities: entityPayloads,
	})
	safeJSON := strings.ReplaceAll(string(payloadJSON), "</", `<\/`)

	b.WriteString("<script>\n")
	b.WriteString("(function(){\n")
	b.WriteString("  const DATA = ")
	b.WriteString(safeJSON)
	b.WriteString(";\n")
	b.WriteString(`  function esc(s){return String(s||"").replace(/[&<>"']/g,function(c){return({"&":"&amp;","<":"&lt;",">":"&gt;","\"":"&quot;","'":"&#39;"})[c];});}
  document.querySelectorAll("[data-layer-tab]").forEach(function(btn){
    btn.addEventListener("click",function(){
      var target = btn.getAttribute("data-layer-tab");
      document.querySelectorAll("[data-layer-tab]").forEach(function(b){
        var active = b.getAttribute("data-layer-tab") === target;
        b.classList.toggle("active", active);
        b.setAttribute("aria-selected", active ? "true" : "false");
      });
      document.querySelectorAll("[data-layer-panel]").forEach(function(p){
        p.classList.toggle("hidden", p.getAttribute("data-layer-panel") !== target);
      });
    });
  });
  var inspector = document.getElementById("entity-inspector");
  document.querySelectorAll(".er-node").forEach(function(node){
    node.addEventListener("click",function(){
      var name = node.getAttribute("data-entity");
      var ent = DATA.entities[name];
      if (!ent || !inspector) return;
      document.querySelectorAll(".er-node").forEach(function(n){ n.classList.toggle("selected", n === node); });
      document.querySelectorAll(".er-edge").forEach(function(e){
        var hit = e.getAttribute("data-from") === name || e.getAttribute("data-to") === name;
        e.classList.toggle("highlight", hit);
      });
      var fieldsHtml = (ent.fields || []).map(function(f){
        return "<li><code>" + esc(f.name) + "</code> " + esc(f.type || "") + (f.key && f.key !== "none" ? " <strong>[" + esc(f.key.toUpperCase()) + "]</strong>" : "") + "</li>";
      }).join("");
      var crossHtml = (ent.crossEdges || []).map(function(ce){
        return "<li>" + esc(ce.from) + " &rarr; " + esc(ce.to) + " (" + esc(ce.label) + ")</li>";
      }).join("");
      inspector.innerHTML = "<strong>" + esc(ent.name) + "</strong> (" + esc(ent.kind) + " / " + esc(ent.layer) + ") &middot; doc: <code>" + esc(ent.docId) + "</code>" +
        (ent.summary ? "<p>" + esc(ent.summary) + "</p>" : "") +
        (fieldsHtml ? "<ul>" + fieldsHtml + "</ul>" : "") +
        (crossHtml ? "<div class='cross-sub'><strong>Cross-layer:</strong><ul>" + crossHtml + "</ul></div>" : "");
      inspector.classList.remove("hidden");
    });
  });
  var detail = document.getElementById("doc-detail");
  document.querySelectorAll("[data-doc-id]").forEach(function(btn){
    btn.addEventListener("click",function(){
      var id = btn.getAttribute("data-doc-id");
      var doc = DATA.docs[id];
      if (!doc || !detail) return;
      document.querySelectorAll("[data-doc-id]").forEach(function(b){ b.classList.toggle("active", b === btn); });
      var tagsHtml = (doc.tags || []).map(function(t){ return "<span class='tag'>#" + esc(t) + "</span>"; }).join("");
      var evHtml = (doc.evidence && doc.evidence.length) ? "<div class='evidence-box'><strong>Evidence</strong><ul>" + doc.evidence.map(function(e){ return "<li>" + esc(e) + "</li>"; }).join("") + "</ul></div>" : "";
      var bodyHtml = doc.format === "html" ? "<p class='muted'>HTML mockup document.</p>" : (doc.bodyPreview ? "<pre class='body-preview'>" + esc(doc.bodyPreview) + "</pre>" : "");
      detail.innerHTML = "<h3>" + esc(doc.title) + "</h3>" +
        "<div class='meta-row'><span>ID: <code>" + esc(doc.id) + "</code></span><span>Category: " + esc(doc.category) + "</span><span>Status: " + esc(doc.status) + "</span><span>Format: " + esc(doc.format) + "</span></div>" +
        (doc.summary ? "<p class='summary'>" + esc(doc.summary) + "</p>" : "") +
        (tagsHtml ? "<div class='tag-row'>" + tagsHtml + "</div>" : "") + evHtml + bodyHtml;
    });
  });
})();
</script>
`)
}

func writeT3Styles(b *strings.Builder, accent string) {
	fmt.Fprintf(b, `<style>
:root {
  --bg: #f8fafc;
  --surface: #ffffff;
  --surface-alt: #f1f5f9;
  --border: #e2e8f0;
  --text: #0f172a;
  --muted: #64748b;
  --accent: %s;
}
@media (prefers-color-scheme: dark) {
  :root {
    --bg: #0b1120;
    --surface: #111827;
    --surface-alt: #1e293b;
    --border: #334155;
    --text: #f1f5f9;
    --muted: #94a3b8;
  }
}
* { box-sizing: border-box; }
body { margin: 0; font-family: system-ui, -apple-system, sans-serif; background: var(--bg); color: var(--text); line-height: 1.5; }
.atlas-header { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: 12px; padding: 14px 18px; border-bottom: 1px solid var(--border); border-top: 3px solid var(--accent); background: var(--surface); }
.brand { display: flex; align-items: center; gap: 10px; }
.brand-dot { width: 12px; height: 12px; border-radius: 50%%; background: var(--accent); display: inline-block; }
.brand h1 { margin: 0; font-size: 16px; }
.slug { font-size: 12px; color: var(--muted); font-family: ui-monospace, monospace; }
.stats { display: flex; flex-wrap: wrap; gap: 8px; }
.stat { font-size: 12px; background: var(--surface-alt); border: 1px solid var(--border); padding: 4px 8px; border-radius: 6px; }
.atlas-layout { display: grid; grid-template-columns: minmax(0, 1.5fr) minmax(300px, 1fr); gap: 14px; padding: 14px; }
@media (max-width: 900px) { .atlas-layout { grid-template-columns: 1fr; } }
.panel { background: var(--surface); border: 1px solid var(--border); border-radius: 10px; overflow: hidden; display: flex; flex-direction: column; }
.panel-head { display: flex; justify-content: space-between; align-items: center; gap: 8px; padding: 10px 14px; border-bottom: 1px solid var(--border); background: var(--surface-alt); }
.panel-head h2 { margin: 0; font-size: 14px; }
.hint { font-size: 11px; color: var(--muted); }
.tabs { display: flex; gap: 6px; }
.tab { border: 1px solid var(--border); background: var(--surface); color: var(--text); padding: 5px 10px; border-radius: 6px; font-size: 12px; cursor: pointer; }
.tab.active { background: var(--accent); color: #ffffff; border-color: var(--accent); }
.canvas-wrap { padding: 12px; overflow: auto; }
.hidden { display: none !important; }
.er-svg { width: 100%%; height: auto; display: block; }
.node-box { fill: var(--surface); stroke: var(--border); stroke-width: 1.5; cursor: pointer; }
.er-node.selected .node-box { stroke: var(--accent); stroke-width: 2.5; }
.node-head { fill: var(--surface-alt); }
.node-title { fill: var(--text); font-size: 13px; font-weight: 700; }
.node-sub { fill: var(--muted); font-size: 11px; }
.field-name { fill: var(--text); font-size: 11px; font-family: ui-monospace, monospace; }
.field-type { fill: var(--muted); font-size: 10px; font-family: ui-monospace, monospace; }
.er-edge path { fill: none; stroke: var(--muted); stroke-width: 1.5; opacity: 0.7; }
.er-edge.highlight path { stroke: var(--accent); stroke-width: 2.5; opacity: 1; }
.edge-arrow { fill: var(--muted); }
.edge-label { fill: var(--muted); font-size: 10px; }
.cross-strip { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; padding: 10px 14px; border-top: 1px solid var(--border); background: var(--surface-alt); font-size: 12px; }
.cross-title { font-weight: 600; }
.cross-badge { background: var(--surface); border: 1px solid var(--border); border-radius: 999px; padding: 2px 8px; font-size: 11px; }
.inspector { padding: 12px 14px; border-top: 1px solid var(--border); font-size: 12px; }
.inspector ul { margin: 6px 0 0; padding-left: 18px; }
.doc-list { max-height: 220px; overflow-y: auto; border-bottom: 1px solid var(--border); }
.doc-item { width: 100%%; text-align: left; border: 0; border-bottom: 1px solid var(--border); background: transparent; color: var(--text); padding: 9px 14px; cursor: pointer; display: flex; flex-direction: column; gap: 2px; }
.doc-item:hover, .doc-item.active { background: var(--surface-alt); }
.doc-item.active { border-left: 3px solid var(--accent); }
.doc-item-title { font-size: 13px; font-weight: 600; }
.doc-item-meta { font-size: 11px; color: var(--muted); }
.doc-detail { padding: 14px; font-size: 13px; }
.doc-detail h3 { margin: 0 0 8px; font-size: 15px; }
.meta-row, .provenance { display: flex; flex-wrap: wrap; gap: 8px; font-size: 11px; color: var(--muted); margin-bottom: 8px; }
.summary { margin: 8px 0; }
.tag-row { display: flex; flex-wrap: wrap; gap: 6px; margin: 8px 0; }
.tag { font-size: 11px; padding: 2px 7px; border-radius: 999px; background: var(--surface-alt); border: 1px solid var(--border); }
.evidence-box { margin: 10px 0; padding: 8px 10px; border-radius: 6px; background: var(--surface-alt); font-size: 12px; }
.evidence-box ul { margin: 4px 0 0; padding-left: 18px; }
.links-row { font-size: 12px; margin: 6px 0; }
.body-preview { margin: 10px 0 0; padding: 10px; background: var(--surface-alt); border-radius: 6px; font-size: 11px; white-space: pre-wrap; word-break: break-word; max-height: 280px; overflow: auto; }
.diagnostics { padding: 12px 14px; border-top: 1px solid var(--border); font-size: 12px; }
.diagnostics h3 { margin: 0 0 6px; font-size: 13px; }
.empty-layer, .muted { color: var(--muted); font-size: 12px; padding: 12px; }
</style>
`, accent)
}
