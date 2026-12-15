package main

import (
	"reflect"
	"testing"
)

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

func TestContextCompletion(t *testing.T) {
	p := mustPreset(t, "ark-coding")
	profiles := map[string]Profile{"ark": p}
	got := completeWords([]string{"ark", "flash", "--context", "5"}, profiles)
	if !reflect.DeepEqual(got, []string{"512k"}) {
		t.Fatal(got)
	}
	got = completeWords([]string{"run", "ark", "mini", "--context", ""}, profiles)
	for _, s := range got {
		if s == "512k" || s == "1m" {
			t.Fatal(got)
		}
	}
	got = completeWords([]string{"context", "set", "ark", ""}, profiles)
	if !reflect.DeepEqual(got, []string{"keep", "reset"}) {
		t.Fatal(got)
	}
}
