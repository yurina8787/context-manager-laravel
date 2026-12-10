package atlas

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var docIDPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

var validStatuses = map[string]bool{
	"draft":      true,
	"active":     true,
	"deprecated": true,
	"archived":   true,
}

var allowedFactCategories = map[string]bool{
	"spec":         true,
	"decision":     true,
	"architecture": true,
	"guide":        true,
	"reference":    true,
	"skill":        true,
	"usecase":      true,
	"flow":         true,
	"diagram":      true,
	"mockup":       true,
}

var privateMemoCategories = map[string]bool{
	"note":         true,
	"memo":         true,
	"private-note": true,
	"private":      true,
	"scratch":      true,
	"comment":      true,
}

var yamlReservedWords = map[string]bool{
	"true":  true,
	"false": true,
	"yes":   true,
	"no":    true,
	"on":    true,
	"off":   true,
	"null":  true,
	"~":     true,
}

// IsValidDocumentID reports whether id is lowercase kebab-case.
func IsValidDocumentID(id string) bool {
	return docIDPattern.MatchString(id)
}

// IsValidStatus reports whether status is a supported document lifecycle value.
func IsValidStatus(status string) bool {
	return validStatuses[strings.TrimSpace(status)]
}

// IsValidFormat reports whether format is "markdown" or "html".
func IsValidFormat(format string) bool {
	return format == FormatMarkdown || format == FormatHTML
}

// IsPrivateMemoCategory reports whether category represents a private memo
// disallowed for formal fact-based documents.
func IsPrivateMemoCategory(category string) bool {
	return privateMemoCategories[strings.ToLower(strings.TrimSpace(category))]
}

// ValidateFilename validates a context document filename (<id>.md) without touching the OS.
func ValidateFilename(filename string) (string, error) {
	if filename == "" {
		return "", fmt.Errorf("empty filename")
	}
	if strings.Contains(filename, "/") || strings.Contains(filename, "\\") || strings.Contains(filename, "..") {
		return "", fmt.Errorf("filename %q must not contain path separators or traversal", filename)
	}
	if !strings.HasSuffix(filename, ".md") {
		return "", fmt.Errorf("filename %q must end with .md", filename)
	}
	stem := strings.TrimSuffix(filename, ".md")
	if !IsValidDocumentID(stem) {
		return "", fmt.Errorf("filename stem %q must be lowercase kebab-case", stem)
	}
	return stem, nil
}

// ValidateFactDocument checks formal fact-document invariants for reuse by write actions:
// valid ID/title/category/status/format, non-empty factual evidence, and rejection of
// private-memo categories (such as "note").
func ValidateFactDocument(doc Document) []string {
	var errs []string

	if !IsValidDocumentID(strings.TrimSpace(doc.ID)) {
		errs = append(errs, fmt.Sprintf("invalid document id %q: must be lowercase kebab-case", doc.ID))
	}
	if strings.TrimSpace(doc.Title) == "" {
		errs = append(errs, "title is required")
	}

	cat := strings.ToLower(strings.TrimSpace(doc.Category))
	if cat == "" {
		errs = append(errs, "category is required")
	} else if IsPrivateMemoCategory(cat) || !allowedFactCategories[cat] {
		errs = append(errs, fmt.Sprintf("category %q is not allowed for formal fact documents", doc.Category))
	}

	if !IsValidStatus(doc.Status) {
		errs = append(errs, fmt.Sprintf("invalid status %q: expected draft, active, deprecated, or archived", doc.Status))
	}

	if doc.Format != "" && !IsValidFormat(doc.Format) {
		errs = append(errs, fmt.Sprintf("invalid format %q: expected markdown or html", doc.Format))
	}

	hasEvidence := false
	for _, item := range doc.Evidence {
		if strings.TrimSpace(item) != "" {
			hasEvidence = true
			break
		}
	}
	if !hasEvidence {
		errs = append(errs, "evidence is required: formal documents must cite at least one factual source")
	}

	return errs
}

