package atlas

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
)

const (
	minCanvasWidth  = 680.0
	minCanvasHeight = 400.0
	cardWidth       = 260.0
	cardHeaderH     = 56.0
	cardRowH        = 24.0
	cardFooterPad   = 20.0
	minCardHeight   = 96.0
	canvasPadX      = 48.0
	canvasPadY      = 48.0
	columnGap       = 96.0
	rowGap          = 40.0
)

// BuildAtlas parses in-memory context files and builds a deterministic
// 2-layer ER atlas graph, backlink index, and diagnostics report.
func BuildAtlas(raws []RawDocument) AtlasResult {
	sortedInputs := make([]RawDocument, len(raws))
	copy(sortedInputs, raws)
	slices.SortFunc(sortedInputs, func(a, b RawDocument) int {
		if c := cmp.Compare(a.Filename, b.Filename); c != 0 {
			return c
		}
		return cmp.Compare(a.Content, b.Content)
	})

	docs := make([]Document, 0, len(sortedInputs))
	docByID := make(map[string]Document, len(sortedInputs))
	diagnostics := []AtlasDiagnostic{}
	warnings := []AtlasDiagnostic{}

	addLoadDiag := func(d AtlasDiagnostic) {
		diagnostics = append(diagnostics, d)
		warnings = append(warnings, d)
	}

	for _, raw := range sortedInputs {
		var stem string
		if raw.Filename != "" {
			var err error
			stem, err = ValidateFilename(raw.Filename)
			if err != nil {
				addLoadDiag(AtlasDiagnostic{
					Kind:     DiagnosticInvalidFilename,
					Severity: SeverityWarning,
					Target:   raw.Filename,
					Message:  err.Error(),
				})
				continue
			}
		}

		fm, body, err := ParseFrontmatter(raw.Content)
		if err != nil {
			addLoadDiag(AtlasDiagnostic{
				Kind:     DiagnosticInvalidDocument,
				Severity: SeverityError,
				DocID:    stem,
				Target:   raw.Filename,
				Message:  err.Error(),
			})
			continue
		}

		if stem != "" && fm.ID != stem {
			addLoadDiag(AtlasDiagnostic{
				Kind:     DiagnosticInvalidDocument,
				Severity: SeverityError,
				DocID:    fm.ID,
				Target:   raw.Filename,
				Message:  fmt.Sprintf("frontmatter id %q does not match filename stem %q", fm.ID, stem),
			})
			continue
		}

		if _, exists := docByID[fm.ID]; exists {
			addLoadDiag(AtlasDiagnostic{
				Kind:     DiagnosticInvalidDocument,
				Severity: SeverityError,
				DocID:    fm.ID,
				Target:   raw.Filename,
				Message:  fmt.Sprintf("duplicate document id %q", fm.ID),
			})
			continue
		}

		wikiLinks := []string{}
		entities := []EntityDefinition{}
		if fm.Format == FormatMarkdown {
			wikiLinks = ExtractWikiLinks(body)
			extracted, erDiags := ExtractERBlocks(body, fm.ID)
			entities = extracted
			for _, d := range erDiags {
				addLoadDiag(d)
			}
		}

		doc := Document{
			Filename:      raw.Filename,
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
			WikiLinks:     wikiLinks,
			Entities:      entities,
		}
		docs = append(docs, doc)
		docByID[doc.ID] = doc
	}

	return buildAtlasGraph(docs, diagnostics, warnings)
}

