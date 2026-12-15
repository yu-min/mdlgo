package main

import (
	"strings"
	"testing"
	"time"
)

func TestQwenPlanDiscovery(t *testing.T) {
	raw := "<table><tr><td>支持的模型</td><td>推荐模型：qwen3.7-plus、kimi-k2.5、glm-5、MiniMax-M2.5 不支持以上未列出的模型 qwen9-fake</td></tr></table><p>qwen8-example</p>"
	models, _, err := parseLife(lifeSource{Kind: "qwen-plan"}, []byte(raw))
	if err != nil || len(models) != 4 || models["qwen3.7-plus"].Status != "active" {
		t.Fatal(models, err)
	}
	p, _ := preset("qwen-plan")
	m := models["qwen3.7-plus"]
	rows := []registryRecord{{ID: m.ID, Observations: []registryObservation{{Source: lifeSources(p)[0], Model: m}}}}
	if len(registryDynamicChoices(p, rows)) != 1 {
		t.Fatal("plan model missing")
	}
	p, _ = preset("qwen-api")
	if len(registryDynamicChoices(p, rows)) != 0 {
		t.Fatal("plan model crossed API scope")
	}
}

func TestKimiAPIExampleDiscovery(t *testing.T) {
	raw := `<pre>{"env":{"ANTHROPIC_BASE_URL":"https://api.moonshot.ai/anthropic","ANTHROPIC_MODEL":"kimi-k3.1-pro[1m]","ANTHROPIC_DEFAULT_HAIKU_MODEL":"kimi-k2.7-code"}}</pre><pre>{"ANTHROPIC_MODEL":"kimi-unscoped"}</pre>`
	models, _, err := parseLife(lifeSource{Kind: "kimi-api"}, []byte(raw))
	if err != nil || len(models) != 2 || models["kimi-k3.1-pro"].ID == "" {
		t.Fatal(models, err)
	}
	p, _ := preset("kimi-api")
	m := models["kimi-k3.1-pro"]
	// Legacy example parser is retained; the configured source now uses the API enum.
	m.Eligibility = "documented Kimi Messages model; account unverified"
	rows := []registryRecord{{ID: m.ID, Observations: []registryObservation{{Source: lifeSources(p)[1], Model: m}}}}
	if len(registryDynamicChoices(p, rows)) != 1 {
		t.Fatal("API example missing")
	}
	p, _ = preset("kimi-code")
	if len(registryDynamicChoices(p, rows)) != 0 {
		t.Fatal("API example crossed subscription scope")
	}
}

func TestOpenRouterNativeCandidate(t *testing.T) {
	p, _ := preset("openrouter")
	src := lifeSources(p)[0]
	m := lifeModel{ID: "anthropic/claude-synthetic", Status: "active", Eligibility: "public text model; account and routing unverified", ContextK: 256, OutputK: 32}
	row := registryRecord{ID: m.ID, Observations: []registryObservation{{Source: src, Model: m}}}
	if len(registryDynamicChoices(p, []registryRecord{row})) != 1 {
		t.Fatal("native candidate missing")
	}
	row.ID = "vendor/non-anthropic"
	row.Observations[0].Model.ID = row.ID
	if len(registryDynamicChoices(p, []registryRecord{row})) != 0 {
		t.Fatal("non-Anthropic routing inferred")
	}
}

func TestQwenScopedInventories(t *testing.T) {
	api := "| Parameter | Description |\n| - | - |\n| model | Supported models: qwen9-test, deepseek-test. Unsupported models: qwen8-fake |"
	m, _, err := parseLife(lifeSource{Kind: "qwen-api"}, []byte(api))
	if err != nil || len(m) != 2 || m["qwen9-test"].ID == "" || m["deepseek-test"].ID == "" {
		t.Fatal(m, err)
	}
	token := "| Model ID | Capability |\n| - | - |\n| qwen9-test | Text generation |\n| qwen8-image | Image generation |"
	m, _, err = parseLife(lifeSource{Kind: "qwen-token"}, []byte(token))
	if err != nil || len(m) != 1 || m["qwen9-test"].ID == "" {
		t.Fatal(m, err)
	}
	p, _ := preset("qwen-token-sg")
	var src lifeSource
	for _, s := range lifeSources(p) {
		if s.Kind == "qwen-token" {
			src = s
			break
		}
	}
	row := registryRecord{ID: "qwen9-test", Observations: []registryObservation{{Source: src, Model: m["qwen9-test"]}}}
	if len(registryDynamicChoices(p, []registryRecord{row})) != 1 {
		t.Fatal("token candidate missing")
	}
	p, _ = preset("qwen-api")
	if len(registryDynamicChoices(p, []registryRecord{row})) != 0 {
		t.Fatal("token model escaped its scope")
	}
}

