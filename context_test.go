package main

import (
	"reflect"
	"strings"
	"testing"
)

func mustPreset(t *testing.T, id string) Profile {
	t.Helper()
	p, ok := preset(id)
	if !ok {
		t.Fatal(id)
	}
	return p
}

func TestContextPolicy(t *testing.T) {
	p := mustPreset(t, "ark-coding")
	p.Model = "deepseek-v4.1-flash[1m]"
	p.Compact = 1000000
	for _, v := range []struct {
		mode, compact, model string
		ctx, comp            int
	}{
		{"default", "", "deepseek-v4.1-flash", 0, 0},
		{"128k", "", "deepseek-v4.1-flash", 128000, 128000},
		{"256k", "", "deepseek-v4.1-flash[1m]", 256000, 256000},
		{"512k", "256k", "deepseek-v4.1-flash[1m]", 512000, 256000},
		{"max", "", "deepseek-v4.1-flash[1m]", 1000000, 1000000},
		{"1m", "", "deepseek-v4.1-flash[1m]", 1000000, 1000000},
	} {
		t.Run(v.mode, func(t *testing.T) {
			q, e := applyContext(p, v.mode, v.compact, false)
			if e != nil || q.Model != v.model || q.Context != v.ctx || q.Compact != v.comp {
				t.Fatalf("%+v %v", q, e)
			}
			if err := configureCatalog(&q); err != nil || q.Compact != v.comp {
				t.Fatalf("configuration clobbered compact: %+v %v", q, err)
			}
			if !reflect.DeepEqual(bindingVersion(p, 2), bindingVersion(q, 2)) {
				t.Fatal("credential binding changed")
			}
			if p.Compact != 1000000 || p.Model != "deepseek-v4.1-flash[1m]" {
				t.Fatal("source mutated")
			}
			env := strings.Join(envFor(nil, q, []byte("synthetic"), q.Model), "\n")
			if v.ctx == 0 && strings.Contains(env, "CLAUDE_CODE_MAX_CONTEXT_TOKENS=") {
				t.Fatal(env)
			}
			if strings.Contains(env, "DISABLE_COMPACT=") {
				t.Fatal("compaction disabled")
			}
		})
	}
}

func TestContextRejections(t *testing.T) {
	p := mustPreset(t, "ark-coding")
	p.Model = "doubao-seed-2.0-mini"
	for _, v := range []string{"1m", "512k", "257k", "99k", "-1", "2m", "10000000000000000", "128K", "1.2m"} {
		if _, e := applyContext(p, v, "", false); e == nil {
			t.Fatal("accepted", v)
		}
	}
	q, e := applyContext(p, "max", "", false)
	if e != nil || q.Context != 256000 || q.Model != p.Model {
		t.Fatal(q, e)
	}
	if _, e := applyContext(p, "128k", "200k", false); e == nil {
		t.Fatal("compact > context")
	}
	p.Context = 512000
	if validate(p) == nil {
		t.Fatal("legacy excessive context")
	}
	p.Context = 0
	p.Endpoint = "https://example.com/api"
	if _, e := applyContext(p, "max", "", true); e == nil {
		t.Fatal("scope mismatch")
	}
	p = mustPreset(t, "ark-coding-team")
	p.Model = "deepseek-v4.1-flash"
	if _, e := applyContext(p, "max", "", true); e == nil {
		t.Fatal("plan mismatch")
	}
	p = mustPreset(t, "official")
	if _, e := applyContext(p, "default", "", false); e == nil {
		t.Fatal("native override")
	}
	p = mustPreset(t, "ark-coding")
	if _, e := applyContext(p, "max", "", true); e == nil {
		t.Fatal("dynamic alias treated as fixed")
	}
}

func TestContextKimiEligibility(t *testing.T) {
	p := mustPreset(t, "kimi-code")
	for _, s := range []string{"max", "1m", "512k"} {
		if _, e := applyContext(p, s, "", false); e == nil {
			t.Fatal("accepted without consent", s)
		}
	}
	q, e := applyContext(p, "max", "", true)
	if e != nil || q.Model != "k3.1-pro[1m]" || q.Context != 1048576 || q.Compact != 1048576 {
		t.Fatal(q, e)
	}
	q, e = applyContext(q, "default", "", false)
	if e != nil || q.Model != "k3.1-pro" || q.Context != 262144 || q.Compact != 262144 {
		t.Fatal(q, e)
	}
	if _, e = applyContext(p, "max", "512k", true); e == nil {
		t.Fatal("mismatched provider pair")
	}
	if _, e = applyContext(p, "512k", "", true); e == nil {
		t.Fatal("arbitrary extended tier")
	}
}

func TestContextRoleConsistency(t *testing.T) {
	p := mustPreset(t, "deepseek")
	q, e := applyContext(p, "512k", "256k", false)
	if e != nil || q.Roles["haiku"] != "deepseek-flash[1m]" || p.Roles["haiku"] != "deepseek-flash" {
		t.Fatal(q, e)
	}
	q.Roles["haiku"] = "deepseek-flash"
	if validate(q) == nil {
		t.Fatal("mismatched role suffix")
	}
	p = mustPreset(t, "ark-coding")
	p.Model = "glm-5.4"
	p.Roles = map[string]string{"haiku": "doubao-seed-2.0-mini"}
	if _, e := applyContext(p, "512k", "", false); e == nil {
		t.Fatal("incompatible role accepted")
	}
}

func TestContextConservativeCompact(t *testing.T) {
	p := mustPreset(t, "minimax-cn")
	q, e := applyContext(p, "", "256k", false)
	if e != nil || q.Compact != 256000 || q.Model != p.Model {
		t.Fatal(q, e)
	}
	if _, e := applyContext(p, "", "1m", false); e == nil {
		t.Fatal("expanded unknown ceiling")
	}
	if _, e := applyContext(p, "max", "", false); e == nil {
		t.Fatal("reference promoted to policy")
	}
	p = mustPreset(t, "ark-coding")
	p.Model = "deepseek-v4.1-flash[1m]"
	p.Compact = 512000
	if e := configureCatalog(&p); e != nil || p.Compact != 512000 {
		t.Fatal(p, e)
	}
}

func TestContextRegistryScope(t *testing.T) {
	for id, rows := range contextPolicies() {
		p := mustPreset(t, id)
		for m, q := range rows {
			if _, ok := capability(p, m); !ok || q.Source == "" || q.LocalCeiling <= 0 || q.ExtendedContext > q.LocalCeiling || q.RecommendedCompact > q.LocalCeiling {
				t.Fatalf("bad rule %s %s %+v", id, m, q)
			}
		}
	}
}

func TestNativeContextValidation(t *testing.T) {
	p := Profile{ID: "official", Provider: "Anthropic", Plan: "subscription", Auth: "native"}
	if err := validate(p); err != nil {
		t.Fatal(err)
	}
	p.Compact = 100000
	if err := validate(p); err == nil {
		t.Fatal("native compact override accepted")
	}
}

func TestMatchedContextLegacyBounds(t *testing.T) {
	p, ok := preset("kimi-code")
	if !ok {
		t.Fatal("missing Kimi Code preset")
	}
	p.Model = "k3.1-pro"
	p.Context = 262144
	p.Compact = 262144
	if err := validateContextBounds(p); err != nil {
		t.Fatal(err)
	}
	p.Compact = 128000
	if err := validateContextBounds(p); err == nil {
		t.Fatal("mismatched compact accepted")
	}
	p.Model = "k3.1-pro[1m]"
	p.Context = 1048576
	p.Compact = 1048576
	if err := validateContextBounds(p); err != nil {
		t.Fatal(err)
	}
}
