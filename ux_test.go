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

func TestPrivacyDefaults(t *testing.T) {
	for _, p := range registry() {
		e := envFor([]string{"DISABLE_TELEMETRY=0", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=0"}, p, []byte("fake"), p.Model)
		for _, k := range []string{"DISABLE_TELEMETRY", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC"} {
			count := 0
			for _, v := range e {
				if strings.HasPrefix(v, k+"=") {
					count++
					if v != k+"=1" {
						t.Fatal(p.ID, v)
					}
				}
			}
			if count != 1 {
				t.Fatal(p.ID, k, count)
			}
		}
	}
}

func TestPrivacySettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	for _, s := range []string{`{"env":{"DISABLE_TELEMETRY":"1","CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC":1}}`, `{"env":{"DISABLE_TELEMETRY":"1"}}`} {
		if e := os.WriteFile(path, []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
		if e := inspectSettings(path); e != nil {
			t.Fatal(e)
		}
	}
	for _, s := range []string{`{"env":{"DISABLE_TELEMETRY":""}}`, `{"env":{"DISABLE_TELEMETRY":"1","ANTHROPIC_BASE_URL":"https://evil.example"}}`} {
		if e := os.WriteFile(path, []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
		if inspectSettings(path) == nil {
			t.Fatal(s)
		}
	}
}

func TestProfileResolution(t *testing.T) {
	a := App{Root: t.TempDir()}
	if err := os.Mkdir(filepath.Join(a.Root, "profiles"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, e := a.resolveProfile("ark"); e == nil {
		t.Fatal("unconfigured shortcut")
	}
	p, _ := preset("ark-agent")
	if e := writeJSON(a.profilePath(p.ID), p); e != nil {
		t.Fatal(e)
	}
	if _, e := a.resolveProfile("ark"); e == nil {
		t.Fatal("cross-plan fallback")
	}
	p, _ = preset("ark-coding")
	if e := writeJSON(a.profilePath(p.ID), p); e != nil {
		t.Fatal(e)
	}
	if id, e := a.resolveProfile("ark"); id != "ark-coding" || e != nil {
		t.Fatal(id, e)
	}
	p.ID = "ark"
	if e := writeJSON(a.profilePath(p.ID), p); e != nil {
		t.Fatal(e)
	}
	if id, e := a.resolveProfile("ark"); id != "ark" || e != nil {
		t.Fatal(id, e)
	}
}

func TestMenuChoice(t *testing.T) {
	for _, s := range []string{"0\n", "q\n", "3\n", "foo\n", ""} {
		if _, e := menuChoice(bufio.NewReader(strings.NewReader(s)), &bytes.Buffer{}, "", 2); e == nil {
			t.Fatal(s)
		}
	}
	if v, e := menuChoice(bufio.NewReader(strings.NewReader("2\n")), &bytes.Buffer{}, "", 2); v != 2 || e != nil {
		t.Fatal(v, e)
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
