package main

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// Model capabilities from the personal Coding Plan documentation supplied for
// this release. The documented list is not proof of an account's entitlements.
type catalogModel struct {
	ID                                                                    string
	ContextK, OutputK                                                     int
	Modalities                                                            string
	Status                                                                string
	ContextLabel, OutputLabel, InputLabel                                 string
	ContextTokens, StandardContextTokens, MaxInputTokens, MaxOutputTokens int
	SourceURL, Checked, Evidence, Eligibility                             string
}

//go:embed presets/model-catalog.json
var modelCatalogJSON []byte

type catalogEntry struct {
	Models  []catalogModel
	Aliases []aliasEntry
}

func modelCatalogRegistry() map[string]catalogEntry {
	var v map[string]catalogEntry
	if err := strictJSON(modelCatalogJSON, &v); err != nil {
		panic("invalid model catalog")
	}
	return v
}

var arkCatalog = modelCatalogRegistry()["ark-coding"].Models

func capability(p Profile, model string) (catalogModel, bool) {
	return findCapability(modelCatalogRegistry(), p, model)
}
func findCapability(reg map[string]catalogEntry, p Profile, model string) (catalogModel, bool) {
	base := strings.TrimSuffix(modelAlias(p, model), "[1m]")
	for _, m := range reg[presetIdentity(p)].Models {
		if m.ID == base {
			return m, true
		}
	}
	return catalogModel{}, false
}
func limitLabel(label string, exact, k int) string {
	if label != "" {
		return label
	}
	if exact > 0 {
		return fmt.Sprint(exact)
	}
	if k > 0 {
		return fmt.Sprintf("%dK", k)
	}
	return "unknown"
}
func capLabels(m catalogModel) (string, string, string) {
	return limitLabel(m.ContextLabel, m.ContextTokens, m.ContextK), limitLabel(m.InputLabel, m.MaxInputTokens, 0), limitLabel(m.OutputLabel, m.MaxOutputTokens, m.OutputK)
}
func modelSummary(p Profile, model string) string {
	m, ok := findCapability(displayCatalog(), p, model)
	summary := "context=unknown output=unknown"
	if ok {
		c, _, o := capLabels(m)
		summary = fmt.Sprintf("context=%s output=%s", c, o)
	}
	if row, found := registryModelEvidence(p, model, cachedModelRegistry(p, time.Now())); found {
		summary += "; " + registryObservedSummary(row)
		if row.Retiring {
			summary += "; retirement warning"
		}
	}
	if custom := customModelSummary(p, model); custom != "" {
		summary += "; " + custom
	}
	return summary
}
func printCapability(w io.Writer, p Profile, model string) {
	if custom := customModelSummary(p, model); custom != "" {
		fmt.Fprintln(w, custom)
	}
	m, ok := findCapability(displayCatalog(), p, model)
	if row, found := registryModelEvidence(p, model, cachedModelRegistry(p, time.Now())); found {
		printRegistryEvidence(w, p, []registryRecord{row})
	}
	if !ok {
		fmt.Fprintln(w, "Model limits: unknown (no reviewed exact-scope catalog evidence)")
		return
	}
	c, i, o := capLabels(m)
	fmt.Fprintf(w, "Model limits: context=%s max-input=%s max-output=%s; modalities=%s; status=%s; evidence=%s\n", c, i, o, limitLabel(m.Modalities, 0, 0), m.Status, m.Evidence)
	if m.ContextTokens > 0 {
		fmt.Fprintf(w, "  Exact maximum context: %d tokens\n", m.ContextTokens)
	}
	if m.Eligibility != "" {
		fmt.Fprintln(w, "  Eligibility:", m.Eligibility)
	}
	if m.SourceURL != "" {
		fmt.Fprintf(w, "  Source: %s (review: %s)\n", m.SourceURL, limitLabel(m.Checked, 0, 0))
	}
}
func printCatalog(p Profile) {
	entry := displayCatalog()[p.ID]
	fmt.Printf("Preset: %s (%s)\n", p.ID, p.Plan)
	fmt.Printf("%-32s %-24s %-24s %-24s %-14s %s\n", "MODEL", "CONTEXT", "MAX INPUT", "MAX OUTPUT", "STATUS", "INPUT MODALITIES")
	for _, m := range entry.Models {
		c, i, o := capLabels(m)
		fmt.Printf("%-32s %-24s %-24s %-24s %-14s %s\n", m.ID, c, i, o, m.Status, limitLabel(m.Modalities, 0, 0))
		if q, ok := policyFor(p, m.ID); ok {
			fmt.Printf("  Context modes: %s; provider standard=%s; reviewed local ceiling=%d\n", strings.Join(contextOptions(p, m.ID), ", "), limitLabel("", q.DefaultContext, 0), q.LocalCeiling)
		}
		if m.Eligibility != "" {
			fmt.Println("  Eligibility:", m.Eligibility)
		}
		if m.SourceURL != "" {
			fmt.Printf("  %s; %s; reviewed %s\n", m.SourceURL, m.Evidence, limitLabel(m.Checked, 0, 0))
		}
	}
	if len(entry.Models) == 0 {
		fmt.Println("No fixed model catalog for this preset; limits depend on selected model.")
	}
	if len(entry.Aliases) > 0 {
		printAliases()
	}
	fmt.Printf("Preset context override=%s; auto-compact=%s\n", limitLabel("", p.Context, 0), limitLabel("", p.Compact, 0))
	printRegistryEvidence(os.Stdout, p, cachedModelRegistry(p, time.Now()))
	fmt.Fprintln(os.Stdout, "Public specifications only; no account validation. Unknown is not zero; [1m] does not upgrade entitlement.")
}

