package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sample() Profile {
	return Profile{ID: "demo", Provider: "Demo", Plan: "api", Endpoint: "https://example.com/api", Auth: "bearer", Model: "model-1"}
}

func TestEndpoint(t *testing.T) {
	for _, s := range []string{"http://example.com", "https://a@evil.com", "https://x.com/?key=foo", "https://x.com/a/../b", "https://x.com/%2e%2e", "https://x.com:8000", "https://x.com/#fragment", "https://x.com/\n"} {
		if endpoint(s) == nil {
			t.Fatal(s)
		}
	}
	if e := endpoint("https://example.com/api/plan"); e != nil {
		t.Fatal(e)
	}
}

func TestEnv(t *testing.T) {
	p := sample()
	b := []string{"HOME=/home/user", "PATH=/usr/bin", "ANTHROPIC_AUTH_TOKEN=old", "ANTHROPIC_API_KEY=old2", "ANTHROPIC_BASE_URL=https://wrong.example.com", "CLAUDE_CODE_OAUTH_TOKEN=old3", "HTTP_PROXY=http://proxy", "AWS_SECRET_ACCESS_KEY=aws", "OPENAI_API_KEY=other", "LD_PRELOAD=x", "NODE_OPTIONS=bad"}
	s := strings.Join(envFor(b, p, []byte("new"), p.Model), "\n")
	for _, x := range []string{"old", "proxy", "aws", "other", "LD_PRELOAD", "NODE_OPTIONS", "wrong.example.com"} {
		if strings.Contains(s, x) {
			t.Fatal(x)
		}
	}
	if !strings.Contains(s, "ANTHROPIC_AUTH_TOKEN=new") || !strings.Contains(s, "ANTHROPIC_DEFAULT_HAIKU_MODEL=model-1") {
		t.Fatal(s)
	}
	p.Auth = "api-key"
	s = strings.Join(envFor(b, p, []byte("new"), p.Model), "\n")
	if strings.Contains(s, "ANTHROPIC_AUTH_TOKEN") || !strings.Contains(s, "ANTHROPIC_API_KEY=new") {
		t.Fatal(s)
	}
	p.Auth = "native"
	if strings.Contains(strings.Join(envFor(b, p, nil, ""), "\n"), "ANTHROPIC") {
		t.Fatal("native leakage")
	}
}

func TestJSONAndPrivateFiles(t *testing.T) {
	for _, s := range []string{`{"id":"a","id":"b"}`, `{"ID":"a","id":"b"}`, `{} {}`, `{"x":`} {
		if uniqueJSON([]byte(s)) == nil {
			t.Fatal(s)
		}
	}
	d := t.TempDir()
	p := filepath.Join(d, "secret")
	if e := writeAtomic(p, []byte("ciphertext")); e != nil {
		t.Fatal(e)
	}
	if _, e := readPrivate(p); e != nil {
		t.Fatal(e)
	}
	os.Chmod(p, 0644)
	if _, e := readPrivate(p); e == nil {
		t.Fatal("world-readable file accepted")
	}
	os.Chmod(p, 0600)
	q := filepath.Join(d, "link")
	os.Symlink(p, q)
	if _, e := readPrivate(q); e == nil {
		t.Fatal("symlink accepted")
	}
	if e := writeAtomic(q, []byte("bad")); e == nil {
		t.Fatal("symlink overwritten")
	}
	os.Remove(q)
	os.Link(p, q)
	if _, e := readPrivate(p); e == nil {
		t.Fatal("hardlink accepted")
	}
}

func TestSettingsConflict(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	for _, s := range []string{`{"env":{"ANTHROPIC_BASE_URL":"https://evil.example"}}`, `{"apiKeyHelper":"bad"}`, `{"env":{"BASH_ENV":"bad"}}`, `{"model":"other"}`, `{"env":{},"env":{}}`} {
		os.WriteFile(p, []byte(s), 0600)
		if inspectSettings(p) == nil {
			t.Fatal(s)
		}
	}
	os.WriteFile(p, []byte(`{"permissions":{"deny":["Read(/secret)"]},"env":{}}`), 0600)
	if e := inspectSettings(p); e != nil {
		t.Fatal(e)
	}
}

func TestOnboardingPatch(t *testing.T) {
	d := t.TempDir()
	a := App{Home: d, Root: d}
	p := filepath.Join(d, ".claude.json")
	os.WriteFile(p, []byte(`{"hasCompletedOnboarding":false,"mcpServers":{"x":{}},"projects":{"a":{"hasTrustDialogAccepted":false}}}`), 0600)
	m, old, e := readState(p)
	if e != nil {
		t.Fatal(e)
	}
	m["hasCompletedOnboarding"] = json.RawMessage("true")
	if e = compareState(p, old); e != nil {
		t.Fatal(e)
	}
	if e = writeJSON(p, m); e != nil {
		t.Fatal(e)
	}
	m2, _, e := readState(p)
	if e != nil || string(m2["hasCompletedOnboarding"]) != "true" || !strings.Contains(string(m2["projects"]), "false") {
		t.Fatal("state not preserved")
	}
	if e = compareState(p, old); e == nil {
		t.Fatal("concurrent state change ignored")
	}
	if string(m2["mcpServers"]) == "" {
		t.Fatal("MCP lost")
	}
	_ = a
}

func TestForwardArgs(t *testing.T) {
	for _, s := range []string{"--settings", "--permission-mode", "--dangerously-skip-permissions", "--model", "--mcp-config", "--plugin-dir"} {
		if validateArgs([]string{s, "x"}) == nil {
			t.Fatal(s)
		}
	}
	if e := validateArgs([]string{"-p", "Hello"}); e != nil {
		t.Fatal(e)
	}
}

func TestDataNamespace(t *testing.T) {
	h := t.TempDir()
	a, err := resolveAppPaths(h)
	if err != nil || a.Root != filepath.Join(h, ".config", "mdlgo") || a.Vault != filepath.Join(h, ".local", "share", "mdlgo", "vault") {
		t.Fatal(a, err)
	}
}
