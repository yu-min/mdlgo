package main

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// A recommendation is deliberately not an execution entitlement. The local
// budget reserves output space plus a 10% context margin, never adds [1m],
// and never infers provider-specific matched context modes.
type dynamicContextAdvice struct {
	Context int
	Compact int
	Output  int
}

func recommendDynamicContext(p Profile, rows []registryRecord) (dynamicContextAdvice, bool) {
	if p.Auth == "native" || len(p.Roles) != 0 || strings.HasSuffix(p.Model, "[1m]") {
		return dynamicContextAdvice{}, false
	}
	if _, ok := policyFor(p, p.Model); ok {
		return dynamicContextAdvice{}, false
	}
	allowed := false
	for _, id := range registryDynamicChoices(p, rows) {
		if id == p.Model {
			allowed = true
			break
		}
	}
	if !allowed {
		return dynamicContextAdvice{}, false
	}
	row, ok := registryModelEvidence(p, p.Model, rows)
	if !ok || row.Retiring {
		return dynamicContextAdvice{}, false
	}
	// Use only fresh exact-scope observations; do not accept foreign limits.
	trusted := map[lifeSource]bool{}
	for _, src := range lifeSources(p) {
		trusted[src] = true
	}
	filtered := registryRecord{}
	for _, obs := range row.Observations {
		if trusted[obs.Source] && obs.Model.ID == row.ID && !obs.Stale {
			filtered.Observations = append(filtered.Observations, obs)
		}
	}
	limits := registryObservedLimits(filtered)
	if registryLimitConflict(filtered) || limits.ContextK < 128 || limits.OutputK <= 0 {
		return dynamicContextAdvice{}, false
	}
	// Conservative local suggestion, not an API token cap or a billing claim.
	context := limits.ContextK * 1000
	if context > 200000 {
		context = 200000
	}
	output := limits.OutputK * 1000
	compact := (context - context/10 - output) / 1000 * 1000
	if compact < 100000 {
		return dynamicContextAdvice{}, false
	}
	return dynamicContextAdvice{Context: context, Compact: compact, Output: output}, true
}

func printDynamicContextAdvice(w io.Writer, p Profile) {
	advice, ok := recommendDynamicContext(p, cachedModelRegistry(p, time.Now()))
	if !ok {
		return
	}
	fmt.Fprintf(w, "Discovered local budget suggestion: context=%d compact=%d; observed output=%d (review required; no extended mode or account guarantee)\n", advice.Context, advice.Compact, advice.Output)
}

// applyDiscoveredContext computes session values; saved profiles retain only
// the selection intent, never an evidence-derived budget.
func applyDiscoveredContext(p Profile, rows []registryRecord, compact string) (Profile, error) {
	advice, ok := recommendDynamicContext(p, rows)
	if !ok {
		return p, errors.New("no fresh consistent exact-scope dynamic context recommendation")
	}
	if compact != "" && compact != "default" {
		n, err := parseBudget(compact)
		if err != nil || n < 100000 || n > advice.Compact {
			return p, errors.New("compact exceeds dynamic recommendation or is below minimum")
		}
		advice.Compact = n
	}
	p.Context = advice.Context
	p.Compact = advice.Compact
	p.ContextMode = ""
	if err := validate(p); err != nil {
		return p, err
	}
	return p, nil
}

func savedDiscoveredContext(p Profile) bool {
	return p.ContextMode == "discovered"
}

func validateDiscoveredIntent(p Profile) error {
	if p.Auth == "native" || presetIdentity(p) == "" || len(p.Roles) != 0 || strings.HasSuffix(p.Model, "[1m]") || p.Context != 0 || p.Compact != 0 {
		return errors.New("invalid saved discovered context intent")
	}
	if _, ok := policyFor(p, p.Model); ok {
		return errors.New("reviewed context policy takes precedence; choose a reviewed mode")
	}
	return nil
}

// Revalidate the same budget after interactive credential entry. Do not
// silently expand or shrink a user's approved session during the handoff.
func revalidateDynamicSession(p Profile, rows []registryRecord) error {
	advice, ok := recommendDynamicContext(p, rows)
	if !ok || p.Context != advice.Context || p.Compact < 100000 || p.Compact > advice.Compact {
		return errors.New("dynamic context evidence changed or expired during launch; retry")
	}
	return nil
}