// ParseFrontmatter extracts and validates YAML frontmatter and returns the Markdown/HTML body.
func ParseFrontmatter(content string) (Frontmatter, string, error) {
	normalized := normalizeNewlines(strings.TrimPrefix(content, "\uFEFF"))
	lines := strings.Split(normalized, "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], " \t") != "---" {
		return Frontmatter{}, "", fmt.Errorf("missing opening YAML frontmatter delimiter '---'")
	}

	closingIdx := -1
	for i := 1; i < len(lines); i++ {
		trimmed := strings.TrimRight(lines[i], " \t")
		if trimmed == "---" || trimmed == "..." {
			closingIdx = i
			break
		}
	}
	if closingIdx == -1 {
		return Frontmatter{}, "", fmt.Errorf("unclosed YAML frontmatter block")
	}

	rawFields, err := parseYAMLMapping(lines[1:closingIdx])
	if err != nil {
		return Frontmatter{}, "", err
	}

	fm, err := buildFrontmatter(rawFields)
	if err != nil {
		return Frontmatter{}, "", err
	}

	body := strings.Join(lines[closingIdx+1:], "\n")
	body = strings.TrimPrefix(body, "\n")
	return fm, body, nil
}

// SerializeDocument renders a Document into deterministic unified YAML frontmatter + body
// suitable for Git sync/export and lossless round-tripping for both markdown and html formats.
func SerializeDocument(doc Document) string {
	format := strings.TrimSpace(doc.Format)
	if format == "" {
		format = FormatMarkdown
	}

	var b strings.Builder
	b.WriteString("---\n")
	writeYAMLKeyValue(&b, "id", formatYAMLPlainOrQuoted(doc.ID))
	writeYAMLKeyValue(&b, "title", strconv.Quote(doc.Title))
	if doc.Summary != "" {
		writeYAMLKeyValue(&b, "summary", strconv.Quote(doc.Summary))
	}
	writeYAMLKeyValue(&b, "category", formatYAMLPlainOrQuoted(doc.Category))
	writeYAMLKeyValue(&b, "status", formatYAMLPlainOrQuoted(doc.Status))
	writeYAMLKeyValue(&b, "format", formatYAMLPlainOrQuoted(format))
	writeYAMLStringList(&b, "tags", doc.Tags)
	writeYAMLStringList(&b, "evidence", doc.Evidence)
	if doc.CreatedByName != "" {
		writeYAMLKeyValue(&b, "createdBy", strconv.Quote(doc.CreatedByName))
	}
	if doc.UpdatedByName != "" {
		writeYAMLKeyValue(&b, "updatedBy", strconv.Quote(doc.UpdatedByName))
	}
	if doc.CreatedAt != "" {
		writeYAMLKeyValue(&b, "createdAt", formatYAMLPlainOrQuoted(doc.CreatedAt))
	}
	if doc.UpdatedAt != "" {
		writeYAMLKeyValue(&b, "updatedAt", formatYAMLPlainOrQuoted(doc.UpdatedAt))
	}
	b.WriteString("---\n")

	if doc.Body != "" {
		b.WriteByte('\n')
		b.WriteString(normalizeNewlines(doc.Body))
	}
	return b.String()
}

func writeYAMLKeyValue(b *strings.Builder, key, formattedValue string) {
	b.WriteString(key)
	b.WriteString(": ")
	b.WriteString(formattedValue)
	b.WriteByte('\n')
}

func writeYAMLStringList(b *strings.Builder, key string, items []string) {
	filtered := make([]string, 0, len(items))
	for _, item := range items {
		if item == "" {
			continue
		}
		filtered = append(filtered, item)
	}
	if len(filtered) == 0 {
		b.WriteString(key)
		b.WriteString(": []\n")
		return
	}
	b.WriteString(key)
	b.WriteString(":\n")
	for _, item := range filtered {
		b.WriteString("  - ")
		b.WriteString(formatYAMLPlainOrQuoted(item))
		b.WriteByte('\n')
	}
}

func formatYAMLPlainOrQuoted(s string) string {
	if isSafePlainYAMLScalar(s) {
		return s
	}
	return strconv.Quote(s)
}

