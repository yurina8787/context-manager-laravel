package atlas

import (
	"fmt"
	"slices"
	"strings"
)

// ExtractWikiLinks returns deduplicated, sorted [[wiki-link]] targets from Markdown body text,
// ignoring fenced code blocks and inline code spans. Supports [[id|label]] and [[id#anchor]].
func ExtractWikiLinks(body string) []string {
	lines := strings.Split(normalizeNewlines(body), "\n")
	seen := make(map[string]bool)
	links := []string{}

	inFence := false
	var fenceChar byte
	fenceLen := 0

	for _, line := range lines {
		if !inFence {
			if ch, length, _, ok := parseFenceOpen(line); ok {
				inFence = true
				fenceChar = ch
				fenceLen = length
				continue
			}
		} else {
			if isFenceClose(line, fenceChar, fenceLen) {
				inFence = false
				fenceChar = 0
				fenceLen = 0
			}
			continue
		}

		for _, target := range extractLineWikiLinks(line) {
			if !seen[target] {
				seen[target] = true
				links = append(links, target)
			}
		}
	}

	slices.Sort(links)
	return links
}

// BuildLinkIndex constructs sorted backlinks, bidirectional connected document IDs
// (combining wiki-links and resolved ER edges), broken wiki-link diagnostics, and
// orphan document diagnostics.
func BuildLinkIndex(docs []Document, resolvedEdges []AtlasEdge) (map[string][]string, map[string][]string, []AtlasDiagnostic) {
	docByID := make(map[string]Document, len(docs))
	backlinksByDoc := make(map[string][]string, len(docs))
	connectedSets := make(map[string]map[string]bool, len(docs))
	for _, doc := range docs {
		docByID[doc.ID] = doc
		backlinksByDoc[doc.ID] = []string{}
		connectedSets[doc.ID] = make(map[string]bool)
	}

	var diagnostics []AtlasDiagnostic
	for _, doc := range docs {
		for _, target := range doc.WikiLinks {
			if !IsValidDocumentID(target) {
				diagnostics = append(diagnostics, AtlasDiagnostic{
					Kind:     DiagnosticBrokenWikiLink,
					Severity: SeverityWarning,
					DocID:    doc.ID,
					Target:   target,
					Message:  fmt.Sprintf("invalid wiki-link target %q", target),
				})
				continue
			}
			if _, exists := docByID[target]; !exists {
				diagnostics = append(diagnostics, AtlasDiagnostic{
					Kind:     DiagnosticBrokenWikiLink,
					Severity: SeverityWarning,
					DocID:    doc.ID,
					Target:   target,
					Message:  fmt.Sprintf("wiki-link target %q does not exist", target),
				})
				continue
			}
			if target != doc.ID {
				backlinksByDoc[target] = append(backlinksByDoc[target], doc.ID)
				connectedSets[doc.ID][target] = true
				connectedSets[target][doc.ID] = true
			}
		}
	}

	for _, edge := range resolvedEdges {
		if edge.Broken {
			continue
		}
		if edge.FromDocID != "" && edge.ToDocID != "" && edge.FromDocID != edge.ToDocID {
			if set, ok := connectedSets[edge.FromDocID]; ok {
				set[edge.ToDocID] = true
			}
			if set, ok := connectedSets[edge.ToDocID]; ok {
				set[edge.FromDocID] = true
			}
		}
	}

	connectedDocIDs := make(map[string][]string, len(docs))
	for _, doc := range docs {
		slices.Sort(backlinksByDoc[doc.ID])
		backlinksByDoc[doc.ID] = slices.Compact(backlinksByDoc[doc.ID])

		connected := make([]string, 0, len(connectedSets[doc.ID]))
		for other := range connectedSets[doc.ID] {
			connected = append(connected, other)
		}
		slices.Sort(connected)
		connectedDocIDs[doc.ID] = connected

		if len(docs) >= 2 && len(connected) == 0 {
			diagnostics = append(diagnostics, AtlasDiagnostic{
				Kind:     DiagnosticOrphanDocument,
				Severity: SeverityWarning,
				DocID:    doc.ID,
				Message:  fmt.Sprintf("document %q has no wiki-link or ER connections", doc.ID),
			})
		}
	}

	return backlinksByDoc, connectedDocIDs, diagnostics
}

func extractLineWikiLinks(line string) []string {
	var targets []string
	i := 0
	n := len(line)

	for i < n {
		// Skip inline code spans (matching exact backtick run length).
		if line[i] == '`' {
			runLen := 0
			for i+runLen < n && line[i+runLen] == '`' {
				runLen++
			}
			closeIdx := findClosingBacktickRun(line, i+runLen, runLen)
			if closeIdx != -1 {
				i = closeIdx + runLen
				continue
			}
			i += runLen
			continue
		}

		if line[i] == '[' && i+1 < n && line[i+1] == '[' {
			end := strings.Index(line[i+2:], "]]")
			if end != -1 {
				rawTarget := line[i+2 : i+2+end]
				target := normalizeWikiTarget(rawTarget)
				if target != "" {
					targets = append(targets, target)
				}
				i = i + 2 + end + 2
				continue
			}
		}

		i++
	}
	return targets
}

func findClosingBacktickRun(s string, start int, runLen int) int {
	n := len(s)
	i := start
	for i < n {
		if s[i] == '`' {
			cur := 0
			for i+cur < n && s[i+cur] == '`' {
				cur++
			}
			if cur == runLen {
				return i
			}
			i += cur
			continue
		}
		i++
	}
	return -1
}

func normalizeWikiTarget(raw string) string {
	// Support [[target|Display Label]] and [[target#heading]].
	if pipe := strings.IndexByte(raw, '|'); pipe != -1 {
		raw = raw[:pipe]
	}
	if hash := strings.IndexByte(raw, '#'); hash != -1 {
		raw = raw[:hash]
	}
	return strings.TrimSpace(raw)
}
