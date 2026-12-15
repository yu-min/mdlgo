package main

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

var aliasRE = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
var commands = []string{"add", "alias", "completion", "context", "current", "del", "doctor", "help", "init", "key", "list", "model", "models", "onboarding", "pick", "providers", "remove", "run", "show", "update-check", "use", "version", "test"}

func reservedProfile(id string) bool {
	if id == "official" {
		return true
	}
	for _, c := range commands {
		if c == id {
			return true
		}
	}
	return false
}
func aliasesFor(p Profile) []aliasEntry {
	var result []aliasEntry
	if isArkCoding(p) {
		result = append(result, arkAliases...)
	}
	var keys []string
	for k := range p.Aliases {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		result = append(result, aliasEntry{k, p.Aliases[k]})
	}
	return result
}
func validateAliases(p Profile) error {
	if len(p.Aliases) > 64 {
		return errors.New("at most 64 custom aliases per profile")
	}
	if len(p.Aliases) == 0 {
		return nil
	}
	for name, target := range p.Aliases {
		if !aliasRE.MatchString(name) || !modelRE.MatchString(target) || name == target {
			return errors.New("invalid alias name or target")
		}
		if p.Model == name {
			return errors.New("alias shadows saved model")
		}
		for _, m := range p.Roles {
			if name == m {
				return errors.New("alias shadows role model")
			}
		}
		for _, m := range modelCatalogRegistry()[presetIdentity(p)].Models {
			if name == m.ID {
				return errors.New("alias shadows catalog model")
			}
		}
		if _, ok := p.Aliases[target]; ok {
			return errors.New("alias chains are not allowed")
		}
		if isArkCoding(p) {
			for _, x := range arkAliases {
				if x.Name == name || x.Name == target {
					return errors.New("alias conflicts with built-in alias; use a different name or full model ID")
				}
			}
		}
		candidate := p
		candidate.Model = target
		candidate.Roles = nil
		candidate.Aliases = nil
		candidate.Context = 0
		candidate.ContextMode = ""
		candidate.Compact = 0
		candidate.Effort = ""
		if err := configureCatalog(&candidate); err != nil {
			return fmt.Errorf("alias %s: %w", name, err)
		}
	}
	return nil
}
func (a App) aliasCommand(args []string) error {
	if len(args) < 2 {
		return errors.New("usage: mdlgo alias list ID | set ID ALIAS MODEL | del ID ALIAS")
	}
	id, e := a.resolveProfile(args[1])
	if e != nil {
		return e
	}
	p, e := a.load(id)
	if e != nil {
		return e
	}
	if p.Auth == "native" {
		return errors.New("native profile does not support model aliases")
	}
	switch args[0] {
	case "list":
		if len(args) != 2 {
			return errors.New("usage: mdlgo alias list ID")
		}
		for _, x := range aliasesFor(p) {
			kind := "built-in"
			if _, ok := p.Aliases[x.Name]; ok {
				kind = "custom"
			}
			fmt.Printf("%-32s %-40s %s\n", x.Name, x.Model, kind)
		}
		return nil
	case "set":
		if len(args) != 4 {
			return errors.New("usage: mdlgo alias set ID ALIAS MODEL")
		}
		if p.Aliases == nil {
			p.Aliases = map[string]string{}
		}
		// Resolve built-in aliases for convenience, but persist literal model IDs, not references.
		target := args[3]
		if isArkCoding(p) {
			for _, x := range arkAliases {
				if x.Name == target {
					target = x.Model
					break
				}
			}
		}
		p.Aliases[args[2]] = target
		if e = validate(p); e != nil {
			return e
		}
		if e = writeJSON(a.profilePath(id), p); e != nil {
			return e
		}
		fmt.Printf("Alias %s -> %s (%s); public configuration only, account availability not tested.\n", args[2], target, id)
		return nil
	case "del", "remove":
		if len(args) != 3 {
			return errors.New("usage: mdlgo alias del ID ALIAS")
		}
		if _, ok := p.Aliases[args[2]]; !ok {
			return errors.New("custom alias not found; built-in aliases cannot be removed")
		}
		delete(p.Aliases, args[2])
		if e = writeJSON(a.profilePath(id), p); e != nil {
			return e
		}
		fmt.Println("Custom alias removed:", args[2])
		return nil
	default:
		return errors.New("unknown alias operation")
	}
}

func modelCandidates(p Profile) []string {
	var out []string
	for _, x := range aliasesFor(p) {
		out = append(out, x.Name)
	}
	if p.Model != "" {
		out = append(out, p.Model)
	}
	for _, m := range p.Roles {
		out = append(out, m)
	}
	for _, m := range registrySelectableModels(p, false) {
		out = append(out, m.ID)
		if m.ContextK >= 1024 && m.Status == "active" {
			out = append(out, m.ID+"[1m]")
		}
	}
	out = append(out, customModelIDs(p)...)
	out = append(out, registryDynamicChoices(p, cachedModelRegistry(p, time.Now()))...)
	// Dynamic suggestions are restricted to validated IDs and explicit plan evidence.
	filtered := out[:0]
	for _, m := range out {
		if modelRE.MatchString(m) && !strings.HasPrefix(m, "-") {
			filtered = append(filtered, m)
		}
	}
	return filtered
}
