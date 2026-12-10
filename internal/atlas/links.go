package atlas

import (
	"slices"
	"strings"
)

// ExtractWikiLinks returns deduplicated, sorted [[wiki-link]] targets from Markdown body text,
// ignoring fenced code blocks and inline code spans.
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
