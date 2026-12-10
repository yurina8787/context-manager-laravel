package atlas

import (
	"cmp"
	"slices"
	"strings"
)

// SearchQuery defines full-text and faceted filter parameters for SearchDocuments.
type SearchQuery struct {
	Query    string `json:"query,omitempty"`
	Category string `json:"category,omitempty"`
	Status   string `json:"status,omitempty"`
	Tag      string `json:"tag,omitempty"`
	Format   string `json:"format,omitempty"`
	Limit    int    `json:"limit,omitempty"`
}

// SearchHit represents a single ranked document match.
type SearchHit struct {
	Document      Document `json:"document"`
	Score         int      `json:"score"`
	MatchedFields []string `json:"matchedFields"`
	Snippet       string   `json:"snippet,omitempty"`
}

// SearchFacets holds document counts grouped by facet dimension.
type SearchFacets struct {
	Categories map[string]int `json:"categories"`
	Statuses   map[string]int `json:"statuses"`
	Tags       map[string]int `json:"tags"`
	Formats    map[string]int `json:"formats"`
}

// SearchResult is the deterministic output of SearchDocuments.
type SearchResult struct {
	Query      SearchQuery  `json:"query"`
	TotalCount int          `json:"totalCount"`
	Hits       []SearchHit  `json:"hits"`
	Facets     SearchFacets `json:"facets"`
}

// SearchDocuments performs deterministic ranked full-text search (title > id > tags > summary > body)
// with category, status, tag, and format filters and returns facet counts across all matching documents.
func SearchDocuments(docs []Document, query SearchQuery) SearchResult {
	catFilter := strings.ToLower(strings.TrimSpace(query.Category))
	statusFilter := strings.ToLower(strings.TrimSpace(query.Status))
	tagFilter := strings.ToLower(strings.TrimSpace(query.Tag))
	formatFilter := strings.ToLower(strings.TrimSpace(query.Format))

	rawQuery := strings.ToLower(strings.TrimSpace(query.Query))
	terms := strings.Fields(rawQuery)

	facets := SearchFacets{
		Categories: make(map[string]int),
		Statuses:   make(map[string]int),
		Tags:       make(map[string]int),
		Formats:    make(map[string]int),
	}

	hits := []SearchHit{}
	for _, doc := range docs {
		docFormat := doc.Format
		if docFormat == "" {
			docFormat = FormatMarkdown
		}

		if catFilter != "" && strings.ToLower(doc.Category) != catFilter {
			continue
		}
		if statusFilter != "" && strings.ToLower(doc.Status) != statusFilter {
			continue
		}
		if formatFilter != "" && strings.ToLower(docFormat) != formatFilter {
			continue
		}
		if tagFilter != "" && !hasTagFold(doc.Tags, tagFilter) {
			continue
		}

		score := 0
		matchedFields := []string{}
		snippet := ""
		if len(terms) > 0 {
			var ok bool
			score, matchedFields, ok = scoreDocument(doc, rawQuery, terms)
			if !ok {
				continue
			}
			snippet = extractSearchSnippet(doc, terms)
		} else {
			snippet = truncateRunes(strings.TrimSpace(doc.Summary), 140)
		}

		if doc.Category != "" {
			facets.Categories[doc.Category]++
		}
		if doc.Status != "" {
			facets.Statuses[doc.Status]++
		}
		facets.Formats[docFormat]++
		seenTag := make(map[string]bool, len(doc.Tags))
		for _, tag := range doc.Tags {
			if tag != "" && !seenTag[tag] {
				seenTag[tag] = true
				facets.Tags[tag]++
			}
		}

		hits = append(hits, SearchHit{
			Document:      doc,
			Score:         score,
			MatchedFields: matchedFields,
			Snippet:       snippet,
		})
	}

	slices.SortFunc(hits, func(a, b SearchHit) int {
		if a.Score != b.Score {
			return cmp.Compare(b.Score, a.Score)
		}
		return cmp.Compare(a.Document.ID, b.Document.ID)
	})

	total := len(hits)
	if query.Limit > 0 && len(hits) > query.Limit {
		hits = hits[:query.Limit]
	}

	return SearchResult{
		Query:      query,
		TotalCount: total,
		Hits:       hits,
		Facets:     facets,
	}
}

