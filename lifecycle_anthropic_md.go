package main

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

var mdStatusSeparator = regexp.MustCompile(`^:?-{3,}:?$`)

// Parse only contiguous Markdown tables with the exact official four-column
// model-status header. Ignore fenced code, unrelated tables and prose.
// A malformed or ambiguous recognized table fails as a whole.
func parseAnthropicMarkdown(raw string) (map[string]lifeModel, error) {
	fail := errors.New("expected Anthropic model status table missing or changed; no lifecycle inference")
	lines := strings.Split(raw, "\n")
	models := map[string]lifeModel{}
	found := false
	fence := ""
	cells := func(line string) []string {
		line = strings.TrimSpace(line)
		if !strings.Contains(line, "|") || strings.Contains(line, "\\|") {
			return nil
		}
		line = strings.TrimPrefix(line, "|")
		line = strings.TrimSuffix(line, "|")
		parts := strings.Split(line, "|")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		return parts
	}
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			marker := line[:3]
			if fence == "" {
				fence = marker
			} else if marker == fence {
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		h := cells(line)
		if len(h) != 4 || h[0] != "API model name" || h[1] != "Current state" || h[2] != "Deprecated" || h[3] != "Tentative retirement date" {
			continue
		}
		if found || i+1 >= len(lines) {
			return nil, fail
		}
		sep := cells(lines[i+1])
		if len(sep) != 4 {
			return nil, fail
		}
		for _, c := range sep {
			if !mdStatusSeparator.MatchString(c) {
				return nil, fail
			}
		}
		found = true
		i += 2
		for ; i < len(lines); i++ {
			r := cells(lines[i])
			if len(r) == 0 {
				break
			}
			if len(r) != 4 {
				return nil, fail
			}
			id := strings.Trim(r[0], "`")
			status := strings.ToLower(strings.Trim(r[1], "*"))
			if !strings.HasPrefix(id, "claude-") || !lifeChatID(id) {
				return nil, fail
			}
			if _, exists := models[id]; exists {
				return nil, fail
			}
			m := lifeModel{ID: id, Status: status}
			switch status {
			case "active", "legacy":
				// A not-sooner-than date is not a retirement announcement.
			case "deprecated", "retired":
				if t, err := time.Parse("January 2, 2006", r[3]); err == nil {
					m.Retirement = t.Unix()
				}
			default:
				return nil, fail
			}
			models[id] = m
		}
		i--
	}
	if !found || len(models) == 0 {
		return nil, fail
	}
	return models, nil
}
