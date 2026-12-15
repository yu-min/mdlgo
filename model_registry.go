package main

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

// Registry observations are evidence, not authorization or launch policy.
type registryObservation struct {
	Model    lifeModel
	Source   lifeSource
	Observed int64
	Stale    bool
}

type registryRecord struct {
	ID           string
	Reviewed     *catalogModel
	Observations []registryObservation
	Retiring     bool
}

// buildModelRegistry is pure and scoped to the exact provider/plan identity.
// Never merge limits into reviewed policy; preserve conflicting evidence.
func buildModelRegistry(p Profile, base catalogEntry, states map[lifeSource]lifeState, now time.Time) []registryRecord {
	records := map[string]*registryRecord{}
	for _, m := range base.Models {
		copyModel := m
		records[m.ID] = &registryRecord{ID: m.ID, Reviewed: &copyModel}
	}
	retiring := map[string]bool{}
	for src, state := range states {
		if state.Success <= 0 || state.Success > now.Unix() || src.Kind == "document" {
			continue
		}
		for id, m := range state.Models {
			if id == m.ID && lifeChatID(id) && modelRE.MatchString(id) && (m.Retirement > 0 || m.Status == "retired" || m.Status == "deprecated" || m.Status == "legacy") {
				retiring[id] = true
			}
		}
	}
	for src, state := range states {
		if state.Success <= 0 || state.Success > now.Unix() || src.Kind == "document" || src.Kind == "retirement" || src.Kind == "mimo-retirement" {
			continue
		}
		for id, m := range state.Models {
			if id != m.ID || !lifeChatID(id) || !modelRE.MatchString(id) || rejectRemovedModels(Profile{Model: id}) != nil || state.Missing[id] != 0 || m.Status == "retired" || (m.Retirement > 0 && m.Retirement <= now.Unix()) {
				continue
			}
			if records[id] == nil {
				records[id] = &registryRecord{ID: id}
			}
			records[id].Observations = append(records[id].Observations, registryObservation{Model: m, Source: src, Observed: state.Success, Stale: state.Failed || now.Sub(time.Unix(state.Success, 0)) >= lifeTTL})
		}
	}
	for id := range retiring {
		if records[id] == nil {
			records[id] = &registryRecord{ID: id}
		}
	}
	var result []registryRecord
	for _, r := range records {
		r.Retiring = retiring[r.ID]
		sort.Slice(r.Observations, func(i, j int) bool {
			return r.Observations[i].Source.ID < r.Observations[j].Source.ID
		})
		result = append(result, *r)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

func cachedModelRegistry(p Profile, now time.Time) []registryRecord {
	states := map[lifeSource]lifeState{}
	if a, err := completionApp(); err == nil {
		for _, src := range lifeSources(p) {
			if state, err := a.lifeRead(src); err == nil {
				states[src] = state
			}
		}
	}
	return buildModelRegistry(p, displayCatalog()[presetIdentity(p)], states, now)
}

func observedLimit(k int) string {
	if k <= 0 || k > 100000 {
		return "unknown"
	}
	return fmt.Sprintf("%dK", k)
}

// One line per model, with separate source evidence rather than guessed consensus.
func printRegistryEvidence(w io.Writer, p Profile, rows []registryRecord) {
	dynamic := map[string]bool{}
	for _, id := range registryDynamicChoices(p, rows) {
		dynamic[id] = true
	}
	for _, row := range rows {
		if row.Retiring {
			fmt.Fprintf(w, "[lifecycle] %s: %s; retirement or deprecation evidence present\n", p.ID, row.ID)
		}
		if len(row.Observations) == 0 {
			continue
		}
		if registryLimitConflict(row) {
			fmt.Fprintf(w, "[conflict] %s: %s; observed limits disagree\n", p.ID, row.ID)
		}
		if row.Reviewed == nil {
			if dynamic[row.ID] {
				fmt.Fprintf(w, "[candidate] %s: %s; selectable suggestion; account access unverified\n", p.ID, row.ID)
			} else {
				fmt.Fprintf(w, "[candidate] %s: %s; eligibility unverified; not selectable automatically\n", p.ID, row.ID)
			}
		} else {
			fmt.Fprintf(w, "[observed] %s: %s; reviewed limits remain unchanged\n", p.ID, row.ID)
		}
		fmt.Fprintln(w, " ", registryObservedSummary(row))
		for _, obs := range row.Observations {
			freshness := "fresh"
			if obs.Stale {
				freshness = "stale"
			}
			fmt.Fprintf(w, "  context=%s output=%s; observed=%s; source=%s; freshness=%s\n", observedLimit(obs.Model.ContextK), observedLimit(obs.Model.OutputK), time.Unix(obs.Observed, 0).UTC().Format(time.RFC3339), obs.Source.URL, freshness)
		}
	}
}

// Selection authority comes only from the embedded catalog. Signed display
// metadata and observations cannot grant extended context or plan eligibility.
func registrySelectableModels(p Profile, includePreview bool) []catalogModel {
	var out []catalogModel
	for _, m := range modelCatalogRegistry()[presetIdentity(p)].Models {
		if !modelRE.MatchString(m.ID) || rejectRemovedModels(Profile{Model: m.ID}) != nil {
			continue
		}
		if m.Status == "active" || m.Status == "alias" || (includePreview && (m.Status == "preview" || m.Status == "unverified")) {
			out = append(out, m)
		}
	}
	return out
}

// A public plan listing permits discovery in the UI, not account entitlement.
// Restrict automatic suggestions to explicit positive plan evidence.
func registryDynamicChoices(p Profile, rows []registryRecord) []string {
	if p.Auth == "native" || presetIdentity(p) == "" {
		return nil
	}
	trusted := map[lifeSource]bool{}
	for _, src := range lifeSources(p) {
		trusted[src] = true
	}
	var out []string
	for _, row := range rows {
		if row.Reviewed != nil || row.Retiring || strings.HasSuffix(row.ID, "[1m]") || !lifeChatID(row.ID) || !modelRE.MatchString(row.ID) || rejectRemovedModels(Profile{Model: row.ID}) != nil || modelAlias(p, row.ID) != row.ID {
			continue
		}
		positive, blocked := false, false
		scoped := registryRecord{ID: row.ID}
		for _, obs := range row.Observations {
			if !trusted[obs.Source] || obs.Model.ID != row.ID {
				continue
			}
			scoped.Observations = append(scoped.Observations, obs)
			if obs.Model.Status == "deprecated" || obs.Model.Status == "legacy" || obs.Model.Status == "retired" || obs.Model.Retirement > 0 {
				blocked = true
			}
			if obs.Stale || obs.Model.Status != "active" {
				continue
			}
			switch obs.Source.Kind {
			case "glm-plan":
				positive = positive || (obs.Model.Status == "active" && obs.Model.Eligibility == "all documented personal tiers")
			case "minimax-api", "mimo-api":
				positive = positive || (obs.Model.Status == "active" && obs.Model.Eligibility == "documented API model")
			case "mimo-token":
				positive = positive || (obs.Model.Status == "active" && obs.Model.Eligibility == "documented token-plan model")
			case "deepseek-featured":
				positive = positive || obs.Model.Eligibility == "documented API model; account access not checked"
			case "glm-featured":
				positive = positive || (obs.Model.Eligibility == "featured API model; not exhaustive" && obs.Model.ContextK > 0)
			case "minimax-plan":
				positive = positive || obs.Model.Eligibility == "recommended integration example; plan inventory unconfirmed"
			case "anthropic":
				positive = positive || obs.Model.Status == "active"
			case "qwen-api":
				positive = positive || obs.Model.Eligibility == "documented Alibaba Messages model; region unverified"
			case "qwen-token":
				positive = positive || obs.Model.Eligibility == "documented Alibaba Token Plan text model; edition unverified"
			case "qwen-plan":
				positive = positive || obs.Model.Eligibility == "documented Qwen coding plan model"
			case "kimi-api":
				positive = positive || obs.Model.Eligibility == "documented Kimi API integration example"
			case "kimi-messages":
				positive = positive || obs.Model.Eligibility == "documented Kimi Messages model; account unverified"
			case "openrouter":
				// Native Claude or a documented gateway candidate; never claim runtime compatibility.
				positive = positive || (obs.Model.ContextK > 0 && ((strings.HasPrefix(row.ID, "anthropic/claude-") && obs.Model.Eligibility == "public text model; account and routing unverified") || (obs.Model.Eligibility == "Messages gateway candidate; runtime and routing unverified" && obs.Model.Capabilities == "text input/output; tools; tool_choice")))
			case "kimi":
				positive = positive || (obs.Model.Status == "active" && obs.Model.Eligibility == "documented Kimi Code model")
			case "ark", "ark-agent":
				positive = positive || (obs.Model.Status == "active" && obs.Model.Eligibility == "documented plan model; tier unverified" && obs.Model.ContextK > 0)
			}
		}
		if positive && !blocked && !registryLimitConflict(scoped) {
			out = append(out, row.ID)
		}
	}
	return out
}

// Effective observed limits are for display only. Unknown and stale evidence
// never override the reviewed execution policy.
type registryLimits struct {
	ContextK, OutputK               int
	ContextConflict, OutputConflict bool
}

func registryObservedLimits(row registryRecord) registryLimits {
	var result registryLimits
	for _, obs := range row.Observations {
		if obs.Stale {
			continue
		}
		c, o := obs.Model.ContextK, obs.Model.OutputK
		if c < 0 || c > 100000 {
			result.ContextConflict = true
		}
		if o < 0 || o > 100000 {
			result.OutputConflict = true
		}
		if c > 0 && c <= 100000 {
			if result.ContextK != 0 && result.ContextK != c {
				result.ContextConflict = true
			}
			result.ContextK = c
		}
		if o > 0 && o <= 100000 {
			if result.OutputK != 0 && result.OutputK != o {
				result.OutputConflict = true
			}
			result.OutputK = o
		}
	}
	if result.ContextConflict {
		result.ContextK = 0
	}
	if result.OutputConflict {
		result.OutputK = 0
	}
	return result
}

func registryLimitConflict(row registryRecord) bool {
	limits := registryObservedLimits(row)
	return limits.ContextConflict || limits.OutputConflict || (limits.ContextK > 0 && limits.OutputK > limits.ContextK)
}

func registryLimitLabel(k int, conflict bool) string {
	if conflict {
		return "conflicting"
	}
	return observedLimit(k)
}

func registryObservedSummary(row registryRecord) string {
	limits := registryObservedLimits(row)
	summary := fmt.Sprintf("observed context=%s output=%s (display only)", registryLimitLabel(limits.ContextK, limits.ContextConflict), registryLimitLabel(limits.OutputK, limits.OutputConflict))
	if limits.ContextK > 0 && limits.OutputK > limits.ContextK {
		summary += "; output exceeds context; inconsistent evidence"
	}
	return summary
}

func registryModelEvidence(p Profile, model string, rows []registryRecord) (registryRecord, bool) {
	id := strings.TrimSuffix(modelAlias(p, model), "[1m]")
	for _, row := range rows {
		if row.ID == id && (len(row.Observations) > 0 || row.Retiring) {
			return row, true
		}
	}
	return registryRecord{}, false
}