func isSafePlainYAMLScalar(s string) bool {
	if s == "" {
		return false
	}
	if strings.TrimSpace(s) != s {
		return false
	}
	if yamlReservedWords[strings.ToLower(s)] {
		return false
	}
	first := s[0]
	if first == '-' || first == '?' || first == ':' || first == ',' || first == '[' || first == ']' ||
		first == '{' || first == '}' || first == '#' || first == '&' || first == '*' || first == '!' ||
		first == '|' || first == '>' || first == '\'' || first == '"' || first == '%' || first == '@' ||
		first == '`' || first == ' ' || first == '\t' {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '\n' || ch == '\r' || ch == '\t' || ch == '"' || ch == '\'' || ch == '\\' ||
			ch == '[' || ch == ']' || ch == '{' || ch == '}' || ch == ',' || ch == '#' {
			return false
		}
		if ch == ':' && (i+1 == len(s) || s[i+1] == ' ' || s[i+1] == '\t') {
			return false
		}
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func buildFrontmatter(fields map[string]any) (Frontmatter, error) {
	fm := Frontmatter{
		ID:            strings.TrimSpace(asString(fields["id"])),
		Title:         strings.TrimSpace(asString(fields["title"])),
		Summary:       strings.TrimSpace(asString(fields["summary"])),
		Category:      strings.TrimSpace(asString(fields["category"])),
		Status:        strings.TrimSpace(asString(fields["status"])),
		CreatedByName: firstNonEmpty(asString(fields["createdBy"]), asString(fields["createdByName"])),
		UpdatedByName: firstNonEmpty(asString(fields["updatedBy"]), asString(fields["updatedByName"])),
		CreatedAt:     strings.TrimSpace(asString(fields["createdAt"])),
		UpdatedAt:     strings.TrimSpace(asString(fields["updatedAt"])),
		Tags:          []string{},
		Evidence:      []string{},
	}

	if !IsValidDocumentID(fm.ID) {
		return Frontmatter{}, fmt.Errorf("invalid or missing frontmatter id %q", fm.ID)
	}
	if fm.Title == "" {
		return Frontmatter{}, fmt.Errorf("missing frontmatter title")
	}
	if fm.Category == "" {
		return Frontmatter{}, fmt.Errorf("missing frontmatter category")
	}
	if !validStatuses[fm.Status] {
		return Frontmatter{}, fmt.Errorf("invalid frontmatter status %q", fm.Status)
	}

	rawFormat := strings.TrimSpace(asString(fields["format"]))
	if rawFormat == "" {
		fm.Format = FormatMarkdown
	} else if IsValidFormat(rawFormat) {
		fm.Format = rawFormat
	} else {
		return Frontmatter{}, fmt.Errorf("invalid frontmatter format %q", rawFormat)
	}

	if rawTags, exists := fields["tags"]; exists && rawTags != nil {
		tags, err := parseStringSlice(rawTags)
		if err != nil {
			return Frontmatter{}, fmt.Errorf("invalid frontmatter tags: %w", err)
		}
		fm.Tags = tags
	}

	if rawEvidence, exists := fields["evidence"]; exists && rawEvidence != nil {
		evidence, err := parseEvidenceList(rawEvidence)
		if err != nil {
			return Frontmatter{}, fmt.Errorf("invalid frontmatter evidence: %w", err)
		}
		fm.Evidence = evidence
	}

	if fm.CreatedByName == "" {
		if rawAuthor, exists := fields["author"]; exists && rawAuthor != nil {
			name, err := parseAuthorName(rawAuthor)
			if err != nil {
				return Frontmatter{}, fmt.Errorf("invalid frontmatter author: %w", err)
			}
			fm.CreatedByName = name
		} else {
			fm.CreatedByName = strings.TrimSpace(asString(fields["authorName"]))
		}
	}

	if fm.CreatedAt != "" {
		if err := validateTimestamp(fm.CreatedAt); err != nil {
			return Frontmatter{}, fmt.Errorf("invalid createdAt %q: %w", fm.CreatedAt, err)
		}
	}
	if fm.UpdatedAt != "" {
		if err := validateTimestamp(fm.UpdatedAt); err != nil {
			return Frontmatter{}, fmt.Errorf("invalid updatedAt %q: %w", fm.UpdatedAt, err)
		}
	}

	return fm, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func validateTimestamp(value string) error {
	formats := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02",
	}
	for _, layout := range formats {
		if _, err := time.Parse(layout, value); err == nil {
			return nil
		}
	}
	return fmt.Errorf("expected RFC3339 or YYYY-MM-DD")
}

func parseStringSlice(v any) ([]string, error) {
	switch val := v.(type) {
	case []any:
		seen := make(map[string]bool, len(val))
		out := make([]string, 0, len(val))
		for _, item := range val {
			s := strings.TrimSpace(asString(item))
			if s == "" || seen[s] {
				continue
			}
			seen[s] = true
			out = append(out, s)
		}
		return out, nil
	case string:
		s := strings.TrimSpace(val)
		if s == "" {
			return []string{}, nil
		}
		return []string{s}, nil
	default:
		return nil, fmt.Errorf("expected array of strings")
	}
}

func parseEvidenceList(v any) ([]string, error) {
	if s, ok := v.(string); ok {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			return []string{}, nil
		}
		return []string{trimmed}, nil
	}
	items, ok := v.([]any)
	if !ok {
		single, err := parseSingleEvidenceString(v)
		if err != nil {
			return nil, err
		}
		return []string{single}, nil
	}
	out := make([]string, 0, len(items))
	for _, raw := range items {
		item, err := parseSingleEvidenceString(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

func parseSingleEvidenceString(v any) (string, error) {
	switch val := v.(type) {
	case string:
		ref := strings.TrimSpace(val)
		if ref == "" {
			return "", fmt.Errorf("empty evidence entry")
		}
		return ref, nil
	case map[string]any:
		item := EvidenceItem{
			Type:    strings.TrimSpace(asString(val["type"])),
			Ref:     strings.TrimSpace(asString(val["ref"])),
			Label:   strings.TrimSpace(asString(val["label"])),
			URL:     strings.TrimSpace(asString(val["url"])),
			Summary: strings.TrimSpace(asString(val["summary"])),
		}
		if item.Ref == "" && item.URL == "" && item.Label == "" {
			return "", fmt.Errorf("evidence object requires ref, url, or label")
		}
		return item.String(), nil
	default:
		return "", fmt.Errorf("unsupported evidence item type")
	}
}

func parseAuthorName(v any) (string, error) {
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val), nil
	case map[string]any:
		name := firstNonEmpty(asString(val["name"]), asString(val["handle"]), asString(val["email"]))
		if name == "" {
			return "", fmt.Errorf("author object requires name, handle, or email")
		}
		return name, nil
	default:
		return "", fmt.Errorf("unsupported author value")
	}
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

// --- Pure Go YAML frontmatter subset parser ---

func parseYAMLMapping(lines []string) (map[string]any, error) {
	result := make(map[string]any)
	i := 0
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			i++
			continue
		}
		indent := countLeadingSpaces(line)
		if indent != 0 {
			return nil, fmt.Errorf("unexpected indentation on frontmatter line %d", i+1)
		}
		key, valPart, ok := splitYAMLKeyValue(trimmed)
		if !ok {
			return nil, fmt.Errorf("invalid YAML syntax on frontmatter line %d: %q", i+1, trimmed)
		}

		if valPart != "" {
			if isYAMLBlockScalarHeader(valPart) {
				val, nextIdx := parseYAMLBlockScalar(lines, i+1, 0, strings.HasPrefix(valPart, ">"))
				result[key] = val
				i = nextIdx
				continue
			}
			val, err := parseYAMLInlineValue(valPart)
			if err != nil {
				return nil, fmt.Errorf("frontmatter key %q: %w", key, err)
			}
			result[key] = val
			i++
			continue
		}

		val, nextIdx, err := parseYAMLNestedBlock(lines, i+1, 0)
		if err != nil {
			return nil, fmt.Errorf("frontmatter key %q: %w", key, err)
		}
		result[key] = val
		i = nextIdx
	}
	return result, nil
}

func isYAMLBlockScalarHeader(v string) bool {
	return v == "|" || v == ">" || v == "|-" || v == ">-" || v == "|+" || v == ">+"
}

func parseYAMLNestedBlock(lines []string, start int, parentIndent int) (any, int, error) {
	firstIdx := start
	for firstIdx < len(lines) {
		t := strings.TrimSpace(lines[firstIdx])
		if t == "" || strings.HasPrefix(t, "#") {
			firstIdx++
			continue
		}
		break
	}
	if firstIdx >= len(lines) {
		return "", firstIdx, nil
	}
	blockIndent := countLeadingSpaces(lines[firstIdx])
	firstTrimmed := strings.TrimSpace(lines[firstIdx])
	isSequenceItem := firstTrimmed == "-" || strings.HasPrefix(firstTrimmed, "- ")
	if blockIndent < parentIndent || (blockIndent == parentIndent && !isSequenceItem) {
		return "", firstIdx, nil
	}
	if isSequenceItem {
		return parseYAMLBlockSequence(lines, firstIdx, blockIndent)
	}
	return parseYAMLBlockMap(lines, firstIdx, blockIndent)
}

func parseYAMLBlockSequence(lines []string, start int, seqIndent int) ([]any, int, error) {
	items := []any{}
	i := start
	for i < len(lines) {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			i++
			continue
		}
		indent := countLeadingSpaces(lines[i])
		if indent < seqIndent {
			break
		}
		if indent != seqIndent || (trimmed != "-" && !strings.HasPrefix(trimmed, "- ")) {
			break
		}

		rest := ""
		if len(trimmed) > 1 {
			rest = strings.TrimSpace(trimmed[1:])
		}
		if rest == "" {
			nested, nextIdx, err := parseYAMLNestedBlock(lines, i+1, seqIndent)
			if err != nil {
				return nil, nextIdx, err
			}
			items = append(items, nested)
			i = nextIdx
			continue
		}

		if isYAMLBlockScalarHeader(rest) {
			val, nextIdx := parseYAMLBlockScalar(lines, i+1, seqIndent, strings.HasPrefix(rest, ">"))
			items = append(items, val)
			i = nextIdx
			continue
		}

		// Detect sequence items that open an inline mapping, e.g. "- type: issue".
		if !strings.HasPrefix(rest, "\"") && !strings.HasPrefix(rest, "'") &&
			!strings.HasPrefix(rest, "{") && !strings.HasPrefix(rest, "[") {
			if k, v, ok := splitYAMLKeyValue(rest); ok {
				obj := make(map[string]any)
				if v != "" {
					parsedV, err := parseYAMLInlineValue(v)
					if err != nil {
						return nil, i, err
					}
					obj[k] = parsedV
				} else {
					nested, nextIdx, err := parseYAMLNestedBlock(lines, i+1, seqIndent+1)
					if err != nil {
						return nil, nextIdx, err
					}
					obj[k] = nested
					i = nextIdx - 1
				}
				i++
				for i < len(lines) {
					subTrimmed := strings.TrimSpace(lines[i])
					if subTrimmed == "" || strings.HasPrefix(subTrimmed, "#") {
						i++
						continue
					}
					subIndent := countLeadingSpaces(lines[i])
					if subIndent <= seqIndent {
						break
					}
					sk, sv, sok := splitYAMLKeyValue(subTrimmed)
					if !sok {
						return nil, i, fmt.Errorf("invalid sequence object entry %q", subTrimmed)
					}
					if sv != "" {
						parsedV, err := parseYAMLInlineValue(sv)
						if err != nil {
							return nil, i, err
						}
						obj[sk] = parsedV
						i++
					} else {
						nested, nextIdx, err := parseYAMLNestedBlock(lines, i+1, subIndent)
						if err != nil {
							return nil, nextIdx, err
						}
						obj[sk] = nested
						i = nextIdx
					}
				}
				items = append(items, obj)
				continue
			}
		}

		val, err := parseYAMLInlineValue(rest)
		if err != nil {
			return nil, i, err
		}
		items = append(items, val)
		i++
	}
	return items, i, nil
}

