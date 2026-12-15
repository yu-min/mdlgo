package main

import "testing"

func TestDynamicContextAdvice(t *testing.T) {
	p, _ := preset("glm-cn")
	p = selectModel(p, "glm-synthetic")
	m := lifeModel{ID: p.Model, Status: "active", Eligibility: "all documented personal tiers", ContextK: 128, OutputK: 8}
	row := registryRecord{ID: m.ID, Observations: []registryObservation{{Source: lifeSources(p)[0], Model: m}}}
	rows := []registryRecord{row}
	advice, ok := recommendDynamicContext(p, rows)
	if !ok || advice.Context != 128000 || advice.Compact != 107000 || advice.Output != 8000 {
		t.Fatalf("unexpected recommendation: %+v %v", advice, ok)
	}
	rows[0].Observations[0].Model.ContextK = 1024
	rows[0].Observations[0].Model.OutputK = 32
	advice, ok = recommendDynamicContext(p, rows)
	if !ok || advice.Context != 200000 || advice.Compact != 148000 {
		t.Fatalf("unbounded recommendation: %+v %v", advice, ok)
	}
	rows[0].Observations[0].Stale = true
	if _, ok := recommendDynamicContext(p, rows); ok {
		t.Fatal("stale recommendation")
	}
	rows[0].Observations[0].Stale = false
	rows[0].Observations[0].Model.OutputK = 0
	if _, ok := recommendDynamicContext(p, rows); ok {
		t.Fatal("unknown output accepted")
	}
	rows[0].Observations[0].Model.OutputK = 32
	rows[0].Retiring = true
	if _, ok := recommendDynamicContext(p, rows); ok {
		t.Fatal("retiring model accepted")
	}
	rows[0].Retiring = false
	p.Endpoint = "https://example.invalid/custom"
	if _, ok := recommendDynamicContext(p, rows); ok {
		t.Fatal("cross-endpoint recommendation")
	}
}

func TestApplyDiscoveredContext(t *testing.T) {
	p, _ := preset("glm-cn")
	p = selectModel(p, "glm-synthetic")
	m := lifeModel{ID: p.Model, Status: "active", Eligibility: "all documented personal tiers", ContextK: 256, OutputK: 32}
	rows := []registryRecord{{ID: m.ID, Observations: []registryObservation{{Source: lifeSources(p)[0], Model: m}}}}
	got, err := applyDiscoveredContext(p, rows, "")
	if err != nil || got.Context != 200000 || got.Compact != 148000 || got.ContextMode != "" || got.Model != p.Model {
		t.Fatalf("unexpected dynamic session: %+v %v", got, err)
	}
	if p.Context != 0 || p.Compact != 0 || got.Endpoint != p.Endpoint || got.Auth != p.Auth {
		t.Fatal("input profile or access identity changed")
	}
	got, err = applyDiscoveredContext(p, rows, "128k")
	if err != nil || got.Compact != 128000 {
		t.Fatal("safe reduction refused", err)
	}
	if _, err := applyDiscoveredContext(p, rows, "200k"); err == nil {
		t.Fatal("unsafe compact accepted")
	}
	rows[0].Observations[0].Stale = true
	if _, err := applyDiscoveredContext(p, rows, ""); err == nil {
		t.Fatal("stale session accepted")
	}
}

func TestSavedDiscoveredIntent(t *testing.T) {
	p, _ := preset("glm-cn")
	p = selectModel(p, "glm-synthetic")
	p.ContextMode = "discovered"
	if err := validate(p); err != nil {
		t.Fatal(err)
	}
	bad := p
	bad.Context = 200000
	if err := validate(bad); err == nil {
		t.Fatal("persisted evidence-derived context accepted")
	}
	bad = p
	bad.Roles = map[string]string{"haiku": "glm-synthetic"}
	if err := validate(bad); err == nil {
		t.Fatal("unreviewed role mapping accepted")
	}
	bad = p
	bad.Endpoint = "https://example.invalid/custom"
	if err := validate(bad); err == nil {
		t.Fatal("foreign endpoint accepted")
	}
	reset, err := applyContext(p, "reset", "", false)
	if err != nil || reset.ContextMode != "" || reset.Context != 0 || reset.Compact != 0 {
		t.Fatal("cannot recover from expired discovery without cache", err)
	}
}

func TestDynamicHandoffRevalidation(t *testing.T) {
	p, _ := preset("glm-cn")
	p = selectModel(p, "glm-synthetic")
	m := lifeModel{ID: p.Model, Status: "active", Eligibility: "all documented personal tiers", ContextK: 256, OutputK: 32}
	rows := []registryRecord{{ID: m.ID, Observations: []registryObservation{{Source: lifeSources(p)[0], Model: m}}}}
	session, err := applyDiscoveredContext(p, rows, "")
	if err != nil || revalidateDynamicSession(session, rows) != nil {
		t.Fatal("valid session rejected", err)
	}
	rows[0].Observations[0].Model.OutputK = 64
	if revalidateDynamicSession(session, rows) == nil {
		t.Fatal("unsafe changed budget accepted")
	}
	rows[0].Observations[0].Model.OutputK = 32
	rows[0].Observations[0].Stale = true
	if revalidateDynamicSession(session, rows) == nil {
		t.Fatal("expired handoff accepted")
	}
}