// BuildAtlasFromDocuments constructs the deterministic 2-layer ER atlas graph
// directly from pre-parsed Document records (for example DB-backed documents),
// without requiring YAML frontmatter serialization/re-parsing.
func BuildAtlasFromDocuments(docs []Document) AtlasResult {
	sortedInputs := make([]Document, len(docs))
	copy(sortedInputs, docs)
	slices.SortFunc(sortedInputs, func(a, b Document) int {
		if c := cmp.Compare(a.ID, b.ID); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Filename, b.Filename); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Title, b.Title); c != 0 {
			return c
		}
		return cmp.Compare(a.Body, b.Body)
	})

	validDocs := make([]Document, 0, len(sortedInputs))
	seenID := make(map[string]bool, len(sortedInputs))
	diagnostics := []AtlasDiagnostic{}
	warnings := []AtlasDiagnostic{}

	addLoadDiag := func(d AtlasDiagnostic) {
		diagnostics = append(diagnostics, d)
		warnings = append(warnings, d)
	}

	for _, in := range sortedInputs {
		id := strings.TrimSpace(in.ID)
		if !IsValidDocumentID(id) {
			addLoadDiag(AtlasDiagnostic{
				Kind:     DiagnosticInvalidDocument,
				Severity: SeverityError,
				DocID:    id,
				Target:   in.Filename,
				Message:  fmt.Sprintf("invalid document id %q", in.ID),
			})
			continue
		}
		if seenID[id] {
			addLoadDiag(AtlasDiagnostic{
				Kind:     DiagnosticInvalidDocument,
				Severity: SeverityError,
				DocID:    id,
				Target:   in.Filename,
				Message:  fmt.Sprintf("duplicate document id %q", id),
			})
			continue
		}

		format := strings.TrimSpace(in.Format)
		if format == "" {
			format = FormatMarkdown
		}
		if !IsValidFormat(format) {
			addLoadDiag(AtlasDiagnostic{
				Kind:     DiagnosticInvalidDocument,
				Severity: SeverityError,
				DocID:    id,
				Target:   in.Filename,
				Message:  fmt.Sprintf("invalid document format %q", format),
			})
			continue
		}

		body := normalizeNewlines(in.Body)
		wikiLinks := []string{}
		entities := []EntityDefinition{}
		if format == FormatMarkdown {
			wikiLinks = ExtractWikiLinks(body)
			extracted, erDiags := ExtractERBlocks(body, id)
			entities = extracted
			for _, d := range erDiags {
				addLoadDiag(d)
			}
			// Allow pre-constructed EntityDefinitions when no Markdown body is supplied.
			if body == "" && len(in.Entities) > 0 {
				for _, e := range in.Entities {
					layer, ok := LayerForKind(e.Kind)
					if !ok {
						addLoadDiag(AtlasDiagnostic{
							Kind:     DiagnosticInvalidDocument,
							Severity: SeverityError,
							DocID:    id,
							Target:   e.Name,
							Message:  fmt.Sprintf("unsupported entity kind %q", e.Kind),
						})
						continue
					}
					e.Layer = layer
					e.DocID = id
					if e.Fields == nil {
						e.Fields = []EntityField{}
					}
					if e.Relations == nil {
						e.Relations = []EntityRelation{}
					}
					entities = append(entities, e)
				}
			}
		}

		doc := Document{
			Filename:      in.Filename,
			ID:            id,
			Title:         strings.TrimSpace(in.Title),
			Summary:       strings.TrimSpace(in.Summary),
			Category:      strings.TrimSpace(in.Category),
			Status:        strings.TrimSpace(in.Status),
			Format:        format,
			Tags:          cloneNonNilStrings(in.Tags),
			Evidence:      cloneNonNilStrings(in.Evidence),
			CreatedByName: strings.TrimSpace(in.CreatedByName),
			UpdatedByName: strings.TrimSpace(in.UpdatedByName),
			CreatedAt:     strings.TrimSpace(in.CreatedAt),
			UpdatedAt:     strings.TrimSpace(in.UpdatedAt),
			Body:          body,
			WikiLinks:     wikiLinks,
			Entities:      entities,
		}
		seenID[id] = true
		validDocs = append(validDocs, doc)
	}

	return buildAtlasGraph(validDocs, diagnostics, warnings)
}