func parseYAMLBlockMap(lines []string, start int, mapIndent int) (map[string]any, int, error) {
	obj := make(map[string]any)
	i := start
	for i < len(lines) {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			i++
			continue
		}
		indent := countLeadingSpaces(lines[i])
		if indent < mapIndent {
			break
		}
		if indent != mapIndent {
			return nil, i, fmt.Errorf("unexpected indentation in block mapping at line %d", i+1)
		}
		k, v, ok := splitYAMLKeyValue(trimmed)
		if !ok {
			return nil, i, fmt.Errorf("invalid mapping entry %q", trimmed)
		}
		if v != "" {
			parsedV, err := parseYAMLInlineValue(v)
			if err != nil {
				return nil, i, err
			}
			obj[k] = parsedV
			i++
		} else {
			nested, nextIdx, err := parseYAMLNestedBlock(lines, i+1, mapIndent)
			if err != nil {
				return nil, nextIdx, err
			}
			obj[k] = nested
			i = nextIdx
		}
	}
	return obj, i, nil
}

func parseYAMLBlockScalar(lines []string, start int, parentIndent int, folded bool) (string, int) {
	collected := []string{}
	baseIndent := -1
	i := start
	for i < len(lines) {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			collected = append(collected, "")
			i++
			continue
		}
		indent := countLeadingSpaces(line)
		if indent <= parentIndent {
			break
		}
		if baseIndent == -1 {
			baseIndent = indent
		}
		if indent >= baseIndent {
			collected = append(collected, line[baseIndent:])
		} else {
			collected = append(collected, strings.TrimSpace(line))
		}
		i++
	}
	sep := "\n"
	if folded {
		sep = " "
	}
	return strings.TrimSpace(strings.Join(collected, sep)), i
}

