package main

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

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
func TestDeepSeekPublicModelTable(t *testing.T) {
	s := lifeSource{Kind: "deepseek-featured"}
	raw := `<table><tr><th>MODEL</th><th>deepseek-flash<sup>(1)</sup></th><th>deepseek-v4-pro</th></tr><tr><td>BASE URL (Anthropic Format)</td><td>https://api.deepseek.com/anthropic</td></tr><tr><td>CONTEXT LENGTH</td><td>1M</td></tr></table><p>deepseek-v4-flash is retired; legacy ID still accepted</p>`
	m, d, e := parseLife(s, []byte(raw))
	if e != nil || len(m) != 2 || m["deepseek-flash"].ID == "" || m["deepseek-v4-flash"].ID != "" {
		t.Fatal(m, e)
	}
	if _, _, e = parseLife(s, []byte(strings.ReplaceAll(raw, "BASE URL (Anthropic Format)", "other"))); e == nil {
		t.Fatal("unscoped table accepted")
	}
	now := time.Now()
	old, _, _ := lifeAdvance(s, lifeState{}, m, d, now)
	delete(m, "deepseek-flash")
	_, ev, e := lifeAdvance(s, old, m, d, now.Add(time.Hour))
	if e != nil || len(ev) != 0 {
		t.Fatal(ev, e)
	}
}