func TestKimiInventoryAndMessages(t *testing.T) {
	inventory := "# Models\n## Multi-modal Model\n| Model Name | Description |\n| - | - |\n| kimi-k9 | 1M-token context window |\n| kimi-k8 | Current model |\n## Deprecated Models\n| Model Name | Description |\n| kimi-k7 | Deprecated |"
	m, _, err := parseLife(lifeSource{Kind: "kimi-inventory"}, []byte(inventory))
	if err != nil || len(m) != 2 || m["kimi-k9"].ContextK != 1024 {
		t.Fatal(m, err)
	}
	spec := "servers:\n  - url: https://api.moonshot.ai\npaths:\n  /anthropic/v1/messages:\ncomponents:\n  schemas:\n    MessagesRequest:\n      properties:\n        model:\n          type: string\n          enum:\n            - kimi-k9\n        messages:\n          enum:\n            - kimi-fake\n    Other:\n      properties:\n        model:\n          enum:\n            - kimi-other\n"
	messages, _, err := parseLife(lifeSource{Kind: "kimi-messages"}, []byte(spec))
	if err != nil || len(messages) != 1 || messages["kimi-k9"].ID == "" {
		t.Fatal(messages, err)
	}
	p, _ := preset("kimi-api")
	sources := lifeSources(p)
	row := registryRecord{ID: "kimi-k9", Observations: []registryObservation{{Source: sources[0], Model: m["kimi-k9"]}}}
	if len(registryDynamicChoices(p, []registryRecord{row})) != 0 {
		t.Fatal("inventory alone granted eligibility")
	}
	row.Observations = append(row.Observations, registryObservation{Source: sources[1], Model: messages["kimi-k9"]})
	if len(registryDynamicChoices(p, []registryRecord{row})) != 1 {
		t.Fatal("documented Messages candidate missing")
	}
}

func TestOpenRouterGatewayCompatibility(t *testing.T) {
	raw := `{"data":[{"id":"vendor/chat","context_length":128000,"architecture":{"input_modalities":["text"],"output_modalities":["text"]},"supported_parameters":["tools","tool_choice"]},{"id":"vendor/unknown","context_length":128000,"architecture":{"input_modalities":["text"],"output_modalities":["text"]},"supported_parameters":["tools"]}]}`
	p, _ := preset("openrouter")
	src := lifeSources(p)[0]
	m, _, err := parseLife(src, []byte(raw))
	if err != nil || len(m) != 2 {
		t.Fatal(m, err)
	}
	for id, model := range m {
		row := registryRecord{ID: id, Observations: []registryObservation{{Source: src, Model: model}}}
		if (len(registryDynamicChoices(p, []registryRecord{row})) == 1) != (id == "vendor/chat") {
			t.Fatal("incorrect gateway candidate", id)
		}
	}
}

func TestMiniMaxLLMInventory(t *testing.T) {
	raw := "# Models\n### LLM\nOfficial Models\n| **Models** | **Description** |\n| :- | :- |\n| [MiniMax-M9](https://example.invalid) | 1M token context window |\n| MiniMax-M9-Highspeed | Same performance |\nThird-Party Models\n| MiniMax-M8 | 256K token context window |\n> [accordion] Legacy Models\n> | MiniMax-M1 | 128K |\n### Video\n| MiniMax-M2 | 128K |"
	m, _, err := parseLife(lifeSource{Kind: "minimax-api"}, []byte(raw))
	if err != nil || len(m) != 2 || m["MiniMax-M9"].ContextK != 1024 || m["MiniMax-M9-Highspeed"].ContextK != 0 {
		t.Fatal(m, err)
	}
}

