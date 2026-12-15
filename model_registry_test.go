package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestUnifiedRegistryEvidence(t *testing.T) {
	p, ok := preset("ark-coding")
	if !ok {
		t.Fatal("missing preset")
	}
	now := time.Unix(1800000000, 0)
	a := lifeSource{ID: "a", Kind: "ark", URL: "https://example.invalid/a"}
	b := lifeSource{ID: "b", Kind: "ark", URL: "https://example.invalid/b"}
	base := catalogEntry{Models: []catalogModel{{ID: "known-model", ContextK: 128, Status: "active"}}}
	states := map[lifeSource]lifeState{
		a: {Success: now.Unix(), Models: map[string]lifeModel{
			"known-model": {ID: "known-model", ContextK: 256},
			"new-model":   {ID: "new-model", ContextK: 512},
			"retired":     {ID: "retired", Status: "retired"},
		}},
		b: {Success: now.Add(-lifeTTL).Unix(), Models: map[string]lifeModel{
			"new-model": {ID: "new-model", ContextK: 256},
		}},
	}
	rows := buildModelRegistry(p, base, states, now)
	if len(rows) != 3 || rows[0].ID != "known-model" || rows[1].ID != "new-model" || rows[2].ID != "retired" || !rows[2].Retiring {
		t.Fatal("registry ordering or exclusion failed")
	}
	if rows[0].Reviewed == nil || rows[0].Reviewed.ContextK != 128 || rows[1].Reviewed != nil {
		t.Fatal("observations changed reviewed model authority")
	}
	if len(rows[1].Observations) != 2 || rows[1].Observations[0].Stale || !rows[1].Observations[1].Stale {
		t.Fatal("source evidence or freshness lost")
	}
	var out bytes.Buffer
	printRegistryEvidence(&out, p, rows)
	got := out.String()
	if strings.Count(got, "[candidate]") != 1 || !strings.Contains(got, "reviewed limits remain unchanged") || !strings.Contains(got, "context=512K") || !strings.Contains(got, "context=256K") {
		t.Fatal("registry display lost evidence")
	}
}

func TestRegistrySelectionPolicy(t *testing.T) {
	p, ok := preset("ark-coding")
	if !ok {
		t.Fatal("missing preset")
	}
	base := modelCatalogRegistry()[presetIdentity(p)]
	for _, includePreview := range []bool{false, true} {
		got := map[string]bool{}
		for _, m := range registrySelectableModels(p, includePreview) {
			got[m.ID] = true
		}
		for _, m := range base.Models {
			want := modelRE.MatchString(m.ID) && rejectRemovedModels(Profile{Model: m.ID}) == nil &&
				(m.Status == "active" || m.Status == "alias" || (includePreview && (m.Status == "preview" || m.Status == "unverified")))
			if got[m.ID] != want {
				t.Fatalf("unexpected selection policy for %s", m.ID)
			}
		}
	}
	p.Endpoint = "https://example.invalid/custom"
	if len(registrySelectableModels(p, true)) != 0 {
		t.Fatal("catalog leaked into a different endpoint scope")
	}
}

