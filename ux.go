package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

type aliasEntry struct{ Name, Model string }

var arkAliases = modelCatalogRegistry()["ark-coding"].Aliases

func isArkCoding(p Profile) bool {
	return p.Provider == "Volcengine Ark" && p.Plan == "coding" && p.Endpoint == "https://ark.cn-beijing.volces.com/api/coding"
}
func modelAlias(p Profile, name string) string {
	for _, a := range aliasesFor(p) {
		if a.Name == name {
			return a.Model
		}
	}
	return name
}
func printAliases() {
	fmt.Println("\nAliases (personal Coding Plan only):")
	for _, a := range arkAliases {
		fmt.Printf("  %-12s %s\n", a.Name, a.Model)
	}
}

// Exact saved ID wins. The only shorthand fallback is to the specific personal Coding Plan.
func (a App) resolveProfile(id string) (string, error) {
	if err := validID(id); err != nil {
		return "", err
	}
	if id == "official" {
		return id, nil
	}
	if _, err := a.load(id); err == nil {
		return id, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if id == "ark" {
		if p, err := a.load("ark-coding"); err == nil && isArkCoding(p) {
			return p.ID, nil
		} else if err != nil && !os.IsNotExist(err) {
			return "", err
		}
	}
	return "", fmt.Errorf("profile %q not configured; use mdlgo add PRESET or mdlgo list", id)
}
func privacyEnabled(raw json.RawMessage) bool {
	// Accept only explicit canonical opt-out values in persisted settings; launch env is always 1.
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s == "1"
	}
	return string(raw) == "1"
}
func menuChoice(r *bufio.Reader, w io.Writer, prompt string, n int) (int, error) {
	fmt.Fprint(w, prompt)
	b, e := r.ReadSlice('\n')
	if e != nil {
		return 0, errors.New("selection cancelled")
	}
	s := strings.TrimSpace(string(b))
	if s == "q" || s == "0" {
		return 0, errors.New("selection cancelled")
	}
	v, e := strconv.Atoi(s)
	if e != nil || v < 1 || v > n {
		return 0, errors.New("invalid selection")
	}
	return v, nil
}
func (a *App) pick() error {
	f, e := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if e != nil {
		return errors.New("pick requires a terminal")
	}
	defer f.Close()
	entries, e := os.ReadDir(a.Root + "/profiles")
	if e != nil {
		return e
	}
	ids := []string{"official"}
	for _, x := range entries {
		if strings.HasSuffix(x.Name(), ".json") {
			id := strings.TrimSuffix(x.Name(), ".json")
			if _, e := a.load(id); e != nil {
				return e
			}
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	r := bufio.NewReader(f)
	fmt.Fprintln(f, "Choose configured provider (0/q cancel):")
	for i, id := range ids {
		p, e := a.load(id)
		if e != nil {
			return e
		}
		fmt.Fprintf(f, "  %d. %s (%s) %s  %s\n", i+1, id, p.Plan, p.Model, modelSummary(p, p.Model))
	}
	i, e := menuChoice(r, f, "Provider: ", len(ids))
	if e != nil {
		return e
	}
	id := ids[i-1]
	p, e := a.load(id)
	if e != nil {
		return e
	}
	args := []string{id}
	selected := p.Model
	choices := aliasesFor(p)
	// Reviewed models and fresh explicit plan evidence may be suggested.
	seen := map[string]bool{p.Model: true}
	for _, x := range choices {
		seen[strings.TrimSuffix(x.Model, "[1m]")] = true
	}
	for _, m := range registrySelectableModels(p, true) {
		if m.Status != "alias" && !seen[m.ID] {
			choices = append(choices, aliasEntry{m.ID, m.ID})
			seen[m.ID] = true
		}
	}
	dynamic := map[string]bool{}
	for _, model := range registryDynamicChoices(p, cachedModelRegistry(p, time.Now())) {
		if !seen[model] {
			choices = append(choices, aliasEntry{model, model})
			seen[model] = true
			dynamic[model] = true
		}
	}
	for _, model := range customModelIDs(p) {
		if !seen[model] {
			choices = append(choices, aliasEntry{model, model})
			seen[model] = true
		}
	}
	if len(choices) > 0 {
		fmt.Fprintf(f, "  1. Saved default (%s) %s\n", p.Model, modelSummary(p, p.Model))
		for i, x := range choices {
			if dynamic[x.Model] {
				fmt.Fprintf(f, "  %d. %-12s %s  [discovered; account access unverified; dynamic local budget when evidence permits]\n", i+2, x.Name, x.Model)
			} else {
				fmt.Fprintf(f, "  %d. %-12s %s  %s\n", i+2, x.Name, x.Model, modelSummary(p, x.Model))
			}
		}
		i, e := menuChoice(r, f, "Model (0/q cancel): ", len(choices)+1)
		if e != nil {
			return e
		}
		if i > 1 {
			selected = choices[i-2].Model
			if dynamic[selected] {
				fmt.Fprint(f, "Confirm model access in your plan? Type yes: ")
				line, err := r.ReadSlice('\n')
				if err != nil || strings.TrimSpace(string(line)) != "yes" {
					return errors.New("cancelled")
				}
			}
			args = append(args, selected)
		}
	}
	candidate := selectModel(p, selected)
	if modes := contextOptions(candidate, selected); len(modes) > 0 {
		// Show only context modes compatible with all retained role mappings.
		var allowed []string
		for _, mode := range modes {
			if _, err := applyContext(candidate, mode, "", true); err == nil {
				allowed = append(allowed, mode)
			}
		}
		if len(allowed) > 0 {
			fmt.Fprintln(f, "Choose context configuration (session only; 0/q cancel):")
			fmt.Fprintln(f, "  1. Keep selected model/profile configuration")
			for j, mode := range allowed {
				v, _ := applyContext(candidate, mode, "", true)
				fmt.Fprintf(f, "  %d. %-8s model=%s local-context=%s compact=%s\n", j+2, mode, v.Model, limitLabel("", v.Context, 0), limitLabel("", v.Compact, 0))
			}
			n, err := menuChoice(r, f, "Context (0/q cancel): ", len(allowed)+1)
			if err != nil {
				return err
			}
			if n > 1 {
				mode := allowed[n-2]
				v, _ := applyContext(candidate, mode, "", true)
				if q, ok := policyFor(v, v.Model); ok && q.EligibilityRequired && strings.HasSuffix(v.Model, "[1m]") {
					fmt.Fprint(f, "Confirm eligible membership and possible quota changes? Type yes: ")
					line, err := r.ReadSlice('\n')
					if err != nil || strings.TrimSpace(string(line)) != "yes" {
						return errors.New("cancelled")
					}
					args = append(args, "--accept-extended")
				}
				if mode == "discovered" {
					fmt.Fprint(f, "Use discovered local budget for this session? Type yes: ")
					line, err := r.ReadSlice('\n')
					if err != nil || strings.TrimSpace(string(line)) != "yes" {
						return errors.New("cancelled")
					}
				}
				args = append(args, "--context", mode)
			}
		}
	}
	if e := f.Close(); e != nil {
		return e
	}
	return a.run(args)
}
