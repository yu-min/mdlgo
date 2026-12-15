package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func isNewParser(k string) bool {
	switch k {
	case "qwen-api", "qwen-token", "qwen-plan", "kimi-api", "kimi-inventory", "kimi-messages", "deepseek-featured", "glm-plan", "glm-featured", "minimax-api", "minimax-plan", "mimo-api", "mimo-token", "mimo-retirement":
		return true
	}
	return false
}

var deepseekModelRE = regexp.MustCompile(`^deepseek-[a-z0-9]+(?:[.\-][a-z0-9]+)*`)
var glmModelRE = regexp.MustCompile(`(?i)\bglm-[0-9]+(?:\.[0-9]+)*(?:-[a-z0-9]+)*\b`)
var mmModelRE = regexp.MustCompile(`\bMiniMax-(?:M[0-9]+(?:\.[0-9]+)*(?:-[A-Za-z0-9]+)*|Internal-Model)\b`)
var mimoModelRE = regexp.MustCompile(`\bmimo-v[0-9]+(?:\.[0-9]+)*(?:-[a-z0-9]+)*\b`)
var modelLink = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
var lengthRE = regexp.MustCompile(`(?i)([0-9]+(?:\.[0-9]+)?)\s*([KM])\b`)
var cnDate = regexp.MustCompile(`(20[0-9]{2})[.\-]([0-9]{1,2})[.\-]([0-9]{1,2})\s+([0-9]{2}:[0-9]{2})\s*[（(]\s*UTC\+8\s*[）)]`)

func parseLengths(s string) (int, int) {
	a := lengthRE.FindAllStringSubmatch(s, 2)
	first, second := 0, 0
	for i, m := range a {
		f, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			continue
		}
		if strings.EqualFold(m[2], "M") {
			f *= 1024
		}
		if f > 0 && f < 100000 {
			switch i {
			case 0:
				first = int(f)
			case 1:
				second = int(f)
			}
		}
	}
	return first, second
}

// Labeled lengths prevent an isolated output number becoming a context value.
var contextLengthRE = regexp.MustCompile(`(?i)(?:上下文窗口|上下文长度|context window|context length)\s*[:：]?\s*([0-9]+(?:\.[0-9]+)?\s*[KM])`)
var outputLengthRE = regexp.MustCompile(`(?i)(?:最大输出|最大輸出|maximum output|max output)\s*[:：]?\s*([0-9]+(?:\.[0-9]+)?\s*[KM])`)

func parseLabeledLengths(s string) (int, int) {
	c, o := 0, 0
	if x := contextLengthRE.FindStringSubmatch(s); x != nil {
		c, _ = parseLengths(x[1])
	}
	if x := outputLengthRE.FindStringSubmatch(s); x != nil {
		o, _ = parseLengths(x[1])
	}
	return c, o
}

// Sections are bounded by the next heading at the same or a higher level.
// Never discover IDs from arbitrary examples, pricing or historical sections.
func mdSection(s string, titles ...string) string {
	lines := strings.Split(s, "\n")
	start := -1
	level := 0
	for i, l := range lines {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "#") {
			continue
		}
		n := len(l) - len(strings.TrimLeft(l, "#"))
		if n >= len(l) || l[n] != ' ' {
			continue
		}
		h := strings.TrimSpace(l[n:])
		if start >= 0 && n <= level {
			return strings.Join(lines[start:i], "\n")
		}
		if start < 0 {
			for _, t := range titles {
				if h == t {
					start = i + 1
					level = n
					break
				}
			}
		}
	}
	if start >= 0 {
		return strings.Join(lines[start:], "\n")
	}
	return ""
}
func mdRows(s string) [][]string {
	var rows [][]string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "|") {
			continue
		}
		l = strings.Trim(l, "|")
		parts := strings.Split(l, "|")
		for i, c := range parts {
			parts[i] = strings.TrimSpace(strings.ReplaceAll(modelLink.ReplaceAllString(c, "$1"), "`", ""))
		}
		rows = append(rows, parts)
	}
	return rows
}
func sourceIDs(re *regexp.Regexp, s string) []string { return re.FindAllString(s, -1) }

