package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReleaseComparison(t *testing.T) {
	for _, v := range []struct {
		a, b string
		want int
	}{{"2.1.9", "2.1.10", -1}, {"2.1.100", "2.1.9", 1}, {"2.1.346", "2.1.346", 0}, {"3.0.0", "2.99.99", 1}} {
		if got, e := compareRelease(v.a, v.b); e != nil || got != v.want {
			t.Fatal(v, got, e)
		}
	}
	for _, v := range []string{"2.1.0-beta", "2.01.0", "v2.1.0", "2.1.9999999999", "2.1.0\nrun"} {
		if _, e := compareRelease(v, "2.1.0"); e == nil {
			t.Fatal(v)
		}
	}
}
func TestUpdateMetadata(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "dummy-key")
	t.Setenv("HTTP_PROXY", "http://invalid.example")
	hits := 0
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Method != "GET" || r.Header.Get("Authorization") != "" || r.Header.Get("x-api-key") != "" || r.Header.Get("Cookie") != "" || r.URL.RawQuery != "" {
			t.Error("unexpected request credentials or parameters")
		}
		switch r.URL.Path {
		case "/ok":
			fmt.Fprint(w, `{"name":"@anthropic-ai/claude-code","version":"2.1.346","scripts":{"evil":"not executed"}}`)
		case "/redirect":
			http.Redirect(w, r, "/ok", http.StatusFound)
		case "/wrong":
			fmt.Fprint(w, `{"name":"wrong","version":"2.1.346"}`)
		case "/invalid":
			fmt.Fprint(w, `{"name":"@anthropic-ai/claude-code","version":"2.1.346\nmalicious"}`)
		case "/large":
			fmt.Fprint(w, strings.Repeat("x", 262145))
		default:
			w.WriteHeader(503)
		}
	}))
	defer s.Close()
	c := s.Client()
	c.CheckRedirect = updateClient().CheckRedirect
	if v, e := fetchRelease(c, s.URL+"/ok"); e != nil || v != "2.1.346" {
		t.Fatal(v, e)
	}
	before := hits
	if _, e := fetchRelease(c, s.URL+"/redirect"); e == nil || hits != before+1 {
		t.Fatal("redirect followed", e, hits)
	}
	for _, p := range []string{"wrong", "invalid", "large", "unavailable"} {
		if _, e := fetchRelease(c, s.URL+"/"+p); e == nil {
			t.Fatal(p)
		}
	}
	prod := updateClient()
	defer prod.CloseIdleConnections()
	if prod.Timeout != 2*time.Second || prod.Transport.(publicTransport).base.Proxy != nil {
		t.Fatal("unsafe transport")
	}
}
func TestUpdateCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	now := time.Now()
	calls := 0
	good := func() (string, error) { calls++; return "2.1.346", nil }
	for _, tc := range []struct {
		when  time.Time
		force bool
		want  int
	}{{now, false, 1}, {now.Add(time.Hour), false, 1}, {now.Add(time.Hour), true, 2}, {now.Add(8 * time.Hour), false, 3}, {now.Add(-time.Hour), false, 4}} {
		if v, e := cachedRelease(path, tc.when, tc.force, good); e != nil || v != "2.1.346" || calls != tc.want {
			t.Fatal(tc, v, e, calls)
		}
	}
	bad := func() (string, error) { calls++; return "", fmt.Errorf("offline") }
	if _, e := cachedRelease(path, now, true, bad); e == nil {
		t.Fatal("missing error")
	}
	before := calls
	if v, e := cachedRelease(path, now.Add(time.Minute), false, bad); e != nil || v != "" || calls != before {
		t.Fatal(v, e, calls)
	}
	if _, e := cachedRelease(path, now.Add(16*time.Minute), false, bad); e == nil || calls != before+1 {
		t.Fatal(e, calls)
	}
	if fi, e := os.Stat(path); e != nil || fi.Mode().Perm() != 0600 {
		t.Fatal(fi, e)
	}
}
func TestInstalledVersion(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "claude")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "synthetic")
	t.Setenv("OPENAI_API_KEY", "synthetic")
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "synthetic")
	script := `#!/bin/sh
set -eu
[ "$1" = --version ]
[ -z "${ANTHROPIC_AUTH_TOKEN:-}${OPENAI_API_KEY:-}${CLAUDE_CODE_OAUTH_TOKEN:-}" ]
[ "$DISABLE_TELEMETRY" = 1 ] && [ "$CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC" = 1 ] && [ "$DISABLE_AUTOUPDATER" = 1 ]
printf '2.1.9 (Claude Code)\n'
`
	if e := os.WriteFile(path, []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	if v, e := installedRelease(path, home); e != nil || v != "2.1.9" {
		t.Fatal(v, e)
	}
	if e := os.WriteFile(path, []byte("#!/bin/sh\nprintf 'garbage\n'\n"), 0700); e != nil {
		t.Fatal(e)
	}
	if _, e := installedRelease(path, home); e == nil {
		t.Fatal("invalid version accepted")
	}
}
func TestUpdateChannel(t *testing.T) {
	for _, s := range []string{"", "latest", "stable", "https://evil.example"} {
		t.Setenv("MDLGO_UPDATE_CHANNEL", s)
		v, e := updateChannel()
		if s == "https://evil.example" {
			if e == nil {
				t.Fatal(v)
			}
		} else if e != nil || v == "" {
			t.Fatal(v, e)
		}
	}
}
