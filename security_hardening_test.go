package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJSONFoldAmbiguity(t *testing.T) {
	for _, s := range []string{
		`{"Source":"first","ſource":"second"}`,
		`{"KDF":"first","KDF":"second"}`,
		`{"roles":{"sonnet":"a","ſonnet":"b"}}`,
	} {
		if uniqueJSON([]byte(s)) == nil {
			t.Fatal("ambiguous JSON field accepted")
		}
	}
	if uniqueJSON([]byte{'"', 0xff, '"'}) == nil {
		t.Fatal("invalid UTF-8 accepted")
	}
}

func TestEncodedEndpointRejected(t *testing.T) {
	for _, s := range []string{
		"https://example.invalid/a%20b",
		"https://example.invalid/a%2Fb",
		"https://example.invalid/%252e%252e",
		"https://example.invalid/a?key=value",
	} {
		if endpoint(s) == nil {
			t.Fatal("ambiguous endpoint accepted")
		}
	}
	if err := endpoint("https://example.invalid/api/v1"); err != nil {
		t.Fatal(err)
	}
}

func FuzzUniqueJSON(f *testing.F) {
	for _, s := range []string{`{}`, `{"Source":1,"ſource":2}`, `{"a":1,"A":2}`, `[]`, `{} {}`, `{"x":[1,true,null]}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 65536 {
			return
		}
		if uniqueJSON(b) == nil && !json.Valid(b) {
			t.Fatal("invalid JSON accepted")
		}
	})
}

func FuzzEndpointPolicy(f *testing.F) {
	for _, s := range []string{"https://example.invalid/api", "http://example.invalid/", "https://example.invalid/a%20b", "https://user@example.invalid/"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 8192 || endpoint(s) != nil {
			return
		}
		u, err := url.Parse(s)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.Contains(s, "%") {
			t.Fatal("endpoint policy violated")
		}
	})
}

func FuzzPublicMetadataPolicy(f *testing.F) {
	f.Add(npmClaude+"latest", "GET", "")
	f.Add(npmClaude+"stable", "POST", "")
	f.Add("https://example.invalid/", "GET", "")
	f.Fuzz(func(t *testing.T, raw, method, header string) {
		if len(raw)+len(method)+len(header) > 8192 {
			return
		}
		r, err := http.NewRequest(method, raw, nil)
		if err != nil {
			return
		}
		if header != "" {
			r.Header.Set("Authorization", header)
		}
		if allowedPublicRequest(r) {
			if r.Method != http.MethodGet || r.URL.Scheme != "https" || header != "" {
				t.Fatal("unsafe public request accepted")
			}
			known := raw == npmClaude+"latest" || raw == npmClaude+"stable"
			for _, sources := range lifecycleRegistry() {
				for _, src := range sources {
					known = known || r.URL.String() == src.URL
				}
			}
			if !known && r.URL.String() != npmClaude+"latest" && r.URL.String() != npmClaude+"stable" {
				t.Fatal("unknown public URL accepted")
			}
		}
	})
}

func FuzzAnthropicStatusParser(f *testing.F) {
	f.Add("API model name | Current state | Deprecated | Tentative retirement date\n--- | --- | --- | ---\nclaude-example | Active | N/A | N/A\n")
	f.Add("unrelated")
	f.Fuzz(func(t *testing.T, raw string) {
		if len(raw) > 65536 {
			return
		}
		models, err := parseAnthropicMarkdown(raw)
		if err != nil {
			return
		}
		for id, m := range models {
			if !strings.HasPrefix(id, "claude-") || id != m.ID || ((m.Status == "active" || m.Status == "legacy") && m.Retirement != 0) {
				t.Fatal("invalid lifecycle result")
			}
		}
	})
}

func TestSettingsRejectHardlink(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, filepath.Join(dir, "second.json")); err != nil {
		t.Fatal(err)
	}
	if inspectSettings(path) == nil {
		t.Fatal("hard-linked settings accepted")
	}
}

func TestLaunchEnvIsolation(t *testing.T) {
	p, ok := preset("kimi-code")
	if !ok {
		t.Fatal("missing preset")
	}
	base := []string{"HOME=/safe", "PATH=/usr/bin:/bin", "ANTHROPIC_AUTH_TOKEN=old", "ANTHROPIC_API_KEY=old", "HTTP_PROXY=old", "NODE_OPTIONS=old", "LD_PRELOAD=old", "DYLD_INSERT_LIBRARIES=old", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=0", "DISABLE_TELEMETRY=0"}
	out := envFor(base, p, []byte("synthetic"), p.Model)
	for _, value := range out {
		if strings.Contains(value, "=old") || strings.HasSuffix(value, "TELEMETRY=0") || strings.HasSuffix(value, "TRAFFIC=0") {
			t.Fatal("inherited credential or unsafe environment variable")
		}
	}
	joined := strings.Join(out, "\n")
	if !strings.Contains(joined, "ANTHROPIC_API_KEY=synthetic") || strings.Contains(joined, "ANTHROPIC_AUTH_TOKEN=") {
		t.Fatal("incorrect auth routing")
	}
}

func TestMetadataInputRejectsUnsafeFiles(t *testing.T) {
	dir := t.TempDir()
	regular := filepath.Join(dir, "metadata.json")
	if err := os.WriteFile(regular, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(regular, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{link, dir} {
		if _, err := readMetadataInput(path); err == nil {
			t.Fatal("unsafe metadata input accepted")
		}
	}
	if err := os.WriteFile(regular, make([]byte, maxFile+1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readMetadataInput(regular); err == nil {
		t.Fatal("oversized metadata input accepted")
	}
}

func TestPrivateReadRejectsUnsafeFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "private.json")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readPrivate(path); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := readPrivate(link); err == nil {
		t.Fatal("private symlink accepted")
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := readPrivate(path); err == nil {
		t.Fatal("non-private permissions accepted")
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, filepath.Join(dir, "hardlink.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := readPrivate(path); err == nil {
		t.Fatal("private hardlink accepted")
	}
}

func TestPublicOnlyTransportPolicy(t *testing.T) {
	for _, u := range []string{npmClaude + "latest", npmClaude + "stable"} {
		r, _ := http.NewRequest("GET", u, nil)
		if !allowedPublicRequest(r) {
			t.Fatal(u)
		}
	}
	for _, ss := range lifecycleRegistry() {
		for _, s := range ss {
			r, _ := http.NewRequest("GET", s.URL, nil)
			if !allowedPublicRequest(r) {
				t.Fatal(s.URL)
			}
		}
	}
	cases := []struct {
		method, url, header string
		body                bool
	}{
		{"POST", npmClaude + "latest", "", true}, {"GET", "https://api.anthropic.com/v1/messages", "", false}, {"GET", "https://api.deepseek.com/models", "", false}, {"GET", npmClaude + "latest?x=1", "", false}, {"GET", npmClaude + "latest", "Authorization", false}, {"GET", npmClaude + "latest", "Cookie", false}, {"GET", npmClaude + "latest", "User-Agent", false}, {"GET", npmClaude + "latest", "Accept", false}, {"GET", npmClaude + "latest", "x-api-key", false}, {"GET", npmClaude + "latest", "", true}, {"GET", "http://registry.npmjs.org/@anthropic-ai%2fclaude-code/latest", "", false},
	}
	for _, tc := range cases {
		r, _ := http.NewRequest(tc.method, tc.url, nil)
		if tc.body {
			r, _ = http.NewRequest(tc.method, tc.url, strings.NewReader("secret"))
		}
		if tc.header != "" {
			r.Header.Set(tc.header, "secret")
		}
		if allowedPublicRequest(r) {
			t.Fatal(tc)
		}
		if _, e := updateClient().Transport.RoundTrip(r); e == nil || e.Error() != "request outside public metadata policy" {
			t.Fatal(tc, e)
		}
	}
	r, _ := http.NewRequest("GET", npmClaude+"latest", nil)
	r.Host = "attacker.example"
	if allowedPublicRequest(r) {
		t.Fatal("host override")
	}
}