func countLeadingSpaces(s string) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}

func splitYAMLKeyValue(line string) (string, string, bool) {
	inSingle := false
	inDouble := false
	escaped := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if escaped {
			escaped = false
			continue
		}
		if inDouble && ch == '\\' {
			escaped = true
			continue
		}
		if !inSingle && ch == '"' {
			inDouble = !inDouble
			continue
		}
		if !inDouble && ch == '\'' {
			inSingle = !inSingle
			continue
		}
		if !inSingle && !inDouble && ch == ':' {
			if i+1 == len(line) || line[i+1] == ' ' || line[i+1] == '\t' {
				key := strings.TrimSpace(line[:i])
				key = unquoteSimpleKey(key)
				if key == "" {
					return "", "", false
				}
				val := strings.TrimSpace(line[i+1:])
				return key, val, true
			}
		}
	}
	return "", "", false
}

func unquoteSimpleKey(key string) string {
	if len(key) >= 2 && ((key[0] == '"' && key[len(key)-1] == '"') || (key[0] == '\'' && key[len(key)-1] == '\'')) {
		return key[1 : len(key)-1]
	}
	return key
}

func parseYAMLInlineValue(raw string) (any, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if strings.HasPrefix(s, "[") {
		return parseYAMLFlowSequence(s)
	}
	if strings.HasPrefix(s, "{") {
		return parseYAMLFlowMap(s)
	}
	return parseYAMLScalar(s)
}

