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

func TestAllPresetCatalogScopes(t *testing.T) {
	r := modelCatalogRegistry()
	if len(r) != len(registry()) {
		t.Fatal(len(r))
	}
	for _, p := range registry() {
		if _, ok := r[p.ID]; !ok {
			t.Fatal(p.ID)
		}
		if p.Endpoint == "" && p.Auth != "native" {
			continue
		}
		for _, m := range append([]string{p.Model}, mapValues(p.Roles)...) {
			if m == "" {
				continue
			}
			if _, ok := capability(p, m); !ok {
				t.Fatal(p.ID, m)
			}
		}
	}
	p, _ := preset("ark-coding")
	m, ok := capability(p, "flash")
	if !ok || m.ContextK != 1024 || m.OutputK != 384 {
		t.Fatal(m)
	}
	m, ok = capability(p, "mini")
	if !ok || m.ContextK != 256 {
		t.Fatal(m)
	}
	p.Endpoint = "https://example.com"
	if _, ok := capability(p, "deepseek-v4.1-flash"); ok {
		t.Fatal("cross endpoint")
	}
	p, _ = preset("ark-agent")
	if _, ok := capability(p, "glm-5.4"); ok {
		t.Fatal("cross plan")
	}
	p, _ = preset("kimi-code")
	m, ok = capability(p, p.Model)
	if !ok || m.ContextTokens != 1048576 || m.StandardContextTokens != 262144 || p.Context != 262144 {
		t.Fatal(m, p)
	}
	p, _ = preset("minimax-cn")
	m, ok = capability(p, p.Model)
	if !ok || p.Compact != 524288 || m.ContextLabel == "524288" {
		t.Fatal(m, p)
	}
	p, _ = preset("ark-coding")
	p.Aliases = map[string]string{"daily": "glm-5.4[1m]"}
	m, ok = capability(p, "daily")
	if !ok || m.ID != "glm-5.4" {
		t.Fatal(m)
	}
	for _, entry := range r {
		for _, m := range entry.Models {
			if m.ID == "kimi-k3" || m.ID == "doubao-embedding-vision" {
				t.Fatal(m)
			}
		}
	}
}

func mapValues(m map[string]string) []string {
	var out []string
	for _, v := range m {
		out = append(out, v)
	}
	return out
}
