package main

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Custom model metadata belongs to a single saved profile. It is descriptive,
// never an authority for extended context, endpoint changes or credential access.
type customModel struct {
	ContextTokens int `json:"context_tokens,omitempty"`
	OutputTokens  int `json:"output_tokens,omitempty"`
}

type customRevision struct {
	Version int                    `json:"version"`
	Models  map[string]customModel `json:"models"`
}

type customRegistry struct {
	Version int                    `json:"version"`
	Models  map[string]customModel `json:"models"`
	History []customRevision       `json:"history,omitempty"`
}

func validateCustomModels(p Profile, models map[string]customModel) error {
	if len(models) > 64 {
		return errors.New("at most 64 custom models per profile")
	}
	for id, m := range models {
		if !lifeChatID(id) || rejectRemovedModels(Profile{Model: id}) != nil || modelAlias(p, id) != id {
			return errors.New("invalid custom model ID or alias conflict")
		}
		if m.ContextTokens < 0 || m.ContextTokens > 10000000 || m.OutputTokens < 0 || m.OutputTokens > 10000000 || (m.ContextTokens > 0 && m.OutputTokens > m.ContextTokens) {
			return errors.New("invalid custom model limits")
		}
	}
	return nil
}

func validateCustomRegistry(p Profile) error {
	r := p.CustomModels
	if r == nil {
		return nil
	}
	if p.Auth == "native" || r.Version < 1 || r.Version > 1000000000 || len(r.History) > 10 {
		return errors.New("invalid custom registry")
	}
	if err := validateCustomModels(p, r.Models); err != nil {
		return err
	}
	previous := 0
	for _, rev := range r.History {
		if rev.Version <= previous || rev.Version >= r.Version {
			return errors.New("invalid custom registry revision")
		}
		previous = rev.Version
		if err := validateCustomModels(p, rev.Models); err != nil {
			return err
		}
	}
	return nil
}

func customModelIDs(p Profile) []string {
	var ids []string
	if p.CustomModels != nil {
		for id := range p.CustomModels.Models {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

func customModelSummary(p Profile, model string) string {
	if p.CustomModels == nil {
		return ""
	}
	m, ok := p.CustomModels.Models[strings.TrimSuffix(modelAlias(p, model), "[1m]")]
	if !ok {
		return ""
	}
	return fmt.Sprintf("user-declared context=%s output=%s (unverified; display only)", limitLabel("", m.ContextTokens, 0), limitLabel("", m.OutputTokens, 0))
}

func cloneCustomModels(in map[string]customModel) map[string]customModel {
	out := make(map[string]customModel, len(in))
	for id, m := range in {
		out[id] = m
	}
	return out
}

func nextCustomRegistry(old *customRegistry, models map[string]customModel) *customRegistry {
	next := &customRegistry{Version: 1, Models: cloneCustomModels(models)}
	if old != nil {
		next.Version = old.Version + 1
		next.History = append(append([]customRevision(nil), old.History...), customRevision{Version: old.Version, Models: cloneCustomModels(old.Models)})
		if len(next.History) > 10 {
			next.History = next.History[len(next.History)-10:]
		}
	}
	return next
}

func (a App) customModelCommand(args []string) error {
	if len(args) < 2 {
		return errors.New("usage: mdlgo model list|history ID | add|update ID MODEL [--context N] [--output N] | del ID MODEL | rollback ID VERSION")
	}
	id, err := a.resolveProfile(args[1])
	if err != nil {
		return err
	}
	p, err := a.load(id)
	if err != nil {
		return err
	}
	if p.Auth == "native" {
		return errors.New("native profile is immutable")
	}
	var current map[string]customModel
	if p.CustomModels != nil {
		current = p.CustomModels.Models
	}
	models := cloneCustomModels(current)
	switch args[0] {
	case "list", "history":
		if len(args) != 2 {
			return errors.New("expected one profile ID")
		}
		if p.CustomModels == nil {
			fmt.Println("No custom models")
			return nil
		}
		fmt.Printf("Custom registry version %d (user-declared, not execution policy)\n", p.CustomModels.Version)
		if args[0] == "list" {
			for _, m := range customModelIDs(p) {
				fmt.Printf("%s: %s\n", m, customModelSummary(p, m))
			}
		} else {
			for _, rev := range p.CustomModels.History {
				fmt.Printf("version %d: %d models\n", rev.Version, len(rev.Models))
			}
		}
		return nil
	case "add", "update":
		if len(args) < 3 {
			return errors.New("model ID required")
		}
		model := args[2]
		m, exists := models[model]
		if (args[0] == "add" && exists) || (args[0] == "update" && !exists) {
			return errors.New("custom model already exists or was not found")
		}
		f := fs("custom model")
		context := f.Int("context", m.ContextTokens, "")
		output := f.Int("output", m.OutputTokens, "")
		if err := f.Parse(args[3:]); err != nil || f.NArg() != 0 {
			return errors.New("invalid custom model flags")
		}
		models[model] = customModel{ContextTokens: *context, OutputTokens: *output}
	case "del":
		if len(args) != 3 {
			return errors.New("expected custom model ID")
		}
		if _, ok := models[args[2]]; !ok {
			return errors.New("custom model not found")
		}
		delete(models, args[2])
	case "rollback":
		if len(args) != 3 || p.CustomModels == nil {
			return errors.New("expected saved revision")
		}
		version, err := strconv.Atoi(args[2])
		if err != nil {
			return errors.New("invalid revision")
		}
		found := false
		for _, rev := range p.CustomModels.History {
			if rev.Version == version {
				models = cloneCustomModels(rev.Models)
				found = true
				break
			}
		}
		if !found {
			return errors.New("revision not found")
		}
	default:
		return errors.New("unknown custom model operation")
	}
	p.CustomModels = nextCustomRegistry(p.CustomModels, models)
	if err := validate(p); err != nil {
		return err
	}
	if err := writeJSON(a.profilePath(id), p); err != nil {
		return err
	}
	fmt.Printf("Custom registry saved: version %d; active model and execution policy unchanged\n", p.CustomModels.Version)
	return nil
}
