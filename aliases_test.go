package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCustomAliasesScoped(t *testing.T) {
	p, _ := preset("ark-coding")
	p.Aliases = map[string]string{"daily": "glm-5.4[1m]"}
	if e := validate(p); e != nil {
		t.Fatal(e)
	}
	if modelAlias(p, "daily") != "glm-5.4[1m]" {
		t.Fatal("not resolved")
	}
	q, _ := preset("ark-agent")
	if modelAlias(q, "daily") != "daily" {
		t.Fatal("cross profile resolution")
	}
	a := App{Root: t.TempDir()}
	if e := os.Mkdir(filepath.Join(a.Root, "profiles"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := writeJSON(a.profilePath(p.ID), p); e != nil {
		t.Fatal(e)
	}
	if e := a.aliasCommand([]string{"set", p.ID, "fast", "flash"}); e != nil {
		t.Fatal(e)
	}
	got, e := a.load(p.ID)
	if e != nil || got.Aliases["fast"] != "deepseek-v4.1-flash[1m]" {
		t.Fatal(got, e)
	}
	if !bytes.Equal(bindingVersion(p, 2), bindingVersion(got, 2)) {
		t.Fatal("aliases changed credential binding")
	}
	if e = a.aliasCommand([]string{"remove", p.ID, "fast"}); e != nil {
		t.Fatal(e)
	}
	got, e = a.load(p.ID)
	if e != nil || len(got.Aliases) != 1 {
		t.Fatal(got, e)
	}
}

func TestAliasRejectUnsafe(t *testing.T) {
	for _, a := range []map[string]string{{"flash": "glm-5.4"}, {"daily": "kimi-k3"}, {"daily": "doubao-embedding-vision"}, {"daily": "doubao-seed-2.0-mini[1m]"}, {"daily": "other", "other": "glm-5.4"}, {"bad;echo": "glm-5.4"}, {"daily": "bad\nkey"}, {"glm-5.4": "deepseek-v4-pro"}, {"daily": "daily"}} {
		p, _ := preset("ark-coding")
		p.Aliases = a
		if validate(p) == nil {
			t.Fatal("accepted", a)
		}
	}
	p, _ := preset("official")
	p.Aliases = map[string]string{"daily": "glm-5.4"}
	if validate(p) == nil {
		t.Fatal("native alias")
	}
	for _, id := range []string{"add", "alias", "completion", "run", "models", "test", "official"} {
		if !reservedProfile(id) {
			t.Fatal(id)
		}
	}
}

func TestScopedAliases(t *testing.T) {
	p, _ := preset("ark-coding")
	for _, a := range arkAliases {
		if got := modelAlias(p, a.Name); got != a.Model {
			t.Fatal(a.Name, got)
		}
		q := p
		q.Model = a.Model
		if err := configureCatalog(&q); err != nil {
			t.Fatal(a, err)
		}
		if strings.HasSuffix(a.Model, "[1m]") && q.Compact != 1000000 {
			t.Fatal(a, q.Compact)
		}
	}
	for _, id := range []string{"ark-agent", "ark-coding-team", "glm-global", "mimo-api"} {
		q, _ := preset(id)
		if got := modelAlias(q, "flash"); got != "flash" {
			t.Fatal(id, got)
		}
	}
}