func TestDynamicPlanSuggestions(t *testing.T) {
	p, ok := preset("glm-cn")
	if !ok {
		t.Fatal("missing preset")
	}
	src := lifeSources(p)[0]
	row := registryRecord{ID: "glm-test-new", Observations: []registryObservation{
		{Source: src, Model: lifeModel{ID: "glm-test-new", Status: "active", Eligibility: "all documented personal tiers"}},
	}}
	if got := registryDynamicChoices(p, []registryRecord{row}); len(got) != 1 || got[0] != row.ID {
		t.Fatal("explicit plan model not suggested")
	}
	row.Observations[0].Stale = true
	if len(registryDynamicChoices(p, []registryRecord{row})) != 0 {
		t.Fatal("stale model suggested")
	}
	row.Observations[0].Stale = false
	row.Observations[0].Model.Eligibility = "example only"
	if len(registryDynamicChoices(p, []registryRecord{row})) != 0 {
		t.Fatal("example treated as plan entitlement")
	}
	row.Observations[0].Model.Eligibility = "all documented personal tiers"
	row.Observations[0].Model.Retirement = 1800000000
	if len(registryDynamicChoices(p, []registryRecord{row})) != 0 {
		t.Fatal("retiring model suggested")
	}
	row.Observations[0].Model.Retirement = 0
	row.Observations[0].Source.URL = "https://example.invalid/catalog"
	if len(registryDynamicChoices(p, []registryRecord{row})) != 0 {
		t.Fatal("untrusted source suggested")
	}
	row.Observations[0].Source = src
	p.Endpoint = "https://example.invalid/custom"
	if len(registryDynamicChoices(p, []registryRecord{row})) != 0 {
		t.Fatal("cross-endpoint suggestion")
	}
}

func TestExpandedDynamicSuggestions(t *testing.T) {
	for _, tc := range []struct {
		preset      string
		kind        string
		eligibility string
	}{
		{"minimax-cn-api", "minimax-api", "documented API model"},
		{"minimax-global-api", "minimax-api", "documented API model"},
		{"mimo-api", "mimo-api", "documented API model"},
		{"mimo-plan-cn", "mimo-token", "documented token-plan model"},
		{"kimi-code", "kimi", "documented Kimi Code model"},
		{"ark-coding", "ark", "documented plan model; tier unverified"},
		{"ark-coding-team", "ark", "documented plan model; tier unverified"},
		{"ark-agent", "ark-agent", "documented plan model; tier unverified"},
		{"ark-agent-team", "ark-agent", "documented plan model; tier unverified"},
		{"deepseek", "deepseek-featured", "documented API model; account access not checked"},
		{"glm-cn-api", "glm-featured", "featured API model; not exhaustive"},
		{"glm-global-api", "glm-featured", "featured API model; not exhaustive"},
		{"minimax-cn", "minimax-plan", "recommended integration example; plan inventory unconfirmed"},
		{"minimax-global", "minimax-plan", "recommended integration example; plan inventory unconfirmed"},
	} {
		t.Run(tc.preset, func(t *testing.T) {
			p, ok := preset(tc.preset)
			if !ok {
				t.Fatal("missing preset")
			}
			var src lifeSource
			for _, s := range lifeSources(p) {
				if s.Kind == tc.kind {
					src = s
				}
			}
			if src.ID == "" {
				t.Fatal("missing exact-scope source")
			}
			m := lifeModel{ID: "test-new-model", Status: "active", Eligibility: tc.eligibility, ContextK: 256}
			row := registryRecord{ID: m.ID, Observations: []registryObservation{{Source: src, Model: m}}}
			if len(registryDynamicChoices(p, []registryRecord{row})) != 1 {
				t.Fatal("explicit model not suggested")
			}
			row.Observations[0].Stale = true
			if len(registryDynamicChoices(p, []registryRecord{row})) != 0 {
				t.Fatal("stale source suggested")
			}
			row.Observations[0].Stale = false
			row.Observations[0].Source.URL = "https://example.invalid/untrusted"
			if len(registryDynamicChoices(p, []registryRecord{row})) != 0 {
				t.Fatal("untrusted source suggested")
			}
			row.Observations[0].Source = src
			row.Retiring = true
			if len(registryDynamicChoices(p, []registryRecord{row})) != 0 {
				t.Fatal("retirement veto ignored")
			}
			row.Retiring = false
			row.Observations[0].Model.Eligibility = "custom service; entitlement required"
			if len(registryDynamicChoices(p, []registryRecord{row})) != 0 {
				t.Fatal("restricted model suggested")
			}
		})
	}
}

