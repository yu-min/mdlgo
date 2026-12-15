package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"reflect"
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
func TestCompletionScope(t *testing.T) {
	p, _ := preset("ark-coding")
	p.Aliases = map[string]string{"daily": "glm-5.4[1m]"}
	q, _ := preset("ark-agent")
	profiles := map[string]Profile{"ark": p, "ark-agent": q}
	cases := []struct{ w, want []string }{{[]string{"ar"}, []string{"ark", "ark-agent"}}, {[]string{"ark", "da"}, []string{"daily"}}, {[]string{"ark-agent", "da"}, []string{}}, {[]string{"run", "ark", "fl"}, []string{"flash"}}, {[]string{"alias", "remove", "ark", ""}, []string{"daily"}}, {[]string{"ark", "--", "x"}, nil}, {[]string{"models", "so"}, []string{"sources"}}}
	for _, c := range cases {
		if got := completeWords(c.w, profiles); !reflect.DeepEqual(got, c.want) {
			t.Fatal(c.w, got, c.want)
		}
	}
}
func TestWizard(t *testing.T) {
	var b bytes.Buffer
	args, e := wizardArgs(bufio.NewReader(strings.NewReader("2\nmyglm\n\n2\n")), &b)
	if e != nil || !reflect.DeepEqual(args, []string{"glm-cn", "--id", "myglm", "--model", "glm-5.4[1m]", "--ephemeral"}) {
		t.Fatal(args, e, b.String())
	}
	for _, s := range []string{"q\n", "99\n", "2\nrun\n", "2\n/cancel\n", "2\nmyglm\n\n3\n"} {
		if _, e := wizardArgs(bufio.NewReader(strings.NewReader(s)), &b); e == nil {
			t.Fatal("accepted", s)
		}
	}
}
