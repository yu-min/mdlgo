package main

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// Context policy is executable configuration, never sourced from the signed
// display-only catalog or public lifecycle cache. Exact access identity only.
//
//go:embed presets/context-policy.json
var contextPolicyJSON []byte

type contextPolicy struct {
	DefaultContext      int    `json:"default_context"`
	LocalCeiling        int    `json:"local_ceiling"`
	ExtendedContext     int    `json:"extended_context"`
	RecommendedCompact  int    `json:"recommended_compact"`
	Source              string `json:"source"`
	EligibilityRequired bool   `json:"eligibility_required"`
	ExtendedAbove       int    `json:"extended_above"`
	MatchedPair         bool   `json:"matched_pair"`
	Reviewed            string `json:"reviewed"`
}

func contextPolicies() map[string]map[string]contextPolicy {
	var m map[string]map[string]contextPolicy
	if e := strictJSON(contextPolicyJSON, &m); e != nil {
		panic("invalid context policy registry")
	}
	return m
}
func policyFor(p Profile, model string) (contextPolicy, bool) {
	q, ok := contextPolicies()[presetIdentity(p)][strings.TrimSuffix(model, "[1m]")]
	return q, ok
}

// Decimal suffixes are local budgets, not guessed provider token counts.
// 1m in --context is a provider-specific extended mode, not a numeric alias.
func parseBudget(s string) (int, error) {
	if s == "" || len(s) > 12 {
		return 0, errors.New("invalid token budget")
	}
	factor := 1
	if strings.HasSuffix(s, "k") {
		factor = 1000
		s = strings.TrimSuffix(s, "k")
	} else if strings.HasSuffix(s, "m") {
		factor = 1000000
		s = strings.TrimSuffix(s, "m")
	}
	if s == "" {
		return 0, errors.New("invalid token budget")
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, errors.New("invalid token budget")
		}
	}
	n, e := strconv.Atoi(s)
	if e != nil || n > 10000000/factor || n < 1 {
		return 0, errors.New("invalid token budget")
	}
	return n * factor, nil
}
func contextOptions(p Profile, model string) []string {
	q, ok := policyFor(p, model)
	if !ok {
		if _, ok := recommendDynamicContext(selectModel(p, model), cachedModelRegistry(p, time.Now())); ok {
			return []string{"discovered", "reset"}
		}
		if savedDiscoveredContext(selectModel(p, model)) {
			return []string{"reset"}
		}
		return nil
	}
	if q.MatchedPair {
		return []string{"default", "max", "256k", "1m"}
	}
	out := []string{"default", "max"}
	for _, s := range []string{"128k", "200k", "256k", "512k"} {
		n, _ := parseBudget(s)
		if n <= numericCeiling(q) {
			out = append(out, s)
		}
	}
	if q.ExtendedContext > 0 {
		out = append(out, "1m")
	}
	return out
}
func numericCeiling(q contextPolicy) int {
	// Kimi's extended tier is not a smaller local window. Require explicit max/1m.
	if q.DefaultContext > 0 && q.EligibilityRequired {
		return q.DefaultContext
	}
	return q.LocalCeiling
}
func contextModeFor(q contextPolicy, base, mode string) (string, int, int, error) {
	if q.MatchedPair {
		switch mode {
		case "default", "256k", "262144":
			return base, q.DefaultContext, q.DefaultContext, nil
		case "max", "1m", "1048576":
			return base + "[1m]", q.ExtendedContext, q.RecommendedCompact, nil
		default:
			return "", 0, 0, errors.New("this provider requires matched standard or extended configuration; use default/256k or max/1m")
		}
	}
	switch mode {
	case "default":
		return base, q.DefaultContext, q.DefaultContext, nil
	case "max", "1m":
		if q.ExtendedContext > 0 {
			return base + "[1m]", q.ExtendedContext, q.RecommendedCompact, nil
		}
		if mode == "1m" {
			return "", 0, 0, errors.New("1M mode not supported by this policy")
		}
		return base, q.LocalCeiling, q.RecommendedCompact, nil
	default:
		n, e := parseBudget(mode)
		if e != nil || n < 100000 || n > numericCeiling(q) {
			return "", 0, 0, errors.New("local context budget outside supported policy (100000 minimum); use max or 1m for extended mode")
		}
		// Numeric mode sets a Claude Code local budget. For long windows, retain
		// the provider's extended suffix; the compact window is independently set.
		if q.ExtendedContext > 0 && q.ExtendedAbove > 0 && n > q.ExtendedAbove {
			base += "[1m]"
		}
		return base, n, n, nil
	}
}
func contextBudgetLimit(p Profile, model string) (int, bool) {
	q, ok := policyFor(p, model)
	if !ok {
		return 0, false
	}
	if strings.HasSuffix(model, "[1m]") {
		if q.ExtendedContext == 0 {
			return 0, true
		}
		return q.ExtendedContext, true
	}
	if q.EligibilityRequired && q.DefaultContext > 0 {
		return q.DefaultContext, true
	}
	return q.LocalCeiling, true
}

