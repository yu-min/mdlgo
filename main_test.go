package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sample() Profile {
	return Profile{ID: "demo", Provider: "Demo", Plan: "api", Endpoint: "https://example.com/api", Auth: "bearer", Model: "model-1"}
}
func TestKDFVector(t *testing.T) {
	want := "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b"
	if got := hex.EncodeToString(derive([]byte("password"), []byte("salt"), 1)); got != want {
		t.Fatal(got)
	}
}
func TestVaultBinding(t *testing.T) {
	p := sample()
	pw := []byte("a long test passphrase")
	key := []byte("test-secret-only")
	r, e := seal(p, pw, key)
	if e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(r)
	if bytes.Contains(b, key) {
		t.Fatal("plaintext persisted")
	}
	got, e := unseal(p, pw, r)
	if e != nil || !bytes.Equal(got, key) {
		t.Fatal("round trip failed")
	}
	q := p
	q.Endpoint = "https://other.example.com"
	if _, e = unseal(q, pw, r); e == nil {
		t.Fatal("endpoint substitution allowed")
	}
	q = p
	q.Plan = "coding"
	if _, e = unseal(q, pw, r); e == nil {
		t.Fatal("plan substitution allowed")
	}
	q = p
	q.ID = "other"
	if _, e = unseal(q, pw, r); e == nil {
		t.Fatal("ID substitution allowed")
	}
	q = p
	q.Auth = "api-key"
	if _, e = unseal(q, pw, r); e == nil {
		t.Fatal("auth substitution allowed")
	}
	if _, e = unseal(p, []byte("incorrect passphrase"), r); e == nil {
		t.Fatal("wrong password accepted")
	}
	r.Ciphertext[0] ^= 1
	if _, e = unseal(p, pw, r); e == nil {
		t.Fatal("tampering accepted")
	}
	r.Rounds = 999999999
	if _, e = unseal(p, pw, r); e == nil {
		t.Fatal("invalid work factor accepted")
	}
}
func TestFreshSaltAndNonce(t *testing.T) {
	p := sample()
	pw := []byte("test passphrase 123")
	a, e := seal(p, pw, []byte("key"))
	if e != nil {
		t.Fatal(e)
	}
	b, e := seal(p, pw, []byte("key"))
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Equal(a.Salt, b.Salt) || bytes.Equal(a.Nonce, b.Nonce) || bytes.Equal(a.Ciphertext, b.Ciphertext) {
		t.Fatal("reused random values")
	}
}
func TestRegistry(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range registry() {
		if seen[p.ID] {
			t.Fatal("duplicate")
		}
		seen[p.ID] = true
		if e := validID(p.ID); e != nil {
			t.Fatal(e)
		}
		if p.Endpoint != "" {
			if e := endpoint(p.Endpoint); e != nil {
				t.Fatal(p.ID, e)
			}
		}
		if p.Model != "" && p.Endpoint != "" {
			if e := validate(p); e != nil {
				t.Fatal(p.ID, e)
			}
		}
	}
	for _, id := range []string{"glm-cn", "minimax-global", "kimi-code", "mimo-plan-cn", "ark-api", "ark-coding", "ark-agent", "ark-agent-team", "ark-coding-team"} {
		if !seen[id] {
			t.Fatal(id)
		}
	}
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