func cloneNonNilStrings(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

func buildAtlasGraph(docs []Document, diagnostics []AtlasDiagnostic, warnings []AtlasDiagnostic) AtlasResult {
	slices.SortFunc(docs, func(a, b Document) int {
		return cmp.Compare(a.ID, b.ID)
	})

	// Build global entity registry deterministically from sorted documents.
	entityByName := make(map[string]EntityDefinition)
	allEntities := []EntityDefinition{}
	for _, doc := range docs {
		for _, entity := range doc.Entities {
			if existing, exists := entityByName[entity.Name]; exists {
				d := AtlasDiagnostic{
					Kind:     DiagnosticInvalidDocument,
					Severity: SeverityError,
					DocID:    doc.ID,
					Target:   entity.Name,
					Message:  fmt.Sprintf("duplicate entity %q already defined in %q", entity.Name, existing.DocID),
				}
				diagnostics = append(diagnostics, d)
				warnings = append(warnings, d)
				continue
			}
			entityByName[entity.Name] = entity
			allEntities = append(allEntities, entity)
		}
	}
	slices.SortFunc(allEntities, func(a, b EntityDefinition) int {
		return cmp.Compare(a.Name, b.Name)
	})

	// Resolve all explicit relations and non-duplicate FK references.
	edges, relDiags := resolveAllEdges(allEntities, entityByName)
	diagnostics = append(diagnostics, relDiags...)

	// Partition entities and intra-layer edges cleanly into data and system layers.
	dataEntities := []EntityDefinition{}
	systemEntities := []EntityDefinition{}
	for _, entity := range allEntities {
		switch entity.Layer {
		case LayerData:
			dataEntities = append(dataEntities, entity)
		case LayerSystem:
			systemEntities = append(systemEntities, entity)
		}
	}

	dataEdges := []AtlasEdge{}
	systemEdges := []AtlasEdge{}
	resolvedEdges := []AtlasEdge{}
	for _, edge := range edges {
		if edge.Broken {
			continue
		}
		resolvedEdges = append(resolvedEdges, edge)
		if edge.CrossLayer {
			continue
		}
		switch edge.FromLayer {
		case LayerData:
			dataEdges = append(dataEdges, edge)
		case LayerSystem:
			systemEdges = append(systemEdges, edge)
		}
	}

	// Compute independent deterministic 2D layouts per layer.
	dataLayer := layoutLayer(LayerData, dataEntities, dataEdges)
	systemLayer := layoutLayer(LayerSystem, systemEntities, systemEdges)
	combinedEntities, combinedCanvas := layoutEntities(allEntities, resolvedEdges)

	// Build backlinks, connected doc IDs, broken wiki-link diagnostics, and orphan diagnostics.
	backlinksByDoc, connectedDocIDs, linkDiags := BuildLinkIndex(docs, resolvedEdges)
	diagnostics = append(diagnostics, linkDiags...)

	sortDiagnostics(diagnostics)
	sortDiagnostics(warnings)

	return AtlasResult{
		Documents: docs,
		Warnings:  warnings,
		Atlas: AtlasGraph{
			Entities: combinedEntities,
			Edges:    edges,
			Layers: AtlasLayers{
				Data:   dataLayer,
				System: systemLayer,
			},
			BacklinksByDoc:  backlinksByDoc,
			ConnectedDocIDs: connectedDocIDs,
			Diagnostics:     diagnostics,
			Canvas:          combinedCanvas,
		},
	}
}

func resolveAllEdges(entities []EntityDefinition, entityByName map[string]EntityDefinition) ([]AtlasEdge, []AtlasDiagnostic) {
	edges := []AtlasEdge{}
	diagnostics := []AtlasDiagnostic{}

	for _, entity := range entities {
		explicitTargets := make(map[string]bool)

		rels := make([]EntityRelation, len(entity.Relations))
		copy(rels, entity.Relations)
		slices.SortFunc(rels, func(a, b EntityRelation) int {
			if c := cmp.Compare(a.To, b.To); c != 0 {
				return c
			}
			if c := cmp.Compare(a.Label, b.Label); c != 0 {
				return c
			}
			return cmp.Compare(a.Cardinality, b.Cardinality)
		})

		for _, rel := range rels {
			explicitTargets[rel.To] = true
			label := rel.Label
			if label == "" {
				label = "relates_to"
			}
			edge, diag := buildEdge(entity, rel.To, label, rel.Cardinality, entityByName)
			edges = append(edges, edge)
			if diag != nil {
				diagnostics = append(diagnostics, *diag)
			}
		}

		// Also validate/synthesize edges for FK references not already covered by explicit relations.
		seenFK := make(map[string]bool)
		for _, field := range entity.Fields {
			if field.References == "" {
				continue
			}
			refEntity := parseReferenceEntity(field.References)
			if refEntity == "" || explicitTargets[refEntity] {
				continue
			}
			fkKey := refEntity + ":" + field.Name
			if seenFK[fkKey] {
				continue
			}
			seenFK[fkKey] = true

			edge, diag := buildEdge(entity, refEntity, field.Name, "N:1", entityByName)
			edges = append(edges, edge)
			if diag != nil {
				diagnostics = append(diagnostics, *diag)
			}
		}
	}

	slices.SortFunc(edges, func(a, b AtlasEdge) int {
		if c := cmp.Compare(a.From, b.From); c != 0 {
			return c
		}
		if c := cmp.Compare(a.To, b.To); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Label, b.Label); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Cardinality, b.Cardinality); c != 0 {
			return c
		}
		return cmp.Compare(a.FromDocID, b.FromDocID)
	})

	idCounts := make(map[string]int, len(edges))
	for i := range edges {
		baseID := fmt.Sprintf("%s->%s:%s", edges[i].From, edges[i].To, edges[i].Label)
		idCounts[baseID]++
		if idCounts[baseID] == 1 {
			edges[i].ID = baseID
		} else {
			edges[i].ID = fmt.Sprintf("%s#%d", baseID, idCounts[baseID])
		}
	}

	return edges, diagnostics
}