func hasTagFold(tags []string, wantLower string) bool {
	for _, tag := range tags {
		if strings.ToLower(strings.TrimSpace(tag)) == wantLower {
			return true
		}
	}
	return false
}

// scoreDocument ranks matches using strictly separated field tiers:
// title (100..160) > id (60..90) > tags (35..50) > summary (15) > body (5..8).
func scoreDocument(doc Document, phrase string, terms []string) (int, []string, bool) {
	titleLower := strings.ToLower(doc.Title)
	idLower := strings.ToLower(doc.ID)
	summaryLower := strings.ToLower(doc.Summary)
	bodyLower := strings.ToLower(doc.Body)
	tagsLower := make([]string, len(doc.Tags))
	for i, tag := range doc.Tags {
		tagsLower[i] = strings.ToLower(tag)
	}

	totalScore := 0
	matchedTitle := false
	matchedID := false
	matchedTags := false
	matchedSummary := false
	matchedBody := false

	for _, term := range terms {
		termMatched := false

		if strings.Contains(titleLower, term) {
			termMatched = true
			matchedTitle = true
			totalScore += 100
			if titleLower == term {
				totalScore += 60
			} else if strings.HasPrefix(titleLower, term) {
				totalScore += 30
			}
		}

		if strings.Contains(idLower, term) {
			termMatched = true
			matchedID = true
			totalScore += 60
			if idLower == term {
				totalScore += 30
			} else if strings.HasPrefix(idLower, term) {
				totalScore += 15
			}
		}

		bestTagScore := 0
		for _, tag := range tagsLower {
			if tag == term {
				if 50 > bestTagScore {
					bestTagScore = 50
				}
			} else if strings.Contains(tag, term) {
				if 35 > bestTagScore {
					bestTagScore = 35
				}
			}
		}
		if bestTagScore > 0 {
			termMatched = true
			matchedTags = true
			totalScore += bestTagScore
		}

		if strings.Contains(summaryLower, term) {
			termMatched = true
			matchedSummary = true
			totalScore += 15
		}

		if count := strings.Count(bodyLower, term); count > 0 {
			termMatched = true
			matchedBody = true
			extra := count - 1
			if extra > 3 {
				extra = 3
			}
			totalScore += 5 + extra
		}

		if !termMatched {
			return 0, nil, false
		}
	}

	if len(terms) > 1 {
		if strings.Contains(titleLower, phrase) {
			totalScore += 40
		}
		if strings.Contains(idLower, phrase) {
			totalScore += 20
		}
		if strings.Contains(summaryLower, phrase) {
			totalScore += 10
		}
		if strings.Contains(bodyLower, phrase) {
			totalScore += 5
		}
	}

	matched := make([]string, 0, 5)
	if matchedTitle {
		matched = append(matched, "title")
	}
	if matchedID {
		matched = append(matched, "id")
	}
	if matchedTags {
		matched = append(matched, "tags")
	}
	if matchedSummary {
		matched = append(matched, "summary")
	}
	if matchedBody {
		matched = append(matched, "body")
	}

	return totalScore, matched, true
}

func extractSearchSnippet(doc Document, terms []string) string {
	for _, source := range []string{doc.Summary, doc.Body} {
		clean := collapseWhitespace(source)
		if clean == "" {
			continue
		}
		lower := strings.ToLower(clean)
		for _, term := range terms {
			idx := strings.Index(lower, term)
			if idx == -1 {
				continue
			}
			// Convert byte index to rune offset safely for multi-byte UTF-8 text.
			runePos := len([]rune(lower[:idx]))
			runes := []rune(clean)
			start := runePos - 40
			if start < 0 {
				start = 0
			}
			end := start + 140
			if end > len(runes) {
				end = len(runes)
			}
			snippet := string(runes[start:end])
			if start > 0 {
				snippet = "..." + snippet
			}
			if end < len(runes) {
				snippet = snippet + "..."
			}
			return snippet
		}
	}
	return truncateRunes(collapseWhitespace(doc.Summary), 140)
}

func collapseWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func truncateRunes(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "..."
}
