package atlas

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var docIDPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

var validStatuses = map[string]bool{
	"draft":      true,
	"active":     true,
	"deprecated": true,
	"archived":   true,
}

// IsValidDocumentID reports whether id is lowercase kebab-case.
func IsValidDocumentID(id string) bool {
	return docIDPattern.MatchString(id)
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

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func buildFrontmatter(fields map[string]any) (Frontmatter, error) {
	fm := Frontmatter{
		ID:        strings.TrimSpace(asString(fields["id"])),
		Title:     strings.TrimSpace(asString(fields["title"])),
		Summary:   strings.TrimSpace(asString(fields["summary"])),
		Category:  strings.TrimSpace(asString(fields["category"])),
		Status:    strings.TrimSpace(asString(fields["status"])),
		CreatedAt: strings.TrimSpace(asString(fields["createdAt"])),
		UpdatedAt: strings.TrimSpace(asString(fields["updatedAt"])),
		Tags:      []string{},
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
	} else {
		switch DocumentFormat(rawFormat) {
		case FormatMarkdown, FormatHTML:
			fm.Format = DocumentFormat(rawFormat)
		default:
			return Frontmatter{}, fmt.Errorf("invalid frontmatter format %q", rawFormat)
		}
	}

	if rawTags, exists := fields["tags"]; exists && rawTags != nil {
		tags, err := parseStringSlice(rawTags)
		if err != nil {
			return Frontmatter{}, fmt.Errorf("invalid frontmatter tags: %w", err)
		}
		fm.Tags = tags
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

	if rawEvidence, exists := fields["evidence"]; exists && rawEvidence != nil {
		evidence, err := parseEvidence(rawEvidence)
		if err != nil {
			return Frontmatter{}, fmt.Errorf("invalid frontmatter evidence: %w", err)
		}
		fm.Evidence = evidence
	}

	if rawAuthor, exists := fields["author"]; exists && rawAuthor != nil {
		author, err := parseAuthor(rawAuthor)
		if err != nil {
			return Frontmatter{}, fmt.Errorf("invalid frontmatter author: %w", err)
		}
		fm.Author = author
	} else {
		flat := parseFlatAuthor(fields)
		if flat != nil {
			fm.Author = flat
		}
	}

	if rawAuthors, exists := fields["authors"]; exists && rawAuthors != nil {
		authors, err := parseAuthors(rawAuthors)
		if err != nil {
			return Frontmatter{}, fmt.Errorf("invalid frontmatter authors: %w", err)
		}
		fm.Authors = authors
	}

	return fm, nil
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

func parseEvidence(v any) ([]EvidenceItem, error) {
	items, ok := v.([]any)
	if !ok {
		single, err := parseSingleEvidence(v)
		if err != nil {
			return nil, err
		}
		return []EvidenceItem{single}, nil
	}
	out := make([]EvidenceItem, 0, len(items))
	for _, raw := range items {
		item, err := parseSingleEvidence(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

func parseSingleEvidence(v any) (EvidenceItem, error) {
	switch val := v.(type) {
	case string:
		ref := strings.TrimSpace(val)
		if ref == "" {
			return EvidenceItem{}, fmt.Errorf("empty evidence entry")
		}
		return EvidenceItem{Ref: ref}, nil
	case map[string]any:
		item := EvidenceItem{
			Type:    strings.TrimSpace(asString(val["type"])),
			Ref:     strings.TrimSpace(asString(val["ref"])),
			Label:   strings.TrimSpace(asString(val["label"])),
			URL:     strings.TrimSpace(asString(val["url"])),
			Summary: strings.TrimSpace(asString(val["summary"])),
		}
		if item.Ref == "" && item.URL == "" && item.Label == "" {
			return EvidenceItem{}, fmt.Errorf("evidence object requires ref, url, or label")
		}
		return item, nil
	default:
		return EvidenceItem{}, fmt.Errorf("unsupported evidence item type")
	}
}

func parseAuthor(v any) (*AuthorInfo, error) {
	switch val := v.(type) {
	case string:
		name := strings.TrimSpace(val)
		if name == "" {
			return nil, nil
		}
		return &AuthorInfo{Name: name}, nil
	case map[string]any:
		info := &AuthorInfo{
			Name:   strings.TrimSpace(asString(val["name"])),
			Email:  strings.TrimSpace(asString(val["email"])),
			Role:   strings.TrimSpace(asString(val["role"])),
			Handle: strings.TrimSpace(asString(val["handle"])),
		}
		if info.Name == "" && info.Email == "" && info.Handle == "" {
			return nil, fmt.Errorf("author object requires name, email, or handle")
		}
		return info, nil
	default:
		return nil, fmt.Errorf("unsupported author value")
	}
}

func parseAuthors(v any) ([]AuthorInfo, error) {
	items, ok := v.([]any)
	if !ok {
		single, err := parseAuthor(v)
		if err != nil {
			return nil, err
		}
		if single == nil {
			return nil, nil
		}
		return []AuthorInfo{*single}, nil
	}
	out := make([]AuthorInfo, 0, len(items))
	for _, raw := range items {
		author, err := parseAuthor(raw)
		if err != nil {
			return nil, err
		}
		if author != nil {
			out = append(out, *author)
		}
	}
	return out, nil
}

func parseFlatAuthor(fields map[string]any) *AuthorInfo {
	name := strings.TrimSpace(asString(fields["authorName"]))
	if name == "" {
		name = strings.TrimSpace(asString(fields["createdBy"]))
	}
	email := strings.TrimSpace(asString(fields["authorEmail"]))
	role := strings.TrimSpace(asString(fields["authorRole"]))
	handle := strings.TrimSpace(asString(fields["authorHandle"]))
	if name == "" && email == "" && role == "" && handle == "" {
		return nil
	}
	return &AuthorInfo{
		Name:   name,
		Email:  email,
		Role:   role,
		Handle: handle,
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
			if valPart == "|" || valPart == ">" || valPart == "|-" || valPart == ">-" {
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

		// Empty inline value: collect nested block sequence or mapping if indented lines follow.
		val, nextIdx, err := parseYAMLNestedBlock(lines, i+1, 0)
		if err != nil {
			return nil, fmt.Errorf("frontmatter key %q: %w", key, err)
		}
		result[key] = val
		i = nextIdx
	}
	return result, nil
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
	if blockIndent <= parentIndent {
		return "", firstIdx, nil
	}
	firstTrimmed := strings.TrimSpace(lines[firstIdx])
	if firstTrimmed == "-" || strings.HasPrefix(firstTrimmed, "- ") {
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

		// Check if the sequence item starts a mapping, e.g. "- type: pr" followed by indented keys.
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