func buildEdge(from EntityDefinition, targetName, label, cardinality string, entityByName map[string]EntityDefinition) (AtlasEdge, *AtlasDiagnostic) {
	edge := AtlasEdge{
		From:        from.Name,
		To:          targetName,
		Label:       label,
		Cardinality: cardinality,
		FromLayer:   from.Layer,
		FromDocID:   from.DocID,
	}

	target, exists := entityByName[targetName]
	if !exists {
		edge.Broken = true
		edge.CrossLayer = false
		return edge, &AtlasDiagnostic{
			Kind:     DiagnosticBrokenRelation,
			Severity: SeverityError,
			DocID:    from.DocID,
			Target:   targetName,
			Message:  fmt.Sprintf("entity %q references undefined entity %q", from.Name, targetName),
		}
	}

	edge.Broken = false
	edge.ToLayer = target.Layer
	edge.ToDocID = target.DocID
	edge.CrossLayer = (from.Layer != target.Layer)
	return edge, nil
}

func parseReferenceEntity(ref string) string {
	ref = strings.TrimSpace(ref)
	if dot := strings.IndexByte(ref, '.'); dot != -1 {
		ref = ref[:dot]
	}
	return strings.TrimSpace(ref)
}

func layoutLayer(layer EntityLayer, entities []EntityDefinition, intraEdges []AtlasEdge) AtlasLayerGraph {
	positioned, canvas := layoutEntities(entities, intraEdges)
	edgesCopy := make([]AtlasEdge, len(intraEdges))
	copy(edgesCopy, intraEdges)
	return AtlasLayerGraph{
		Layer:    layer,
		Entities: positioned,
		Edges:    edgesCopy,
		Canvas:   canvas,
	}
}

