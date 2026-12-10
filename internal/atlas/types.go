package atlas

import "strings"

// Document body formats supported by Context Atlas.
const (
	FormatMarkdown = "markdown"
	FormatHTML     = "html"
)

// EntityKind represents the semantic type of an ER entity.
type EntityKind string

const (
	KindTable   EntityKind = "table"
	KindView    EntityKind = "view"
	KindService EntityKind = "service"
	KindStream  EntityKind = "stream"
)

// EntityLayer separates data-model entities from system/runtime entities.
type EntityLayer string

const (
	LayerData   EntityLayer = "data"
	LayerSystem EntityLayer = "system"
)

// LayerForKind maps an EntityKind to its ER canvas layer.
func LayerForKind(kind EntityKind) (EntityLayer, bool) {
	switch kind {
	case KindTable, KindView:
		return LayerData, true
	case KindService, KindStream:
		return LayerSystem, true
	default:
		return "", false
	}
}

// DiagnosticKind classifies graph and document validation findings.
type DiagnosticKind string

const (
	DiagnosticOrphanDocument  DiagnosticKind = "orphan_document"
	DiagnosticBrokenWikiLink  DiagnosticKind = "broken_wiki_link"
	DiagnosticBrokenRelation  DiagnosticKind = "broken_relation"
	DiagnosticInvalidFilename DiagnosticKind = "invalid_filename"
	DiagnosticInvalidDocument DiagnosticKind = "invalid_document"
)

// DiagnosticSeverity indicates warning vs error severity.
type DiagnosticSeverity string

const (
	SeverityWarning DiagnosticSeverity = "warning"
	SeverityError   DiagnosticSeverity = "error"
)