// Keep rejected IDs out of the selectable catalog, but fail closed on manual
// entry or stale saved mappings. Exact matching preserves newer Kimi models.
func rejectRemovedModels(p Profile) error {
	check := func(model string) error {
		switch strings.TrimSuffix(model, "[1m]") {
		case "kimi-k3":
			return errors.New("model removed from MDLGo: select kimi-k3.1-pro or another available model")
		case "doubao-embedding-vision":
			return errors.New("embedding model is not a Claude Code chat model")
		}
		return nil
	}
	if err := check(p.Model); err != nil {
		return err
	}
	for _, role := range []string{"opus", "sonnet", "haiku", "fable", "subagent"} {
		if err := check(p.Roles[role]); err != nil {
			return fmt.Errorf("%s mapping: %w", role, err)
		}
	}
	return nil
}
func configureCatalog(p *Profile) error {
	if err := rejectRemovedModels(*p); err != nil {
		return err
	}
	// Do not assume identical availability in enterprise or Agent Plan accounts.
	if presetIdentity(*p) != "ark-coding" {
		return nil
	}
	base := strings.TrimSuffix(p.Model, "[1m]")
	extended := base != p.Model
	for _, m := range arkCatalog {
		if m.ID == base {
			if extended {
				if m.ContextK < 1024 || (m.Status != "active" && m.Status != "preview") {
					return errors.New("1M context not supported by this catalog entry")
				}
				if p.Compact == 0 && p.ContextMode == "" {
					p.Compact = 1000000
					if p.Context > 0 && p.Context < p.Compact {
						p.Compact = p.Context
					}
				}
			}
			return nil
		}
	}
	if extended {
		return errors.New("1M context is not confirmed for this model in the personal Coding Plan catalog")
	}
	return nil
}
func validateCredential(p Profile, key []byte) error {
	if len(key) == 0 || len(key) > 8192 || bytes.ContainsAny(key, "\r\n\x00") {
		return errors.New("invalid API credential")
	}
	if p.Provider == "Xiaomi MiMo" {
		token := (bytes.HasPrefix(key, []byte("tp-")) && len(key) > 3) || (bytes.HasPrefix(key, []byte("ttp-")) && len(key) > 4)
		if p.Plan == "token" && !token {
			return errors.New("MiMo Token Plan expects an individual tp- or team ttp- key")
		}
		if p.Plan == "api" && token {
			return errors.New("MiMo Token Plan key cannot be used with the pay-as-you-go profile")
		}
	}
	return nil
}

// Preserve JSON output for providers/show consumers, with optional metadata.
func profileDisplay(p Profile) any {
	type display struct {
		Profile
		Capability    *catalogModel  `json:"model_capability"`
		ContextPolicy *contextPolicy `json:"context_policy,omitempty"`
		ContextModes  []string       `json:"context_modes,omitempty"`
	}
	v := display{Profile: p}
	if m, ok := findCapability(displayCatalog(), p, p.Model); ok {
		v.Capability = &m
	}
	if q, ok := policyFor(p, p.Model); ok {
		v.ContextPolicy = &q
		v.ContextModes = contextOptions(p, p.Model)
	}
	return v
}