// Validates new selections and known bounds for existing profiles. No remote
// metadata, guessed maximum, account lookup or credential access.
func validateContextBounds(p Profile) error {
	if savedDiscoveredContext(p) {
		return validateDiscoveredIntent(p)
	}
	if p.Auth == "native" {
		if p.ContextMode != "" || p.Context != 0 || p.Compact != 0 {
			return errors.New("native context settings remain under Claude Code control")
		}
		return nil
	}
	if p.ContextMode != "" {
		q, ok := policyFor(p, p.Model)
		if !ok {
			return errors.New("saved context mode has no exact-scope policy")
		}
		m, n, c, e := contextModeFor(q, strings.TrimSuffix(p.Model, "[1m]"), p.ContextMode)
		if q.MatchedPair && p.Compact != c {
			return errors.New("this provider requires matching context and compact values")
		}
		if !q.MatchedPair && (p.Compact > 1000000 || (p.Compact > 0 && p.Compact < 100000)) {
			return errors.New("invalid compact budget for selected context mode")
		}
		if e != nil || m != p.Model || n != p.Context {
			return errors.New("saved context mode does not match model and local budget")
		}
	}
	for _, m := range append([]string{p.Model}, roleModels(p)...) {
		limit, ok := contextBudgetLimit(p, m)
		if !ok {
			if p.ContextMode != "" {
				return errors.New("role lacks exact-scope context policy; select a compatible role model")
			}
			continue
		}
		if limit == 0 || p.Context > limit || p.Compact > limit {
			return fmt.Errorf("context/compact exceeds known policy for %s", m)
		}
		q, _ := policyFor(p, m)
		if q.MatchedPair && ((p.Context != 0 && p.Context != limit) || (p.Compact != 0 && p.Compact != limit)) {
			return fmt.Errorf("model %s requires matched context and compact values", m)
		}
		if p.ContextMode != "" {
			want, n, c, err := contextModeFor(q, strings.TrimSuffix(m, "[1m]"), p.ContextMode)
			if err != nil || want != m || n != p.Context || (q.MatchedPair && p.Compact != c) {
				return fmt.Errorf("role %s incompatible with selected context mode", m)
			}
		}
	}
	return nil
}
func roleModels(p Profile) []string {
	out := []string{}
	for _, m := range p.Roles {
		out = append(out, m)
	}
	return out
}
func selectModel(p Profile, model string) Profile {
	if model != p.Model {
		p.Model = model
		p.Roles = nil
		p.Context = 0
		p.Compact = 0
		p.ContextMode = ""
		p.Effort = ""
	}
	return p
}