func TestRegistryRetirementAndLimitConflict(t *testing.T) {
	p, _ := preset("mimo-api")
	now := time.Unix(1800000000, 0)
	sources := lifeSources(p)
	if len(sources) != 2 {
		t.Fatal("missing sources")
	}
	m := lifeModel{ID: "test-new-model", Status: "active", Eligibility: "documented API model", ContextK: 256}
	states := map[lifeSource]lifeState{
		sources[0]: {Success: now.Unix(), Models: map[string]lifeModel{m.ID: m}},
		sources[1]: {Success: now.Add(-lifeTTL).Unix(), Models: map[string]lifeModel{m.ID: {ID: m.ID, Retirement: now.Unix() + 3600}}},
	}
	rows := buildModelRegistry(p, catalogEntry{}, states, now)
	if len(rows) != 1 || !rows[0].Retiring || len(registryDynamicChoices(p, rows)) != 0 {
		t.Fatal("retirement evidence not preserved")
	}
	row := registryRecord{Observations: []registryObservation{{Model: m}, {Model: lifeModel{ContextK: 512}}}}
	if !registryLimitConflict(row) {
		t.Fatal("conflicting context not detected")
	}
	row.Observations[1].Stale = true
	if registryLimitConflict(row) {
		t.Fatal("stale limit treated as current conflict")
	}
}

func TestObservedLimitsIndependent(t *testing.T) {
	row := registryRecord{Observations: []registryObservation{
		{Model: lifeModel{ContextK: 256, OutputK: 32}},
		{Model: lifeModel{ContextK: 512, OutputK: 32}},
		{Model: lifeModel{ContextK: 1024, OutputK: 64}, Stale: true},
	}}
	got := registryObservedLimits(row)
	if !got.ContextConflict || got.ContextK != 0 || got.OutputConflict || got.OutputK != 32 {
		t.Fatalf("independent limits: %+v", got)
	}
	if !strings.Contains(registryObservedSummary(row), "context=conflicting output=32K") {
		t.Fatal("incorrect conflict summary")
	}
	row.Observations[1].Stale = true
	got = registryObservedLimits(row)
	if got.ContextConflict || got.ContextK != 256 || got.OutputK != 32 {
		t.Fatalf("stale limits affected result: %+v", got)
	}
	row.Observations[0].Stale = true
	if got := registryObservedLimits(row); got != (registryLimits{}) {
		t.Fatalf("stale-only limits accepted: %+v", got)
	}
}

func TestRegistryModelEvidenceLookup(t *testing.T) {
	p, ok := preset("glm-cn")
	if !ok {
		t.Fatal("missing preset")
	}
	rows := []registryRecord{
		{ID: "glm-new", Observations: []registryObservation{{Model: lifeModel{ContextK: 256, OutputK: 32}}}},
		{ID: "glm-retiring", Retiring: true},
		{ID: "glm-reviewed"},
	}
	row, found := registryModelEvidence(p, "glm-new[1m]", rows)
	if !found || registryObservedLimits(row).ContextK != 256 {
		t.Fatal("exact model evidence lookup failed")
	}
	if _, found := registryModelEvidence(p, "glm-reviewed", rows); found {
		t.Fatal("reviewed-only model incorrectly reported as observed")
	}
	row, found = registryModelEvidence(p, "glm-retiring", rows)
	if !found || !row.Retiring {
		t.Fatal("retirement-only evidence lost")
	}
	var out bytes.Buffer
	printRegistryEvidence(&out, p, []registryRecord{row})
	if !strings.Contains(out.String(), "retirement or deprecation evidence present") {
		t.Fatal("retirement-only warning missing")
	}
}

func TestDynamicInconsistentLimits(t *testing.T) {
	p, _ := preset("glm-cn")
	m := lifeModel{ID: "glm-synthetic", Status: "active", Eligibility: "all documented personal tiers", ContextK: 128, OutputK: 256}
	row := registryRecord{ID: m.ID, Observations: []registryObservation{{Source: lifeSources(p)[0], Model: m}}}
	if !registryLimitConflict(row) || len(registryDynamicChoices(p, []registryRecord{row})) != 0 {
		t.Fatal("inconsistent output and context accepted")
	}
	if !strings.Contains(registryObservedSummary(row), "inconsistent evidence") {
		t.Fatal("missing consistency diagnostic")
	}
	row.Observations[0].Model.OutputK = 32
	if registryLimitConflict(row) || len(registryDynamicChoices(p, []registryRecord{row})) != 1 {
		t.Fatal("consistent model not suggested")
	}
}