func parseYAMLFlowSequence(s string) ([]any, error) {
	s = stripTrailingYAMLComment(s)
	if !strings.HasPrefix(s, "[") || !strings.HasSuffix(s, "]") {
		return nil, fmt.Errorf("unterminated flow sequence %q", s)
	}
	inner := strings.TrimSpace(s[1 : len(s)-1])
	if inner == "" {
		return []any{}, nil
	}
	parts, err := splitYAMLFlowItems(inner)
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		val, err := parseYAMLInlineValue(part)
		if err != nil {
			return nil, err
		}
		out = append(out, val)
	}
	return out, nil
}

func parseYAMLFlowMap(s string) (map[string]any, error) {
	s = stripTrailingYAMLComment(s)
	if !strings.HasPrefix(s, "{") || !strings.HasSuffix(s, "}") {
		return nil, fmt.Errorf("unterminated flow mapping %q", s)
	}
	inner := strings.TrimSpace(s[1 : len(s)-1])
	out := make(map[string]any)
	if inner == "" {
		return out, nil
	}
	parts, err := splitYAMLFlowItems(inner)
	if err != nil {
		return nil, err
	}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := splitYAMLKeyValue(part)
		if !ok {
			return nil, fmt.Errorf("invalid flow mapping entry %q", part)
		}
		parsedV, err := parseYAMLInlineValue(v)
		if err != nil {
			return nil, err
		}
		out[k] = parsedV
	}
	return out, nil
}