// layoutEntities computes deterministic, non-overlapping 2D coordinates solely from
// the supplied entities and edges (ignoring any external layers or cross-layer edges).
func layoutEntities(entities []EntityDefinition, edges []AtlasEdge) ([]PositionedEntity, CanvasSize) {
	if len(entities) == 0 {
		return []PositionedEntity{}, CanvasSize{Width: minCanvasWidth, Height: minCanvasHeight}
	}

	sorted := make([]EntityDefinition, len(entities))
	copy(sorted, entities)
	slices.SortFunc(sorted, func(a, b EntityDefinition) int {
		return cmp.Compare(a.Name, b.Name)
	})

	present := make(map[string]bool, len(sorted))
	for _, e := range sorted {
		present[e.Name] = true
	}

	outgoingSet := make(map[string]map[string]bool, len(sorted))
	incomingSet := make(map[string]map[string]bool, len(sorted))
	undirectedSet := make(map[string]map[string]bool, len(sorted))
	for _, e := range sorted {
		outgoingSet[e.Name] = make(map[string]bool)
		incomingSet[e.Name] = make(map[string]bool)
		undirectedSet[e.Name] = make(map[string]bool)
	}

	for _, edge := range edges {
		if edge.Broken || edge.From == edge.To {
			continue
		}
		if !present[edge.From] || !present[edge.To] {
			continue
		}
		outgoingSet[edge.From][edge.To] = true
		incomingSet[edge.To][edge.From] = true
		undirectedSet[edge.From][edge.To] = true
		undirectedSet[edge.To][edge.From] = true
	}

	outgoing := make(map[string][]string, len(sorted))
	undirected := make(map[string][]string, len(sorted))
	inDeg := make(map[string]int, len(sorted))
	outDeg := make(map[string]int, len(sorted))
	totalDeg := make(map[string]int, len(sorted))

	for _, e := range sorted {
		outList := sortedKeys(outgoingSet[e.Name])
		undirList := sortedKeys(undirectedSet[e.Name])
		outgoing[e.Name] = outList
		undirected[e.Name] = undirList
		outDeg[e.Name] = len(outList)
		inDeg[e.Name] = len(incomingSet[e.Name])
		totalDeg[e.Name] = outDeg[e.Name] + inDeg[e.Name]
	}

	// Assign deterministic columns per weakly connected component via cycle-safe BFS.
	colOf := make(map[string]int, len(sorted))
	visited := make(map[string]bool, len(sorted))

	for _, e := range sorted {
		if visited[e.Name] {
			continue
		}
		comp := collectComponent(e.Name, undirected, visited)

		var roots []string
		for _, name := range comp {
			if inDeg[name] == 0 {
				roots = append(roots, name)
			}
		}
		if len(roots) == 0 {
			best := comp[0]
			for _, name := range comp[1:] {
				if isBetterRoot(name, best, outDeg, inDeg, totalDeg) {
					best = name
				}
			}
			roots = []string{best}
		} else {
			slices.SortFunc(roots, func(a, b string) int {
				if outDeg[a] != outDeg[b] {
					return cmp.Compare(outDeg[b], outDeg[a])
				}
				return cmp.Compare(a, b)
			})
		}

		assigned := make(map[string]bool, len(comp))
		queue := make([]string, 0, len(comp))
		for _, r := range roots {
			colOf[r] = 0
			assigned[r] = true
			queue = append(queue, r)
		}

		for len(queue) > 0 {
			curr := queue[0]
			queue = queue[1:]
			nextCol := colOf[curr] + 1

			for _, next := range outgoing[curr] {
				if !assigned[next] {
					colOf[next] = nextCol
					assigned[next] = true
					queue = append(queue, next)
				}
			}
		}

		// Handle any nodes in the component only reachable via reverse edges from roots.
		for len(assigned) < len(comp) {
			progressed := false
			for _, name := range comp {
				if assigned[name] {
					continue
				}
				for _, neighbor := range undirected[name] {
					if assigned[neighbor] {
						colOf[name] = colOf[neighbor] + 1
						assigned[name] = true
						progressed = true
						break
					}
				}
			}
			if !progressed {
				for _, name := range comp {
					if !assigned[name] {
						colOf[name] = 0
						assigned[name] = true
					}
				}
			}
		}
	}

	maxCol := 0
	cols := make(map[int][]EntityDefinition)
	for _, e := range sorted {
		c := colOf[e.Name]
		if c > maxCol {
			maxCol = c
		}
		cols[c] = append(cols[c], e)
	}

	positioned := make([]PositionedEntity, 0, len(sorted))
	maxRight := 0.0
	maxBottom := 0.0

	for c := 0; c <= maxCol; c++ {
		colEntities := cols[c]
		if len(colEntities) == 0 {
			continue
		}
		slices.SortFunc(colEntities, func(a, b EntityDefinition) int {
			if totalDeg[a.Name] != totalDeg[b.Name] {
				return cmp.Compare(totalDeg[b.Name], totalDeg[a.Name])
			}
			return cmp.Compare(a.Name, b.Name)
		})

		x := canvasPadX + float64(c)*(cardWidth+columnGap)
		y := canvasPadY
		for rowIdx, e := range colEntities {
			h := computeCardHeight(len(e.Fields))
			pe := PositionedEntity{
				Name:        e.Name,
				Kind:        e.Kind,
				Layer:       e.Layer,
				LogicalName: e.LogicalName,
				Summary:     e.Summary,
				DocID:       e.DocID,
				Fields:      e.Fields,
				Relations:   e.Relations,
				X:           x,
				Y:           y,
				Width:       cardWidth,
				Height:      h,
				Column:      c,
				Row:         rowIdx,
			}
			positioned = append(positioned, pe)

			if right := x + cardWidth; right > maxRight {
				maxRight = right
			}
			if bottom := y + h; bottom > maxBottom {
				maxBottom = bottom
			}
			y += h + rowGap
		}
	}

	slices.SortFunc(positioned, func(a, b PositionedEntity) int {
		return cmp.Compare(a.Name, b.Name)
	})

	canvas := CanvasSize{
		Width:  math.Max(minCanvasWidth, maxRight+canvasPadX),
		Height: math.Max(minCanvasHeight, maxBottom+canvasPadY),
	}
	return positioned, canvas
}