func TestDynamicScopedConflicts(t *testing.T) {
	p, _ := preset("glm-cn")
	m := lifeModel{ID: "glm-synthetic", Status: "active", Eligibility: "all documented personal tiers", ContextK: 256, OutputK: 32}
	src := lifeSources(p)[0]
	foreign := src
	foreign.URL = "https://example.invalid/foreign"
	other := m
	other.ContextK = 512
	row := registryRecord{ID: m.ID, Observations: []registryObservation{{Source: src, Model: m}, {Source: foreign, Model: other}}}
	if len(registryDynamicChoices(p, []registryRecord{row})) != 1 {
		t.Fatal("foreign observation altered scoped recommendation")
	}
	row.Observations[0].Model.Status = "unknown"
	if len(registryDynamicChoices(p, []registryRecord{row})) != 0 {
		t.Fatal("unrecognized lifecycle status accepted")
	}
	row.Observations[0].Model.Status = "active"
	row.Observations[0].Model.OutputK = -1
	if len(registryDynamicChoices(p, []registryRecord{row})) != 0 {
		t.Fatal("invalid output bound accepted")
	}
}

func TestRegistryIndependence(t *testing.T) {
	for _, q := range providers() {
		p, _ := preset(q.ID)
		if q.Endpoint != "" || q.Auth == "native" {
			if presetIdentity(p) != q.ID {
				t.Fatal(q.ID)
			}
		}
		p.Model = "unrelated"
		p.Source = "https://invalid.example"
		if q.Endpoint != "" || q.Auth == "native" {
			if presetIdentity(p) != q.ID {
				t.Fatal("mutable model changed access identity")
			}
		}
	}
	for _, k := range []string{"\"model\"", "\"roles\"", "\"context\"", "\"compact\"", "\"retirement\""} {
		if bytes.Contains(registryJSON, []byte(k)) {
			t.Fatal("model metadata in provider registry", k)
		}
	}
	for _, b := range [][]byte{modelPolicyJSON, modelCatalogJSON, lifecycleRegistryJSON} {
		for _, k := range []string{"\"endpoint\"", "\"auth\"", "\"secret\""} {
			if bytes.Contains(b, []byte(k)) {
				t.Fatal("access settings in model registry", k)
			}
		}
	}
	seen := map[string]lifeSource{}
	for id, ss := range lifecycleRegistry() {
		if _, ok := preset(id); !ok {
			t.Fatal("unknown preset", id)
		}
		for _, s := range ss {
			if validID(s.ID) != nil || !strings.HasPrefix(s.URL, "https://") {
				t.Fatal(s)
			}
			if x, ok := seen[s.ID]; ok && x != s {
				t.Fatal("source id reused", s)
			}
			seen[s.ID] = s
		}
	}
}

func TestRegistry(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range registry() {
		if seen[p.ID] {
			t.Fatal("duplicate")
		}
		seen[p.ID] = true
		if e := validID(p.ID); e != nil {
			t.Fatal(e)
		}
		if p.Endpoint != "" {
			if e := endpoint(p.Endpoint); e != nil {
				t.Fatal(p.ID, e)
			}
		}
		if p.Model != "" && p.Endpoint != "" {
			if e := validate(p); e != nil {
				t.Fatal(p.ID, e)
			}
		}
	}
	for _, id := range []string{"glm-cn", "minimax-global", "kimi-code", "mimo-plan-cn", "ark-api", "ark-coding", "ark-agent", "ark-agent-team", "ark-coding-team"} {
		if !seen[id] {
			t.Fatal(id)
		}
	}
}