// Pure preparation, also used by preview/verify and permanent set. Never
// modifies the input's role map, credentials or access identity.
func applyContext(p Profile, mode, compact string, accept bool) (Profile, error) {
	if mode == "reset" {
		if q, ok := policyFor(p, p.Model); ok && q.MatchedPair {
			return p, errors.New("matched provider configuration requires a reviewed default or max mode")
		}
		if p.Auth == "native" {
			return p, errors.New("native context is managed by Claude Code")
		}
		if compact != "" {
			return p, errors.New("reset does not accept a compact override")
		}
		p.ContextMode = ""
		p.Context = 0
		p.Compact = 0
		return p, validate(p)
	}
	if mode == "discovered" || (mode == "" && savedDiscoveredContext(p)) {
		return applyDiscoveredContext(p, cachedModelRegistry(p, time.Now()), compact)
	}
	if mode == "" && compact == "" {
		return p, validateContextBounds(p)
	}
	if p.Auth == "native" {
		return p, errors.New("native context is managed by Claude Code")
	}
	q, known := policyFor(p, p.Model)
	if mode != "" {
		if !known {
			return p, errors.New("no reviewed context switching policy for this exact model and plan")
		}
		base := strings.TrimSuffix(p.Model, "[1m]")
		m, n, c, e := contextModeFor(q, base, mode)
		if e != nil {
			return p, e
		}
		if q.EligibilityRequired && strings.HasSuffix(m, "[1m]") && !accept {
			return p, errors.New("extended context requires eligible membership; add --accept-extended after confirming entitlement and quota")
		}
		roles := map[string]string{}
		for role, old := range p.Roles {
			rq, ok := policyFor(p, old)
			if !ok {
				return p, fmt.Errorf("role %s has no reviewed context policy", role)
			}
			rm, rn, _, e := contextModeFor(rq, strings.TrimSuffix(old, "[1m]"), mode)
			if e != nil || rn != n || rq.EligibilityRequired && strings.HasSuffix(rm, "[1m]") && !accept {
				return p, fmt.Errorf("role %s cannot share selected context configuration", role)
			}
			roles[role] = rm
		}
		p.Model = m
		p.Context = n
		p.Compact = c
		p.ContextMode = mode
		p.Roles = roles
	}
	if compact != "" {
		// Without a known model maximum, permit only lowering a previously
		// configured local compact budget; never expand an unknown ceiling.
		ceiling, ok := contextBudgetLimit(p, p.Model)
		if ok && !strings.HasSuffix(p.Model, "[1m]") && q.DefaultContext == 0 && q.ExtendedAbove > 0 && p.Context == 0 && p.Compact == 0 {
			ceiling = q.ExtendedAbove
		}
		if !ok {
			ceiling = p.Compact
			if p.Context > 0 && (ceiling == 0 || p.Context < ceiling) {
				ceiling = p.Context
			}
		}
		if p.Context > 0 && (ceiling == 0 || p.Context < ceiling) {
			ceiling = p.Context
		}
		for _, m := range roleModels(p) {
			if rlimit, ok := contextBudgetLimit(p, m); ok {
				if rlimit < ceiling {
					ceiling = rlimit
				}
			} else if p.Compact == 0 {
				ceiling = 0
			} else if p.Compact < ceiling {
				ceiling = p.Compact
			}
		}
		if compact == "default" {
			if !known {
				return p, errors.New("no reviewed compact default; retain current profile configuration")
			}
			if p.ContextMode != "" {
				_, _, p.Compact, _ = contextModeFor(q, strings.TrimSuffix(p.Model, "[1m]"), p.ContextMode)
			} else if strings.HasSuffix(p.Model, "[1m]") {
				p.Compact = q.RecommendedCompact
			} else {
				p.Compact = q.DefaultContext
			}
			if p.Compact > 0 && (ceiling == 0 || p.Compact > ceiling) {
				return p, errors.New("reviewed compact default exceeds current model or role budget")
			}
		} else {
			n, e := parseBudget(compact)
			maxCompact := 1000000
			if known && q.MatchedPair {
				want := q.DefaultContext
				if strings.HasSuffix(p.Model, "[1m]") {
					want = q.ExtendedContext
				}
				if compact == "1m" && want == q.ExtendedContext {
					n = want
				}
				if compact == "256k" && want == q.DefaultContext {
					n = want
				}
				if n != want {
					return p, errors.New("provider requires matching compact/context; use --compact default or exact matched value")
				}
				maxCompact = want
			}
			if e != nil || n < 100000 || n > maxCompact || ceiling == 0 || n > ceiling {
				return p, errors.New("compact window outside reviewed local budget (100000..1000000 tokens)")
			}
			p.Compact = n
		}
	}
	if e := validate(p); e != nil {
		return p, e
	}
	return p, validateContextBounds(p)
}
func printContext(w io.Writer, p Profile) {
	printDynamicContextAdvice(w, p)
	if q, ok := policyFor(p, p.Model); ok {
		fmt.Fprintf(w, "Context modes: %s; provider standard=%s; reviewed local ceiling=%d\n", strings.Join(contextOptions(p, p.Model), ", "), limitLabel("", q.DefaultContext, 0), q.LocalCeiling)
		fmt.Fprintf(w, "  Context policy: %s (review: %s)\n", q.Source, q.Reviewed)
		if q.MatchedPair {
			fmt.Fprintln(w, "  Use provider-matched context/compact values; Claude Code version may clamp or interpret them differently.")
		}
		if q.EligibilityRequired {
			fmt.Fprintln(w, "Extended mode requires eligible membership; no account validation.")
		}
	}
	if strings.HasSuffix(p.Model, "[1m]") && p.Context > 0 && p.Context < 1000000 {
		fmt.Fprintln(w, "Extended model suffix may take precedence over local context override; auto-compact is the requested smaller local window.")
	}
	compact := p.Compact
	if compact == 0 {
		compact = p.Context
	}
	fmt.Fprintf(w, "Selected context mode=%s; configured context=%s; auto-compact=%s (local configuration, not a server-side cap)\n", limitLabel(p.ContextMode, 0, 0), limitLabel("", p.Context, 0), limitLabel("", compact, 0))
}
func (a App) contextCommand(args []string) error {
	if len(args) < 2 {
		return errors.New("usage: mdlgo context show ID | preview|set ID MODE [--compact N|default] [--accept-extended]")
	}
	id, e := a.resolveProfile(args[1])
	if e != nil {
		return e
	}
	p, e := a.load(id)
	if e != nil {
		return e
	}
	if args[0] == "show" && len(args) == 2 {
		fmt.Println("Model:", p.Model)
		printContext(os.Stdout, p)
		return nil
	}
	if (args[0] != "set" && args[0] != "preview") || len(args) < 3 {
		return errors.New("expected context show, preview or set")
	}
	f := fs("context set")
	compact := f.String("compact", "", "")
	accept := f.Bool("accept-extended", false, "")
	if e = f.Parse(args[3:]); e != nil || f.NArg() != 0 {
		return errors.New("invalid context set flags")
	}
	mode := args[2]
	if mode == "keep" {
		if *compact == "" {
			return errors.New("keep requires --compact")
		}
		mode = ""
	} else if mode == "" {
		return errors.New("missing context mode")
	}
	if args[0] == "set" && mode == "" && savedDiscoveredContext(p) {
		return errors.New("saved discovered mode uses fresh budgets; use a session compact override")
	}
	if args[0] == "set" && mode == "discovered" && *compact != "" && *compact != "default" {
		return errors.New("saved discovered mode does not persist fixed compact overrides; use a session override")
	}
	p, e = applyContext(p, mode, *compact, *accept)
	if e != nil {
		return e
	}
	if args[0] == "set" {
		if mode == "discovered" {
			p.ContextMode = "discovered"
			p.Context = 0
			p.Compact = 0
			if e = validate(p); e != nil {
				return e
			}
		}
		if e = writeJSON(a.profilePath(id), p); e != nil {
			return e
		}
	}
	fmt.Println("Model:", p.Model)
	printContext(os.Stdout, p)
	return nil
}