// Only permit an exact model ID or an explicitly numbered footnote.
var deepseekFootnote = regexp.MustCompile(`\s*\([0-9]+\)$`)

func deepseekHeaderID(cell string) string {
	return strings.TrimSpace(deepseekFootnote.ReplaceAllString(strings.TrimSpace(cell), ""))
}

func parseProviderLife(src lifeSource, b []byte) (map[string]lifeModel, string, error) {
	models := map[string]lifeModel{}
	raw := string(b)
	txt := lifeText(raw)
	digest := fmt.Sprintf("%x", sha256.Sum256(b))
	add := func(id string, m lifeModel) {
		if !lifeChatID(id) {
			return
		}
		m.ID = id
		models[id] = m
	}
	switch src.Kind {
	case "qwen-api":
		m, err := qwenAPIModels(raw)
		return m, digest, err
	case "qwen-token":
		m, err := qwenTokenModels(raw)
		return m, digest, err
	case "qwen-plan":
		m, err := qwenPlanModels(raw)
		return m, digest, err
	case "kimi-api":
		m, err := kimiAPIModels(raw)
		return m, digest, err
	case "kimi-inventory":
		m, err := kimiInventoryModels(raw)
		return m, digest, err
	case "kimi-messages":
		m, err := kimiMessagesModels(raw)
		return m, digest, err
	case "deepseek-featured":
		// The pricing table lists current API names in a MODEL row. Footnotes and historical prose are not inventory.
		for _, table := range lifeTable.FindAllStringSubmatch(lifeJunk.ReplaceAllString(raw, " "), -1) {
			rows := lifeRows(table[1])
			if len(rows) < 3 || len(rows[0]) < 2 || rows[0][0] != "MODEL" {
				continue
			}
			marker := false
			for _, r := range rows[1:] {
				if len(r) > 0 && r[0] == "BASE URL (Anthropic Format)" {
					marker = true
				}
			}
			if !marker {
				continue
			}
			for _, cell := range rows[0][1:] {
				id := deepseekModelRE.FindString(cell)
				if id != "" && deepseekHeaderID(cell) == id && lifeChatID(id) {
					add(id, lifeModel{Status: "active", Eligibility: "documented API model; account access not checked"})
				}
			}
		}
	case "glm-plan":
		section := mdSection(raw, "Supported Models", "可用模型")
		if section == "" {
			break
		}
		for _, l := range strings.Split(section, "\n") {
			if !strings.Contains(l, "All plans support") && !strings.Contains(l, "所有套餐均支持") {
				continue
			}
			for _, id := range sourceIDs(glmModelRE, l) {
				add(strings.ToLower(id), lifeModel{Status: "active", Eligibility: "all documented personal tiers"})
			}
		}
	case "glm-featured":
		section := mdSection(raw, "Featured Models", "推荐模型")
		for _, row := range mdRows(section) {
			if len(row) < 4 || glmModelRE.FindString(row[0]) != row[0] {
				continue
			}
			id := strings.ToLower(row[0])
			if !lifeChatID(id) || glmModelRE.FindString(id) != id {
				continue
			}
			c := 0
			o := 0
			if len(row) == 5 {
				c, _ = parseLengths(row[3])
			} else {
				c, _ = parseLengths(row[2])
				o, _ = parseLengths(row[3])
			}
			if c > 0 {
				add(id, lifeModel{ContextK: c, OutputK: o, Status: "active", Eligibility: "featured API model; not exhaustive"})
			}
		}
	case "minimax-api":
		section := mdSection(raw, "语言模型", "Language", "Language Models", "Language models", "LLM")
		llm := mdSection(raw, "LLM") != ""
		if llm {
			// Global catalog separates official, third-party and legacy models.
			section = strings.SplitN(section, "Third-Party Models", 2)[0]
			section = strings.SplitN(section, "> [accordion]", 2)[0]
		}
		for _, row := range mdRows(section) {
			if len(row) < 2 {
				continue
			}
			id := row[0]
			if mmModelRE.FindString(id) != id {
				continue
			}
			c, _ := parseLengths(row[1])
			if llm {
				c = documentedContext(row[1])
			}
			if c > 0 || llm {
				add(id, lifeModel{ContextK: c, Status: "active", Eligibility: "documented API model"})
			}
		}
	case "minimax-plan":
		// The integration guide is an example, NOT a complete plan catalog.
		section := mdSection(raw, "配置 MiniMax API", "Configure MiniMax API")
		if !strings.Contains(section, "ANTHROPIC_BASE_URL") {
			break
		}
		re := regexp.MustCompile(`"ANTHROPIC_(?:MODEL|DEFAULT_(?:SONNET|OPUS|HAIKU)_MODEL)"\s*:\s*"(MiniMax-[A-Za-z0-9.\-]+)(?:\[1m\])?"`)
		for _, m := range re.FindAllStringSubmatch(section, -1) {
			if mmModelRE.FindString(m[1]) == m[1] {
				add(m[1], lifeModel{Status: "active", Eligibility: "recommended integration example; plan inventory unconfirmed"})
			}
		}
	case "mimo-api":
		// Rendered HTML: require a model ID/capability/length table; filter only generation IDs.
		for _, table := range lifeTable.FindAllStringSubmatch(lifeJunk.ReplaceAllString(raw, " "), -1) {
			rows := lifeRows(table[1])
			if len(rows) < 2 {
				continue
			}
			h := strings.Join(rows[0], " ")
			if !strings.Contains(h, "模型 ID") || !strings.Contains(h, "能力支持") || !strings.Contains(h, "长度限制") {
				continue
			}
			for _, row := range rows[1:] {
				if len(row) < 3 {
					continue
				}
				for _, id := range sourceIDs(mimoModelRE, row[0]) {
					if !lifeChatID(id) {
						continue
					}
					c, o := parseLabeledLengths(row[2])
					if c == 0 {
						continue
					}
					elig := "documented API model"
					if strings.Contains(id, "ultraspeed") {
						elig = "custom service; entitlement required"
					}
					add(id, lifeModel{ContextK: c, OutputK: o, Capabilities: row[1], Status: "active", Eligibility: elig})
				}
			}
		}
	case "mimo-token":
		// FAQ text: scope to its exact question and the following question. Not the entire document.
		a := strings.Index(txt, "Token Plan 支持哪些模型？")
		if a < 0 {
			break
		}
		section := txt[a:]
		z := strings.Index(section, "套餐多少钱？")
		if z < 0 {
			break
		}
		section = section[:z]
		for _, id := range sourceIDs(mimoModelRE, section) {
			if !lifeChatID(id) {
				continue
			}
			elig := "documented token-plan model"
			if strings.Contains(id, "ultraspeed") {
				elig = "Pro/Max; entitlement required"
			}
			add(id, lifeModel{Status: "active", Eligibility: elig})
		}
	case "mimo-retirement":
		for _, table := range lifeTable.FindAllStringSubmatch(lifeJunk.ReplaceAllString(raw, " "), -1) {
			rows := lifeRows(table[1])
			if len(rows) < 2 {
				continue
			}
			h := strings.Join(rows[0], " ")
			if !strings.Contains(h, "下线模型") || !strings.Contains(h, "下线时间") || !strings.Contains(h, "系统替换模型") {
				continue
			}
			for _, r := range rows[1:] {
				if len(r) < 4 || mimoModelRE.FindString(r[0]) != r[0] || !lifeChatID(r[0]) {
					continue
				}
				d := cnDate.FindStringSubmatch(r[1])
				if len(d) == 0 {
					continue
				}
				mo, _ := strconv.Atoi(d[2])
				day, _ := strconv.Atoi(d[3])
				stamp := fmt.Sprintf("%s-%02d-%02d %s", d[1], mo, day, d[4])
				when, e := time.ParseInLocation("2006-01-02 15:04", stamp, time.FixedZone("UTC+8", 28800))
				if e != nil {
					continue
				}
				m := lifeModel{Retirement: when.Unix()}
				if mimoModelRE.FindString(r[3]) == r[3] && lifeChatID(r[3]) {
					m.Replacement = r[3]
				}
				add(r[0], m)
			}
		}
	}
	if len(models) == 0 {
		return nil, "", errors.New("expected scoped model section missing or changed; no lifecycle inference")
	}
	return models, digest, nil
}
