package main

import (
	"errors"
	"regexp"
	"strings"
)

var planIDPattern = regexp.MustCompile(`\b(?:qwen[0-9][A-Za-z0-9.\-]*|kimi-k[0-9][A-Za-z0-9.\-]*|glm-[0-9][A-Za-z0-9.\-]*|MiniMax-M[0-9][A-Za-z0-9.\-]*)\b`)

// Only a labeled supported-model table row, not FAQ examples or prose.
func qwenPlanModels(raw string) (map[string]lifeModel, error) {
	out := map[string]lifeModel{}
	for _, rows := range providerTables(raw) {
		for _, row := range rows {
			if len(row) < 2 || (row[0] != "支持的模型" && row[0] != "Supported models") {
				continue
			}
			for _, cell := range row[1:] {
				// Explicit negative examples must never become candidates.
				for _, stop := range []string{"不支持以上未列出的模型", "不支持上述", "Models not listed", "How to determine", "Rules:", "Examples:"} {
					if n := strings.Index(cell, stop); n >= 0 {
						cell = cell[:n]
					}
				}
				for _, id := range planIDPattern.FindAllString(cell, -1) {
					if lifeChatID(id) {
						out[id] = lifeModel{ID: id, Status: "active", Eligibility: "documented Qwen coding plan model"}
					}
				}
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("supported coding plan row missing; no model inference")
	}
	return out, nil
}

// API integration examples are positive evidence, not a complete inventory.
// Require the exact Moonshot Anthropic base URL in the same code block.
var kimiEnvModel = regexp.MustCompile(`"ANTHROPIC_(?:MODEL|DEFAULT_(?:OPUS|SONNET|HAIKU|FABLE)_MODEL)"\s*:\s*"(kimi-[a-z0-9.\-]+)(?:\[1m\])?"`)
var integrationPre = regexp.MustCompile(`(?is)<pre\b[^>]*>(.*?)</pre\s*>`)

func kimiAPIModels(raw string) (map[string]lifeModel, error) {
	out := map[string]lifeModel{}
	for _, block := range integrationPre.FindAllStringSubmatch(lifeJunk.ReplaceAllString(raw, " "), -1) {
		text := lifeText(block[1])
		if !strings.Contains(text, "ANTHROPIC_BASE_URL") || !strings.Contains(text, "https://api.moonshot.ai/anthropic") {
			continue
		}
		for _, m := range kimiEnvModel.FindAllStringSubmatch(text, -1) {
			if lifeChatID(m[1]) && rejectRemovedModels(Profile{Model: m[1]}) == nil {
				out[m[1]] = lifeModel{ID: m[1], Status: "active", Eligibility: "documented Kimi API integration example"}
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("scoped Kimi API example missing; no model inference")
	}
	return out, nil
}

var apiModelID = regexp.MustCompile(`^(?:qwen[0-9A-Za-z.\-]+|deepseek-[a-z0-9.\-]+|kimi-[a-z0-9.\-]+|glm-[0-9][a-z0-9.\-]*|MiniMax-M[0-9][A-Za-z0-9.\-]*)$`)

// The Messages model parameter, not the general Model Studio inventory,
// establishes protocol eligibility. Regional account availability is unknown.
var qwenMessagesParam = regexp.MustCompile(`(?i)\bmodel\s+string\s+\(required\)\s+model name\.?\s+`)
var qwenNextParam = regexp.MustCompile(`(?i)\bmax_tokens\s+integer\s+\(required\)`)
var qwenSupportedMarker = regexp.MustCompile(`(?i)(?:list of supported models|supported models|支持的模型|支持模型)\s*[:：]?`)
var qwenNegativeMarker = regexp.MustCompile(`(?i)(?:unsupported models|models not supported|not supported models|不支持|deprecated models|retired models|examples:|示例[:：])`)

func qwenAPIModels(raw string) (map[string]lifeModel, error) {
	out := map[string]lifeModel{}
	addInventory := func(text string) {
		// Reject lists introduced by an explicit negative marker.
		if stop := qwenNegativeMarker.FindStringIndex(text); stop != nil {
			text = text[:stop[0]]
		}
		marker := qwenSupportedMarker.FindStringIndex(text)
		if marker == nil {
			return
		}
		for _, id := range strings.FieldsFunc(text[marker[1]:], func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '.')
		}) {
			id = strings.TrimRight(id, ".")
			if apiModelID.MatchString(id) && lifeChatID(id) && rejectRemovedModels(Profile{Model: id}) == nil {
				out[id] = lifeModel{ID: id, Status: "active", Eligibility: "documented Alibaba Messages model; region unverified"}
			}
		}
	}
	for _, rows := range providerTables(raw) {
		for _, row := range rows {
			if len(row) < 2 || (row[0] != "model" && !strings.HasPrefix(row[0], "model ")) {
				continue
			}
			addInventory(strings.Join(row[1:], " "))
		}
	}
	if len(out) == 0 {
		// Current official document renders the request parameters as blocks,
		// not a table. Require both adjacent typed request parameter anchors.
		// Remove code examples before looking for the scoped inventory.
		clean := integrationPre.ReplaceAllString(raw, " ")
		flat := lifeText(clean)
		if loc := qwenMessagesParam.FindStringIndex(flat); loc != nil {
			body := flat[loc[1]:]
			if next := qwenNextParam.FindStringIndex(body); next != nil && next[0] <= 32000 {
				addInventory(body[:next[0]])
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("messages model parameter inventory missing")
	}
	return out, nil
}

func qwenTokenModels(raw string) (map[string]lifeModel, error) {
	out := map[string]lifeModel{}
	for _, rows := range providerTables(raw) {
		if len(rows) < 2 {
			continue
		}
		header := strings.ToLower(strings.Join(rows[0], " "))
		if !strings.Contains(header, "model id") || (!strings.Contains(header, "capability") && !strings.Contains(header, "capabilities")) {
			continue
		}
		for _, row := range rows[1:] {
			if len(row) < 2 {
				continue
			}
			id, capability := row[len(row)-2], strings.ToLower(row[len(row)-1])
			if !strings.Contains(capability, "text generation") || !apiModelID.MatchString(id) || !lifeChatID(id) || rejectRemovedModels(Profile{Model: id}) != nil {
				continue
			}
			out[id] = lifeModel{ID: id, Status: "active", Eligibility: "documented Alibaba Token Plan text model; edition unverified"}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("token plan text inventory missing")
	}
	return out, nil
}

// providerTables supports rendered HTML and Markdown without accepting arbitrary prose.
func providerTables(raw string) [][][]string {
	var tables [][][]string
	for _, table := range lifeTable.FindAllStringSubmatch(lifeJunk.ReplaceAllString(raw, " "), -1) {
		tables = append(tables, lifeRows(table[1]))
	}
	var rows [][]string
	for _, line := range strings.Split(raw, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "|") {
			rows = append(rows, mdRows(line)...)
		} else if len(rows) > 0 {
			tables = append(tables, rows)
			rows = nil
		}
	}
	if len(rows) > 0 {
		tables = append(tables, rows)
	}
	return tables
}

var kimiInventoryID = regexp.MustCompile(`^(?:kimi-[a-z0-9.\-]+|moonshot-v[0-9][a-z0-9.\-]*)$`)

// Official API inventory is separate from subscription models and from
// explicit Messages integration examples. Inventory alone is display evidence.
func kimiInventoryModels(raw string) (map[string]lifeModel, error) {
	out := map[string]lifeModel{}
	section := mdSection(raw, "Multi-modal Model", "Multimodal Models", "Text Models", "多模态模型", "语言模型")
	if section != "" {
		raw = section
	}
	for _, rows := range providerTables(raw) {
		if len(rows) < 2 {
			continue
		}
		idCol, ctxCol, outputCol := -1, -1, -1
		for i, cell := range rows[0] {
			switch strings.ToLower(strings.TrimSpace(cell)) {
			case "model id", "model name", "model", "模型 id", "模型名称", "模型":
				idCol = i
			case "context length", "context window", "上下文长度", "上下文窗口":
				ctxCol = i
			case "max output", "maximum output", "最大输出":
				outputCol = i
			}
		}
		if idCol < 0 {
			continue
		}
		for _, row := range rows[1:] {
			if len(row) <= idCol {
				continue
			}
			id := row[idCol]
			if !kimiInventoryID.MatchString(id) || !lifeChatID(id) || rejectRemovedModels(Profile{Model: id}) != nil {
				continue
			}
			description := strings.ToLower(strings.Join(row, " "))
			if strings.Contains(description, "deprecated") || strings.Contains(description, "retired") || strings.Contains(description, "下线") || strings.Contains(description, "batch") || strings.Contains(description, "no longer available") || strings.Contains(description, "discontinued") {
				continue
			}
			m := lifeModel{ID: id, Status: "active", Eligibility: "documented Kimi API inventory; Messages compatibility unverified"}
			if ctxCol >= 0 && ctxCol < len(row) {
				m.ContextK, _ = parseLengths(row[ctxCol])
			}
			if outputCol >= 0 && outputCol < len(row) {
				m.OutputK, _ = parseLengths(row[outputCol])
			}
			if m.ContextK == 0 {
				m.ContextK = documentedContext(strings.Join(row, " "))
			}
			out[id] = m
		}
	}
	if len(out) == 0 {
		return nil, errors.New("official Kimi API model table missing")
	}
	return out, nil
}

// documentedContext requires a context label, not an arbitrary number in prose.
var reverseContextRE = regexp.MustCompile(`(?i)([0-9]+(?:\.[0-9]+)?\s*[KM])[- ]*(?:tokens?[- ]+)?context(?: window| length)?\b`)

func documentedContext(s string) int {
	c, _ := parseLabeledLengths(s)
	if c == 0 {
		if x := reverseContextRE.FindStringSubmatch(s); x != nil {
			c, _ = parseLengths(x[1])
		}
	}
	return c
}

// Accept only a plain or quoted YAML model scalar, with an optional comment.
// Do not interpret YAML tags, aliases, escapes or arbitrary expressions.
var kimiEnumScalar = regexp.MustCompile(`^(?:([A-Za-z0-9][A-Za-z0-9._:/@+\-]*)|"([A-Za-z0-9][A-Za-z0-9._:/@+\-]*)"|'([A-Za-z0-9][A-Za-z0-9._:/@+\-]*)')(?:\s+#.*)?$`)

// Only the MessagesRequest model enum is protocol evidence. Examples and other
// schemas are deliberately ignored. A successful parse is not entitlement.
func kimiMessagesModels(raw string) (map[string]lifeModel, error) {
	if !strings.Contains(raw, "/anthropic/v1/messages:") || !strings.Contains(raw, "https://api.moonshot.ai") {
		return nil, errors.New("kimi Messages endpoint missing")
	}
	out := map[string]lifeModel{}
	inRequest, inModel, inEnum := false, false, false
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, " \t\r")
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		switch {
		case line == "    MessagesRequest:":
			inRequest = true
		case inRequest && strings.HasPrefix(line, "    ") && !strings.HasPrefix(line, "      ") && strings.TrimSpace(line) != "":
			inRequest = false
			inModel = false
			inEnum = false
		case inRequest && line == "        model:":
			inModel = true
		case inModel && strings.HasPrefix(line, "        ") && !strings.HasPrefix(line, "          ") && strings.TrimSpace(line) != "":
			inModel = false
			inEnum = false
		case inModel && line == "          enum:":
			inEnum = true
		case inEnum && (strings.HasPrefix(line, "            - ") || strings.HasPrefix(line, "          - ")):
			value := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- "))
			scalar := kimiEnumScalar.FindStringSubmatch(value)
			if scalar == nil {
				return nil, errors.New("invalid Kimi Messages model enum scalar")
			}
			id := scalar[1] + scalar[2] + scalar[3]
			// An enum may contain legacy, alias or non-chat entries. These are
			// not eligible for discovery; never turn them into candidates.
			if !kimiInventoryID.MatchString(id) || !lifeChatID(id) || rejectRemovedModels(Profile{Model: id}) != nil {
				continue
			}
			out[id] = lifeModel{ID: id, Status: "active", Eligibility: "documented Kimi Messages model; account unverified"}
		case inEnum && strings.TrimSpace(line) != "":
			inEnum = false
		}
	}
	if len(out) == 0 {
		return nil, errors.New("kimi MessagesRequest model enum missing")
	}
	return out, nil
}

// OpenRouter documents an Anthropic-compatible gateway for chat models, not
// full per-model Claude Code compatibility. Require positive catalog evidence
// for text input and both tool parameters before offering a non-native candidate.
func openRouterToolCandidate(input, parameters []string) bool {
	hasText, hasTools, hasChoice := false, false, false
	for _, v := range input {
		hasText = hasText || v == "text"
	}
	for _, v := range parameters {
		hasTools = hasTools || v == "tools"
		hasChoice = hasChoice || v == "tool_choice"
	}
	return hasText && hasTools && hasChoice
}