func computeCardHeight(fieldCount int) float64 {
	h := cardHeaderH + float64(fieldCount)*cardRowH + cardFooterPad
	if h < minCardHeight {
		return minCardHeight
	}
	return h
}

func collectComponent(start string, undirected map[string][]string, visited map[string]bool) []string {
	comp := []string{start}
	visited[start] = true
	for i := 0; i < len(comp); i++ {
		curr := comp[i]
		for _, neighbor := range undirected[curr] {
			if !visited[neighbor] {
				visited[neighbor] = true
				comp = append(comp, neighbor)
			}
		}
	}
	slices.Sort(comp)
	return comp
}

func isBetterRoot(candidate, best string, outDeg, inDeg, totalDeg map[string]int) bool {
	candNet := outDeg[candidate] - inDeg[candidate]
	bestNet := outDeg[best] - inDeg[best]
	if candNet != bestNet {
		return candNet > bestNet
	}
	if outDeg[candidate] != outDeg[best] {
		return outDeg[candidate] > outDeg[best]
	}
	if totalDeg[candidate] != totalDeg[best] {
		return totalDeg[candidate] > totalDeg[best]
	}
	return candidate < best
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func sortDiagnostics(diags []AtlasDiagnostic) {
	slices.SortFunc(diags, func(a, b AtlasDiagnostic) int {
		if sa, sb := severityRank(a.Severity), severityRank(b.Severity); sa != sb {
			return cmp.Compare(sa, sb)
		}
		if c := cmp.Compare(a.Kind, b.Kind); c != 0 {
			return c
		}
		if c := cmp.Compare(a.DocID, b.DocID); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Target, b.Target); c != 0 {
			return c
		}
		return cmp.Compare(a.Message, b.Message)
	})
}

func severityRank(s DiagnosticSeverity) int {
	if s == SeverityError {
		return 0
	}
	return 1
}
