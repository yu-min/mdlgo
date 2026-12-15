package main

import (
	"strings"
	"testing"
)

func TestArkCatalog(t *testing.T) {
	p, _ := preset("ark-coding")
	p.Model = "deepseek-v4.1-flash[1m]"
	if e := configureCatalog(&p); e != nil || p.Compact != 1000000 {
		t.Fatal(p, e)
	}
	env := strings.Join(envFor(nil, p, []byte("fake"), p.Model), "\n")
	for _, x := range []string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW=1000000", "CLAUDE_CODE_SUBAGENT_MODEL=deepseek-v4.1-flash[1m]"} {
		if !strings.Contains(env, x) {
			t.Fatal(x)
		}
	}
	for _, m := range []string{"ark-code-latest[1m]", "doubao-seed-2.0-mini[1m]", "doubao-embedding-vision", "unknown[1m]"} {
		p.Model = m
		if configureCatalog(&p) == nil {
			t.Fatal(m)
		}
	}
}
func TestZaiFlags(t *testing.T) {
	p, _ := preset("glm-global")
	s := strings.Join(envFor(nil, p, []byte("fake"), p.Model), "\n")
	for _, x := range []string{"API_TIMEOUT_MS=3000000", "DISABLE_TELEMETRY=1", "CLAUDE_CODE_SIMPLE_SYSTEM_PROMPT=0", "CLAUDE_CODE_MAX_CONTEXT_TOKENS=1000000", "ANTHROPIC_DEFAULT_HAIKU_MODEL=glm-5.3-flash[1m]"} {
		if !strings.Contains(s, x) {
			t.Fatal(x)
		}
	}
}
func TestMiMoKeyKind(t *testing.T) {
	p, _ := preset("mimo-plan-cn")
	for _, k := range []string{"tp-fake", "ttp-fake"} {
		if e := validateCredential(p, []byte(k)); e != nil {
			t.Fatal(e)
		}
	}
	if validateCredential(p, []byte("sk-fake")) == nil {
		t.Fatal("mixed plan")
	}
	p, _ = preset("mimo-api")
	if validateCredential(p, []byte("tp-fake")) == nil {
		t.Fatal("mixed plan")
	}
}

func TestScopedAliases(t *testing.T) {
	p, _ := preset("ark-coding")
	for _, a := range arkAliases {
		if got := modelAlias(p, a.Name); got != a.Model {
			t.Fatal(a.Name, got)
		}
		q := p
		q.Model = a.Model
		if err := configureCatalog(&q); err != nil {
			t.Fatal(a, err)
		}
		if strings.HasSuffix(a.Model, "[1m]") && q.Compact != 1000000 {
			t.Fatal(a, q.Compact)
		}
	}
	for _, id := range []string{"ark-agent", "ark-coding-team", "glm-global", "mimo-api"} {
		q, _ := preset(id)
		if got := modelAlias(q, "flash"); got != "flash" {
			t.Fatal(id, got)
		}
	}
}

func TestRemovedModels(t *testing.T) {
	for _, m := range arkCatalog {
		if m.ID == "kimi-k3" || m.ID == "doubao-embedding-vision" {
			t.Fatal(m)
		}
	}
	for _, p := range registry() {
		if e := rejectRemovedModels(p); e != nil {
			t.Fatal(p.ID, e)
		}
	}
	p, _ := preset("kimi-api")
	if p.Model != "kimi-k3.1-pro[1m]" {
		t.Fatal(p.Model)
	}
	for _, id := range []string{"ark-coding", "ark-agent", "ark-coding-team", "kimi-api", "custom"} {
		p, _ := preset(id)
		for _, m := range []string{"kimi-k3", "kimi-k3[1m]", "doubao-embedding-vision", "doubao-embedding-vision[1m]"} {
			q := p
			q.Model = m
			if e := configureCatalog(&q); e == nil {
				t.Fatal(id, m)
			}
			for role := range roleEnv {
				q = p
				q.Roles = map[string]string{role: m}
				if e := configureCatalog(&q); e == nil {
					t.Fatal(id, role, m)
				}
			}
		}
	}
}