func TestQwenRequestParameterBlocks(t *testing.T) {
	raw := `<p>Supported models: qwen-fake</p><pre>model string (Required) Model name. Supported models: qwen-fake max_tokens integer (Required)</pre><div><b>model</b><code>string</code> (Required) Model name.<p>Supported models:</p><p>Qwen-Plus: qwen9-test, qwen9-other</p><p>Third-Party Models deepseek-test</p></div><div>max_tokens <code>integer</code> (Required) Maximum tokens. qwen-fake</div>`
	m, _, err := parseLife(lifeSource{Kind: "qwen-api"}, []byte(raw))
	if err != nil || len(m) != 3 || m["qwen9-test"].ID == "" || m["deepseek-test"].ID == "" {
		t.Fatal(m, err)
	}
	for _, bad := range []string{
		"<p>Supported models: qwen-fake</p>",
		"<p>model string (Required) Model name. Supported models: qwen-fake</p>",
		"<p>model string (Required) Model name. Unsupported models: qwen-fake max_tokens integer (Required)</p>",
	} {
		if _, _, err := parseLife(lifeSource{Kind: "qwen-api"}, []byte(bad)); err == nil {
			t.Fatal("unscoped inventory accepted")
		}
	}
}

func TestQwenTeamPluralCapabilities(t *testing.T) {
	raw := `<table><tr><th>Provider</th><th>Model ID</th><th>Capabilities</th></tr><tr><td rowspan="2">Qwen</td><td>qwen9-test</td><td>Reasoning, text generation</td></tr><tr><td>qwen9-other</td><td>Text generation</td></tr><tr><td>Image</td><td>qwen-image-test</td><td>Image generation</td></tr></table>`
	m, _, err := parseLife(lifeSource{Kind: "qwen-token"}, []byte(raw))
	if err != nil || len(m) != 2 || m["qwen9-other"].ID == "" {
		t.Fatal(m, err)
	}
}

func TestKimiEnumScalarShapes(t *testing.T) {
	prefix := "servers:\n  - url: https://api.moonshot.ai\npaths:\n  /anthropic/v1/messages:\ncomponents:\n  schemas:\n    MessagesRequest:\n      properties:\n        model:\n          enum:\n"
	raw := prefix + "            - \"kimi-k9\" # current\r\n            - 'kimi-k8'\n          - kimi-k7\n            # public comment\n            - unrelated-alias\n            - kimi-embedding\n        other:\n          enum:\n            - kimi-fake\n"
	m, _, err := parseLife(lifeSource{Kind: "kimi-messages"}, []byte(raw))
	if err != nil || len(m) != 3 || m["kimi-k9"].ID == "" || m["kimi-k8"].ID == "" || m["kimi-k7"].ID == "" {
		t.Fatal(m, err)
	}
	for _, bad := range []string{"            - &alias kimi-k9\n", "            - \"kimi-k9\n", "            - unrelated-alias\n"} {
		if _, _, err := parseLife(lifeSource{Kind: "kimi-messages"}, []byte(prefix+bad)); err == nil {
			t.Fatal("invalid or ineligible enum accepted")
		}
	}
}