func splitYAMLFlowItems(s string) ([]string, error) {
	var parts []string
	start := 0
	inSingle := false
	inDouble := false
	escaped := false
	depthBracket := 0
	depthBrace := 0

	for i := 0; i < len(s); i++ {
		ch := s[i]
		if escaped {
			escaped = false
			continue
		}
		if inDouble && ch == '\\' {
			escaped = true
			continue
		}
		if !inSingle && ch == '"' {
			inDouble = !inDouble
			continue
		}
		if !inDouble && ch == '\'' {
			inSingle = !inSingle
			continue
		}
		if inSingle || inDouble {
			continue
		}
		switch ch {
		case '[':
			depthBracket++
		case ']':
			depthBracket--
		case '{':
			depthBrace++
		case '}':
			depthBrace--
		case ',':
			if depthBracket == 0 && depthBrace == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	if inSingle || inDouble || depthBracket != 0 || depthBrace != 0 {
		return nil, fmt.Errorf("unbalanced quotes or brackets in %q", s)
	}
	parts = append(parts, s[start:])
	return parts, nil
}

func parseYAMLScalar(s string) (string, error) {
	if strings.HasPrefix(s, "\"") {
		end := findClosingDoubleQuote(s)
		if end == -1 {
			return "", fmt.Errorf("unterminated double-quoted string %q", s)
		}
		unquoted, err := strconv.Unquote(s[:end+1])
		if err != nil {
			return "", fmt.Errorf("invalid double-quoted string %q: %w", s, err)
		}
		return unquoted, nil
	}
	if strings.HasPrefix(s, "'") {
		end := findClosingSingleQuote(s)
		if end == -1 {
			return "", fmt.Errorf("unterminated single-quoted string %q", s)
		}
		inner := s[1:end]
		return strings.ReplaceAll(inner, "''", "'"), nil
	}
	return strings.TrimSpace(stripTrailingYAMLComment(s)), nil
}

func findClosingDoubleQuote(s string) int {
	escaped := false
	for i := 1; i < len(s); i++ {
		if escaped {
			escaped = false
			continue
		}
		if s[i] == '\\' {
			escaped = true
			continue
		}
		if s[i] == '"' {
			return i
		}
	}
	return -1
}

func findClosingSingleQuote(s string) int {
	for i := 1; i < len(s); i++ {
		if s[i] == '\'' {
			if i+1 < len(s) && s[i+1] == '\'' {
				i++
				continue
			}
			return i
		}
	}
	return -1
}

func stripTrailingYAMLComment(s string) string {
	inSingle := false
	inDouble := false
	escaped := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if escaped {
			escaped = false
			continue
		}
		if inDouble && ch == '\\' {
			escaped = true
			continue
		}
		if !inSingle && ch == '"' {
			inDouble = !inDouble
			continue
		}
		if !inDouble && ch == '\'' {
			inSingle = !inSingle
			continue
		}
		if !inSingle && !inDouble && ch == '#' && i > 0 && (s[i-1] == ' ' || s[i-1] == '\t') {
			return strings.TrimSpace(s[:i])
		}
	}
	return strings.TrimSpace(s)
}
