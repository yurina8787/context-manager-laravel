package atlas

import (
	"encoding/json"
	"fmt"
	"strings"
)

type rawEREntity struct {
	Name        string           `json:"name"`
	Kind        string           `json:"kind"`
	LogicalName string           `json:"logicalName"`
	Summary     string           `json:"summary"`
	Fields      []EntityField    `json:"fields"`
	Relations   []EntityRelation `json:"relations"`
}

// ExtractERBlocks scans Markdown fenced code blocks tagged "er" and parses
// both JSON array ([...]) and single JSON object ({...}) payloads.
func ExtractERBlocks(body string, docID string) ([]EntityDefinition, []AtlasDiagnostic) {
	lines := strings.Split(normalizeNewlines(body), "\n")
	entities := []EntityDefinition{}
	diagnostics := []AtlasDiagnostic{}

	inFence := false
	var fenceChar byte
	fenceLen := 0
	isERBlock := false
	var blockLines []string

	for _, line := range lines {
		if !inFence {
			ch, length, info, ok := parseFenceOpen(line)
			if ok {
				inFence = true
				fenceChar = ch
				fenceLen = length
				lang := ""
				if fields := strings.Fields(info); len(fields) > 0 {
					lang = strings.ToLower(fields[0])
				}
				isERBlock = (lang == "er")
				blockLines = blockLines[:0]
			}
			continue
		}

		if isFenceClose(line, fenceChar, fenceLen) {
			if isERBlock {
				parsed, diags := parseERBlockJSON(strings.Join(blockLines, "\n"), docID)
				entities = append(entities, parsed...)
				diagnostics = append(diagnostics, diags...)
			}
			inFence = false
			fenceChar = 0
			fenceLen = 0
			isERBlock = false
			blockLines = blockLines[:0]
			continue
		}

		if isERBlock {
			blockLines = append(blockLines, line)
		}
	}

	if inFence && isERBlock {
		diagnostics = append(diagnostics, AtlasDiagnostic{
			Kind:     DiagnosticInvalidDocument,
			Severity: SeverityError,
			DocID:    docID,
			Message:  "unclosed er code block",
		})
	}

	return entities, diagnostics
}

func parseERBlockJSON(raw string, docID string) ([]EntityDefinition, []AtlasDiagnostic) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, []AtlasDiagnostic{{
			Kind:     DiagnosticInvalidDocument,
			Severity: SeverityError,
			DocID:    docID,
			Message:  "empty er JSON block",
		}}
	}

	var rawEntities []rawEREntity
	switch trimmed[0] {
	case '[':
		if err := json.Unmarshal([]byte(trimmed), &rawEntities); err != nil {
			return nil, []AtlasDiagnostic{{
				Kind:     DiagnosticInvalidDocument,
				Severity: SeverityError,
				DocID:    docID,
				Message:  fmt.Sprintf("invalid er JSON array: %v", err),
			}}
		}
	case '{':
		var single rawEREntity
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return nil, []AtlasDiagnostic{{
				Kind:     DiagnosticInvalidDocument,
				Severity: SeverityError,
				DocID:    docID,
				Message:  fmt.Sprintf("invalid er JSON object: %v", err),
			}}
		}
		rawEntities = []rawEREntity{single}
	default:
		return nil, []AtlasDiagnostic{{
			Kind:     DiagnosticInvalidDocument,
			Severity: SeverityError,
			DocID:    docID,
			Message:  "er block must contain a JSON object or JSON array",
		}}
	}

	out := make([]EntityDefinition, 0, len(rawEntities))
	var diags []AtlasDiagnostic
	for idx, item := range rawEntities {
		entity, err := validateRawEntity(item, docID)
		if err != nil {
			diags = append(diags, AtlasDiagnostic{
				Kind:     DiagnosticInvalidDocument,
				Severity: SeverityError,
				DocID:    docID,
				Target:   strings.TrimSpace(item.Name),
				Message:  fmt.Sprintf("invalid er entity at index %d: %v", idx, err),
			})
			continue
		}
		out = append(out, entity)
	}
	return out, diags
}

func validateRawEntity(raw rawEREntity, docID string) (EntityDefinition, error) {
	name := strings.TrimSpace(raw.Name)
	if name == "" {
		return EntityDefinition{}, fmt.Errorf("entity name is required")
	}
	kind := EntityKind(strings.TrimSpace(raw.Kind))
	layer, ok := LayerForKind(kind)
	if !ok {
		return EntityDefinition{}, fmt.Errorf("unsupported entity kind %q (expected table, view, service, or stream)", raw.Kind)
	}

	fields := make([]EntityField, 0, len(raw.Fields))
	for i, f := range raw.Fields {
		f.Name = strings.TrimSpace(f.Name)
		if f.Name == "" {
			return EntityDefinition{}, fmt.Errorf("field[%d] name is required on entity %q", i, name)
		}
		f.LogicalName = strings.TrimSpace(f.LogicalName)
		f.Type = strings.TrimSpace(f.Type)
		f.Key = strings.TrimSpace(f.Key)
		if f.Key == "" {
			f.Key = "none"
		}
		f.References = strings.TrimSpace(f.References)
		f.Description = strings.TrimSpace(f.Description)
		fields = append(fields, f)
	}

	relations := make([]EntityRelation, 0, len(raw.Relations))
	for i, r := range raw.Relations {
		r.To = strings.TrimSpace(r.To)
		if r.To == "" {
			return EntityDefinition{}, fmt.Errorf("relation[%d] target 'to' is required on entity %q", i, name)
		}
		r.Label = strings.TrimSpace(r.Label)
		r.Cardinality = strings.TrimSpace(r.Cardinality)
		relations = append(relations, r)
	}

	return EntityDefinition{
		Name:        name,
		Kind:        kind,
		Layer:       layer,
		LogicalName: strings.TrimSpace(raw.LogicalName),
		Summary:     strings.TrimSpace(raw.Summary),
		DocID:       docID,
		Fields:      fields,
		Relations:   relations,
	}, nil
}

// parseFenceOpen detects a CommonMark fenced code block opening (0-3 leading spaces, 3+ ` or ~).
func parseFenceOpen(line string) (byte, int, string, bool) {
	spaces := 0
	for spaces < len(line) && line[spaces] == ' ' && spaces < 4 {
		spaces++
	}
	if spaces > 3 || spaces >= len(line) {
		return 0, 0, "", false
	}
	ch := line[spaces]
	if ch != '`' && ch != '~' {
		return 0, 0, "", false
	}
	n := 0
	for spaces+n < len(line) && line[spaces+n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, "", false
	}
	info := strings.TrimSpace(line[spaces+n:])
	// Per CommonMark, backtick fence info strings cannot contain backticks.
	if ch == '`' && strings.ContainsRune(info, '`') {
		return 0, 0, "", false
	}
	return ch, n, info, true
}

// isFenceClose detects a CommonMark closing fence matching the opening char and minimum length.
func isFenceClose(line string, fenceChar byte, fenceLen int) bool {
	spaces := 0
	for spaces < len(line) && line[spaces] == ' ' && spaces < 4 {
		spaces++
	}
	if spaces > 3 || spaces >= len(line) {
		return false
	}
	if line[spaces] != fenceChar {
		return false
	}
	n := 0
	for spaces+n < len(line) && line[spaces+n] == fenceChar {
		n++
	}
	if n < fenceLen {
		return false
	}
	return strings.Trim(line[spaces+n:], " \t") == ""
}
