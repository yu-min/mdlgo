package main

import (
	"strings"
	"testing"
)

func TestAnthropicMarkdownStatus(t *testing.T) {
	header := "API model name | Current state | Deprecated | Tentative retirement date\n--- | --- | --- | ---\n"
	rows := "`claude-active` | Active | N/A | Not sooner than January 1, 2027\nclaude-old | Retired | October 1, 2026 | December 1, 2026\n"
	doc := strings.Repeat("Official documentation. ", 15) + "\n\n" + header + rows + "\n## History\nRetirement date | Deprecated model | Recommended replacement\n--- | --- | ---\nDecember 1, 2026 | claude-other | claude-active\n"
	m, _, err := parseLife(lifeSource{Kind: "anthropic"}, []byte(doc))
	if err != nil || len(m) != 2 || m["claude-active"].Retirement != 0 || m["claude-old"].Retirement == 0 {
		t.Fatal(m, err)
	}
	for _, bad := range []string{
		header + rows + "claude-old | Active | N/A | N/A\n",
		header + "claude-old | unexpected | N/A | N/A\n",
		"```md\n" + header + rows + "```\n",
		header + rows + "\n" + header + rows,
		header + "claude-old | Retired | N/A\n",
	} {
		if _, err := parseAnthropicMarkdown(bad); err == nil {
			t.Fatal("ambiguous or malformed table accepted")
		}
	}
}
