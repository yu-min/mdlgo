package main

import (
	"crypto/sha256"
	"os"
	"strings"
	"testing"
	"time"
)

// Explicit CI diagnostics only. Ordinary go test is offline. Do not emit raw
// bodies or arbitrary headers; bounded quoted table labels are public evidence.
func TestLivePublicSourceShapes(t *testing.T) {
	if os.Getenv("MDLGO_CI_PUBLIC_DIAGNOSTICS") != "1" {
		t.Skip("explicit cloud source diagnostics only")
	}
	wanted := map[string]bool{
		"anthropic-model-status": true,
		"ark-agent-catalog":      true,
		"ark-agent-notices":      true,
		"ark-agent-team-notices": true,
		"kimi-api-messages":      true,
		"qwen-api-messages":      true,
		"qwen-token-team":        true,
	}
	client := updateClient()
	client.Timeout = 8 * time.Second
	defer client.CloseIdleConnections()
	seen := map[string]bool{}
	for _, sources := range lifecycleRegistry() {
		for _, src := range sources {
			if !wanted[src.ID] || seen[src.ID] {
				continue
			}
			seen[src.ID] = true
			b, err := lifeFetch(client, src)
			if err != nil {
				t.Logf("%s: %v", src.ID, err)
				continue
			}
			raw := lifeJunk.ReplaceAllString(string(b), " ")
			tables := lifeTable.FindAllStringSubmatch(raw, -1)
			t.Logf("%s: bytes=%d sha256=%x tables=%d", src.ID, len(b), sha256.Sum256(b), len(tables))
			for i, table := range tables {
				if i >= 8 {
					break
				}
				rows := lifeRows(table[1])
				if len(rows) == 0 {
					continue
				}
				head := rows[0]
				if len(head) > 12 {
					head = head[:12]
				}
				for j, label := range head {
					runes := []rune(label)
					if len(runes) > 100 {
						head[j] = string(runes[:100])
					}
				}
				t.Logf("%s table %d rows=%d header=%q", src.ID, i, len(rows), head)
			}
			flat := lifeText(raw)
			t.Logf("%s expected markers: API model name=%t Current state=%t retirement date=%t model=%t lengths=%t modalities=%t retirement plan=%t replacement=%t", src.ID,
				strings.Contains(flat, "API model name"), strings.Contains(flat, "Current state"), strings.Contains(flat, "retirement date"),
				strings.Contains(flat, "模型名称"), strings.Contains(flat, "长度限制"), strings.Contains(flat, "输入模态"), strings.Contains(flat, "下线计划"), strings.Contains(flat, "建议迁移模型"))
			if src.Kind == "qwen-api" {
				t.Logf("%s typed request markers: model=%t max_tokens=%t supported=%t", src.ID, qwenMessagesParam.MatchString(flat), qwenNextParam.MatchString(flat), qwenSupportedMarker.MatchString(flat))
			}
			if src.Kind == "kimi-messages" {
				t.Logf("%s schema markers: request=%t endpoint=%t enum=%t", src.ID, strings.Contains(raw, "MessagesRequest:"), strings.Contains(raw, "/anthropic/v1/messages:"), strings.Contains(raw, "enum:"))
			}
			m, _, err := parseLife(src, b)
			t.Logf("%s parser rows=%d result=%v", src.ID, len(m), err)
		}
	}
	if len(seen) != len(wanted) {
		t.Fatal("missing expected compiled source IDs")
	}
}