// ProjectSummary identifies the project owning a ContextAtlasSnapshot.
type ProjectSummary struct {
	ID          int64  `json:"id"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	AccentColor string `json:"accentColor,omitempty"`
}

// RawDocument is an in-memory representation of an unparsed context file.
type RawDocument struct {
	Filename string `json:"filename"`
	Content  string `json:"content"`
}

// EvidenceItem represents a structured factual reference (issue, PR, file, commit, ADR)
// and formats cleanly into a canonical string for Document.Evidence.
type EvidenceItem struct {
	Type    string `json:"type,omitempty"`
	Ref     string `json:"ref,omitempty"`
	Label   string `json:"label,omitempty"`
	URL     string `json:"url,omitempty"`
	Summary string `json:"summary,omitempty"`
}

// String renders a structured EvidenceItem into a compact canonical evidence string.
func (e EvidenceItem) String() string {
	ref := strings.TrimSpace(e.Ref)
	typ := strings.TrimSpace(e.Type)
	label := strings.TrimSpace(e.Label)
	url := strings.TrimSpace(e.URL)
	summary := strings.TrimSpace(e.Summary)

	primary := ref
	if primary == "" {
		primary = url
	}
	if primary == "" {
		primary = label
	}
	if primary == "" {
		return summary
	}
	if typ != "" && !strings.HasPrefix(strings.ToLower(primary), strings.ToLower(typ)+":") {
		primary = typ + ":" + primary
	}
	if summary != "" && summary != primary {
		return primary + " (" + summary + ")"
	}
	if label != "" && label != primary && label != ref {
		return primary + " (" + label + ")"
	}
	return primary
}

// Frontmatter holds parsed YAML frontmatter metadata for a context document.
type Frontmatter struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Summary       string   `json:"summary,omitempty"`
	Category      string   `json:"category"`
	Status        string   `json:"status"`
	Format        string   `json:"format"`
	Tags          []string `json:"tags"`
	Evidence      []string `json:"evidence"`
	CreatedByName string   `json:"createdByName,omitempty"`
	UpdatedByName string   `json:"updatedByName,omitempty"`
	CreatedAt     string   `json:"createdAt,omitempty"`
	UpdatedAt     string   `json:"updatedAt,omitempty"`
}

// Document is a validated context document with extracted links and ER entities.
type Document struct {
	Filename      string             `json:"filename,omitempty"`
	ID            string             `json:"id"`
	Title         string             `json:"title"`
	Summary       string             `json:"summary,omitempty"`
	Category      string             `json:"category"`
	Status        string             `json:"status"`
	Format        string             `json:"format"`
	Tags          []string           `json:"tags"`
	Evidence      []string           `json:"evidence"`
	CreatedByName string             `json:"createdByName,omitempty"`
	UpdatedByName string             `json:"updatedByName,omitempty"`
	CreatedAt     string             `json:"createdAt,omitempty"`
	UpdatedAt     string             `json:"updatedAt,omitempty"`
	Body          string             `json:"body"`
	WikiLinks     []string           `json:"wikiLinks"`
	Entities      []EntityDefinition `json:"entities"`
}

// EntityField describes a column or attribute on an ER entity.
type EntityField struct {
	Name        string `json:"name"`
	LogicalName string `json:"logicalName,omitempty"`
	Type        string `json:"type,omitempty"`
	Key         string `json:"key,omitempty"`
	Nullable    bool   `json:"nullable"`
	References  string `json:"references,omitempty"`
	Description string `json:"description,omitempty"`
}

// EntityRelation describes an explicit outgoing relation on an ER entity.
type EntityRelation struct {
	To          string `json:"to"`
	Label       string `json:"label,omitempty"`
	Cardinality string `json:"cardinality,omitempty"`
}

// EntityDefinition is an ER entity extracted from a ```er code block.
type EntityDefinition struct {
	Name        string           `json:"name"`
	Kind        EntityKind       `json:"kind"`
	Layer       EntityLayer      `json:"layer"`
	LogicalName string           `json:"logicalName,omitempty"`
	Summary     string           `json:"summary,omitempty"`
	DocID       string           `json:"docId"`
	Fields      []EntityField    `json:"fields"`
	Relations   []EntityRelation `json:"relations"`
}

// PositionedEntity is an EntityDefinition with deterministic 2D canvas geometry.
type PositionedEntity struct {
	Name        string           `json:"name"`
	Kind        EntityKind       `json:"kind"`
	Layer       EntityLayer      `json:"layer"`
	LogicalName string           `json:"logicalName,omitempty"`
	Summary     string           `json:"summary,omitempty"`
	DocID       string           `json:"docId"`
	Fields      []EntityField    `json:"fields"`
	Relations   []EntityRelation `json:"relations"`
	X           float64          `json:"x"`
	Y           float64          `json:"y"`
	Width       float64          `json:"width"`
	Height      float64          `json:"height"`
	Column      int              `json:"column"`
	Row         int              `json:"row"`
}

// AtlasEdge represents a resolved, cross-layer, or broken relation between entities.
type AtlasEdge struct {
	ID          string      `json:"id"`
	From        string      `json:"from"`
	To          string      `json:"to"`
	Label       string      `json:"label"`
	Cardinality string      `json:"cardinality,omitempty"`
	Broken      bool        `json:"broken"`
	CrossLayer  bool        `json:"crossLayer"`
	FromLayer   EntityLayer `json:"fromLayer,omitempty"`
	ToLayer     EntityLayer `json:"toLayer,omitempty"`
	FromDocID   string      `json:"fromDocId"`
	ToDocID     string      `json:"toDocId,omitempty"`
}

// CanvasSize defines the computed bounding canvas for an ER diagram.
type CanvasSize struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// AtlasLayerGraph holds the independently laid-out entities and intra-layer edges for one layer.
type AtlasLayerGraph struct {
	Layer    EntityLayer        `json:"layer"`
	Entities []PositionedEntity `json:"entities"`
	Edges    []AtlasEdge        `json:"edges"`
	Canvas   CanvasSize         `json:"canvas"`
}

// AtlasLayers groups the independent data and system ER layers.
type AtlasLayers struct {
	Data   AtlasLayerGraph `json:"data"`
	System AtlasLayerGraph `json:"system"`
}

// AtlasDiagnostic records a validation warning or error discovered during atlas construction.
type AtlasDiagnostic struct {
	Kind     DiagnosticKind     `json:"kind"`
	Severity DiagnosticSeverity `json:"severity"`
	Message  string             `json:"message"`
	DocID    string             `json:"docId,omitempty"`
	Target   string             `json:"target,omitempty"`
}

// AtlasGraph matches the Section 5.1 ER 2-layer separation contract.
type AtlasGraph struct {
	Entities        []PositionedEntity  `json:"entities"`
	Edges           []AtlasEdge         `json:"edges"`
	Layers          AtlasLayers         `json:"layers"`
	BacklinksByDoc  map[string][]string `json:"backlinksByDoc"`
	ConnectedDocIDs map[string][]string `json:"connectedDocIds"`
	Diagnostics     []AtlasDiagnostic   `json:"diagnostics"`
	Canvas          CanvasSize          `json:"canvas"`
}

// AtlasResult is the complete pure output of BuildAtlas and BuildAtlasFromDocuments.
type AtlasResult struct {
	Documents []Document        `json:"documents"`
	Atlas     AtlasGraph        `json:"atlas"`
	Warnings  []AtlasDiagnostic `json:"warnings"`
}

// ContextAtlasSnapshot matches the Section 5.1 boundary contract shared by
// JSON API, Inertia props, MCP tools, and T3 inline HTML rendering.
type ContextAtlasSnapshot struct {
	Project     ProjectSummary    `json:"project"`
	Documents   []Document        `json:"documents"`
	Atlas       AtlasGraph        `json:"atlas"`
	Warnings    []AtlasDiagnostic `json:"warnings"`
	GeneratedAt string            `json:"generatedAt"`
}

// Snapshot wraps an AtlasResult with project metadata and a caller-supplied timestamp.
func (r AtlasResult) Snapshot(project ProjectSummary, generatedAt string) ContextAtlasSnapshot {
	docs := r.Documents
	if docs == nil {
		docs = []Document{}
	}
	warnings := r.Warnings
	if warnings == nil {
		warnings = []AtlasDiagnostic{}
	}
	return ContextAtlasSnapshot{
		Project:     project,
		Documents:   docs,
		Atlas:       r.Atlas,
		Warnings:    warnings,
		GeneratedAt: generatedAt,
	}
}