func TestNewProviderParsers(t *testing.T) {
	fixtures := []struct {
		k, body, id string
		count       int
		ctx         int
	}{
		{"glm-plan", "## Supported Models\n- All plans support GLM-5.4, GLM-5.3, GLM-5.3-Flash\n## Other\nGLM-4.5", "glm-5.4", 3, 0},
		{"glm-plan", "## 可用模型\n- 所有套餐均支持 GLM-5.4、GLM-5.3、GLM-5.3-Flash\n## 历史模型\nGLM-4.5", "glm-5.3-flash", 3, 0},
		{"glm-featured", "## Featured Models\n| Model | Type | Context | Output |\n| glm-5.4 | text | 1M | 128K |\n| GLM-4.5 legacy | text | 128K | 32K |", "glm-5.4", 1, 1024},
		{"minimax-api", "## Language\n| Model | Context |\n| MiniMax-M4 | 1M |\n> | MiniMax-M3 | 128K |\n## Speech\n| MiniMax-M2 | 32K |", "MiniMax-M4", 1, 1024},
		{"minimax-plan", "## Configure MiniMax API\n{\"ANTHROPIC_BASE_URL\":\"https://example.com\",\"ANTHROPIC_MODEL\":\"MiniMax-M4[1m]\"}\n## Other\n\"ANTHROPIC_MODEL\":\"MiniMax-M3\"", "MiniMax-M4", 1, 0},
		{"mimo-api", "<table><tr><th>模型 ID</th><th>能力支持</th><th>长度限制</th></tr><tr><td>mimo-v2.6-pro</td><td>文本生成 工具调用</td><td>上下文窗口：1M 最大输出：128K</td></tr><tr><td>mimo-v2.6-tts</td><td>语音</td><td>32K</td></tr></table>", "mimo-v2.6-pro", 1, 1024},
		{"mimo-token", "<p>Token Plan 支持哪些模型？ mimo-v2.6-pro mimo-v2.6-flash mimo-v2.6-ultraspeed</p><p>套餐多少钱？mimo-v1</p>", "mimo-v2.6-ultraspeed", 3, 0},
		{"mimo-retirement", "<table><tr><th>下线模型</th><th>下线时间</th><th>说明</th><th>系统替换模型</th></tr><tr><td>mimo-v2.5-pro</td><td>2026.10.21 20:00（UTC+8）</td><td>text</td><td>mimo-v2.6-pro</td></tr></table>", "mimo-v2.5-pro", 1, 0},
	}
	for _, f := range fixtures {
		t.Run(f.k+f.id, func(t *testing.T) {
			m, _, e := parseLife(lifeSource{Kind: f.k}, []byte(f.body))
			if e != nil || len(m) != f.count || m[f.id].ID != f.id || m[f.id].ContextK != f.ctx {
				t.Fatal(m, e)
			}
			if _, _, e = parseLife(lifeSource{Kind: f.k}, []byte("<p>temporary error page</p>")); e == nil {
				t.Fatal("unscoped error page accepted")
			}
		})
	}
}

func TestArkAgentCatalog(t *testing.T) {
	b := lifeFixture(`<tr><th>分类</th><th>领域</th><th>模型名称</th><th>长度限制(token)</th><th>输入模态</th><th>Small</th><th>Medium</th><th>Large</th><th>Max</th></tr><tr><td>模型</td><td>文本生成（标准）</td><td>glm-5.4</td><td>上下文窗口：1024K 最大输出：128K</td><td>文本</td><td>◉</td><td>◉</td><td>◉</td><td>◉</td></tr><tr><td>图像生成</td><td>image-model</td><td>上下文窗口：256K</td><td>图像</td><td>◉</td><td>◉</td><td>◉</td><td>◉</td></tr>`)
	m, _, e := parseLife(lifeSource{Kind: "ark-agent"}, b)
	if e != nil || len(m) != 1 || m["glm-5.4"].ContextK != 1024 {
		t.Fatal(m, e)
	}
}

func TestDeepSeekPublicModelTable(t *testing.T) {
	s := lifeSource{Kind: "deepseek-featured"}
	raw := `<table><tr><th>MODEL</th><th>deepseek-flash<sup>(1)</sup></th><th>deepseek-v4-pro</th></tr><tr><td>BASE URL (Anthropic Format)</td><td>https://api.deepseek.com/anthropic</td></tr><tr><td>CONTEXT LENGTH</td><td>1M</td></tr></table><p>deepseek-v4-flash is retired; legacy ID still accepted</p>`
	m, d, e := parseLife(s, []byte(raw))
	if e != nil || len(m) != 2 || m["deepseek-flash"].ID == "" || m["deepseek-v4-flash"].ID != "" {
		t.Fatal(m, e)
	}
	if _, _, e = parseLife(s, []byte(strings.ReplaceAll(raw, "BASE URL (Anthropic Format)", "other"))); e == nil {
		t.Fatal("unscoped table accepted")
	}
	now := time.Now()
	old, _, _ := lifeAdvance(s, lifeState{}, m, d, now)
	delete(m, "deepseek-flash")
	_, ev, e := lifeAdvance(s, old, m, d, now.Add(time.Hour))
	if e != nil || len(ev) != 0 {
		t.Fatal(ev, e)
	}
}
