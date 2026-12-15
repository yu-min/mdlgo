package main

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func lifeFixture(rows string) []byte {
	return []byte("<html><body>" + strings.Repeat("Official model catalog documentation. ", 8) + "<table>" + rows + "</table></body></html>")
}

func arkFixture(ids ...string) []byte {
	var b strings.Builder
	b.WriteString("<tr><th>模型名称</th><th>长度限制(token)</th><th>输入模态</th></tr>")
	for _, id := range ids {
		fmt.Fprintf(&b, "<tr><td><code>%s</code></td><td>上下文窗口：1024K</td><td>文本</td></tr>", id)
	}
	return lifeFixture(b.String())
}

func TestLifePlanScope(t *testing.T) {
	p, _ := preset("ark-coding")
	p.ID = "my-ark"
	s := lifeSources(p)
	if len(s) != 2 || s[0].ID != "ark-coding-catalog" {
		t.Fatal(s)
	}
	p.Source = "https://evil.example"
	if lifeSources(p)[0].URL == p.Source {
		t.Fatal("mutable source")
	}
	p.Endpoint = "https://evil.example"
	if len(lifeSources(p)) != 0 {
		t.Fatal("custom source")
	}
	p, _ = preset("ark-agent")
	if lifeSources(p)[0].ID != "ark-agent-catalog" {
		t.Fatal("mixed plan")
	}
}

func TestLifeArkParser(t *testing.T) {
	s := lifeSource{Kind: "ark"}
	m, _, e := parseLife(s, arkFixture("glm-5.4", "kimi-k3.1-pro", "doubao-embedding-vision", "kimi-k3", "deepseek-v4-pro"))
	if e != nil || len(m) != 3 {
		t.Fatal(m, e)
	}
	if _, _, e = parseLife(s, lifeFixture("<tr><td>login</td></tr>")); e == nil {
		t.Fatal("wrong table accepted")
	}
	if _, _, e = parseLife(s, arkFixture("<script>bad</script>")); e == nil {
		t.Fatal("empty table accepted")
	}
}

func TestLifeExplicitRetirement(t *testing.T) {
	b := lifeFixture(`<tr><th>模型</th><th>下线计划</th><th>建议迁移模型</th></tr><tr><td>glm-old</td><td>启动通知：2026-12-01 10:00（UTC+8）<br>模型服务下线：2026-12-18 20:00:00（UTC+8）</td><td>glm-new</td></tr>`)
	s := lifeSource{Kind: "retirement"}
	m, _, e := parseLife(s, b)
	want := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC).Unix()
	if e != nil || m["glm-old"].Retirement != want || m["glm-old"].Replacement != "glm-new" {
		t.Fatal(m, e)
	}
	now := time.Unix(want-1, 0)
	a, ev, e := lifeAdvance(s, lifeState{}, m, "", now)
	if e != nil || len(ev) != 1 || ev[0].Kind != "retirement-announced" {
		t.Fatal(ev, e)
	}
	a, ev, e = lifeAdvance(s, a, m, "", now.Add(time.Second))
	if e != nil || len(ev) != 0 {
		t.Fatal(ev, e)
	}
	a, ev = lifeReminders(a, now.Add(time.Second))
	if e != nil || len(ev) != 1 || ev[0].Kind != "retirement-date-reached" {
		t.Fatal(ev, e)
	}
	a, _, _ = lifeAdvance(s, a, m, "", now.Add(time.Hour))
	_, ev = lifeReminders(a, now.Add(time.Hour))
	if len(ev) != 0 {
		t.Fatal("repeat notification", ev)
	}
}

func TestLifeKimiAndAnthropic(t *testing.T) {
	b := lifeFixture(`<tr><th>Model ID</th><th>k3.1-pro</th><th>k3 (retiring 2026-12-18)</th><th>k3-256k (retiring 2026-12-18)</th></tr><tr><td>模型版本</td><td>Pro</td><td>K3</td><td>K3 256K</td></tr>`)
	b = append(b, []byte("<p>将于 2026-12-18 20:00（UTC+8）从 Kimi Code Plan 中下线</p>")...)
	m, _, e := parseLife(lifeSource{Kind: "kimi"}, b)
	if e != nil || m["k3"].Status != "deprecated" || m["k3"].Retirement == 0 || m["k3-256k"].Retirement == 0 {
		t.Fatal(m, e)
	}
	b = lifeFixture(`<tr><th>API model name</th><th>Current state</th><th>Deprecated</th><th>Tentative retirement date</th></tr><tr><td>claude-active</td><td>Active</td><td>N/A</td><td>Not sooner than January 1, 2027</td></tr><tr><td>claude-old</td><td>Retired</td><td>October 1, 2026</td><td>December 1, 2026</td></tr>`)
	m, _, e = parseLife(lifeSource{Kind: "anthropic"}, b)
	if e != nil || m["claude-active"].Retirement != 0 || m["claude-old"].Status != "retired" || m["claude-old"].Retirement == 0 {
		t.Fatal(m, e)
	}
}

func TestLifeCatalogDiff(t *testing.T) {
	s := lifeSource{Kind: "openrouter"}
	now := time.Unix(1800000000, 0)
	mk := func(ids ...string) map[string]lifeModel {
		v := map[string]lifeModel{}
		for _, id := range ids {
			v[id] = lifeModel{ID: id}
		}
		return v
	}
	a, ev, e := lifeAdvance(s, lifeState{}, mk("a/a", "b/b", "c/c", "d/d"), "", now)
	if e != nil || len(ev) != 0 {
		t.Fatal(ev, e)
	}
	a, ev, e = lifeAdvance(s, a, mk("a/a", "b/b", "c/c", "e/e"), "", now.Add(time.Hour))
	if e != nil || len(ev) != 2 || ev[0].Kind != "missing-once" || ev[1].Kind != "newly-listed" {
		t.Fatal(ev, e)
	}
	a, ev, e = lifeAdvance(s, a, mk("a/a", "b/b", "c/c", "e/e"), "", now.Add(2*time.Hour))
	if e != nil || len(ev) != 0 {
		t.Fatal("premature disappearance", ev, e)
	}
	a, ev, e = lifeAdvance(s, a, mk("a/a", "b/b", "c/c", "e/e"), "", now.Add(7*time.Hour))
	if e != nil || len(ev) != 1 || ev[0].Kind != "no-longer-listed" {
		t.Fatal(ev, e)
	}
	a, ev, e = lifeAdvance(s, a, mk("a/a", "b/b", "c/c", "d/d", "e/e"), "", now.Add(8*time.Hour))
	if e != nil || len(ev) != 1 || ev[0].Kind != "listed-again" {
		t.Fatal(ev, e)
	}
	_, _, e = lifeAdvance(s, a, mk("a/a"), "", now.Add(9*time.Hour))
	if e == nil {
		t.Fatal("mass loss accepted")
	}
}

func TestLifeOpenRouterFilter(t *testing.T) {
	b := []byte(`{"data":[{"id":"vendor/model","expiration_date":null,"architecture":{"output_modalities":["text"]}},{"id":"vendor/image","architecture":{"output_modalities":["image"]}},{"id":"vendor/embedding","architecture":{"output_modalities":["text"]}}]}`)
	m, _, e := parseLife(lifeSource{Kind: "openrouter"}, b)
	if e != nil || len(m) != 1 || m["vendor/model"].ID != "vendor/model" {
		t.Fatal(m, e)
	}
}

func TestLifeDocumentChange(t *testing.T) {
	s := lifeSource{Kind: "document"}
	now := time.Now()
	a, ev, e := lifeAdvance(s, lifeState{}, nil, "a", now)
	if e != nil || len(ev) > 0 {
		t.Fatal(ev, e)
	}
	_, ev, e = lifeAdvance(s, a, nil, "b", now.Add(time.Hour))
	if e != nil || len(ev) != 1 || ev[0].Kind != "document-changed" || ev[0].Model != "" {
		t.Fatal(ev, e)
	}
}

func TestLifeCacheFailureAndWarnings(t *testing.T) {
	a := App{Root: t.TempDir()}
	if e := os.Chmod(a.Root, 0700); e != nil {
		t.Fatal(e)
	}
	s := lifeSource{ID: "test", Kind: "ark"}
	n := 0
	now := time.Unix(1800000000, 0)
	fetch := func(lifeSource) ([]byte, error) { n++; return arkFixture("glm-5.4", "glm-5.3"), nil }
	v, _, e := a.lifeCheck(s, false, now, fetch)
	if e != nil || v.Success == 0 {
		t.Fatal(v, e)
	}
	_, _, e = a.lifeCheck(s, false, now.Add(time.Minute), fetch)
	if e != nil || n != 1 {
		t.Fatal(n, e)
	}
	v, ev, e := a.lifeCheck(s, true, now.Add(time.Hour), func(lifeSource) ([]byte, error) { return nil, errors.New("offline") })
	if e == nil || len(ev) != 0 || !v.Failed || len(v.Models) != 2 || v.Success != now.Unix() {
		t.Fatal(v, ev, e)
	}
	_, _, e = a.lifeCheck(s, false, now.Add(time.Hour+time.Minute), fetch)
	if e != nil || n != 1 {
		t.Fatal("failure backoff", n, e)
	}
	var out bytes.Buffer
	v.Missing = map[string]int64{"glm-5.3": 1}
	p := Profile{ID: "test", Model: "glm-5.4", Roles: map[string]string{"haiku": "glm-5.3[1m]"}}
	lifeWarnings(&out, p, s, v, now)
	if !strings.Contains(out.String(), "retirement unconfirmed") {
		t.Fatal(out.String())
	}
	if fi, e := os.Stat(filepath.Join(a.Root, "lifecycle-test.json")); e != nil || fi.Mode().Perm() != 0600 {
		t.Fatal(fi, e)
	}
}

func TestLifeHTTPPrivacy(t *testing.T) {
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "never-send")
	t.Setenv("HTTP_PROXY", "http://invalid.example")
	var redirected bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("x-api-key") != "" || r.Header.Get("Cookie") != "" || r.URL.RawQuery != "" {
			t.Error("credential/query leak")
		}
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/target", http.StatusFound)
		case "/target":
			redirected = true
		case "/big":
			fmt.Fprint(w, strings.Repeat("x", lifeMax+1))
		default:
			fmt.Fprint(w, "ok")
		}
	}))
	defer server.Close()
	c := updateClient()
	c.Transport = server.Client().Transport
	defer c.CloseIdleConnections()
	if _, e := lifeFetch(c, lifeSource{URL: server.URL + "/redirect"}); e == nil || redirected {
		t.Fatal("redirect followed")
	}
	if _, e := lifeFetch(c, lifeSource{URL: server.URL + "/big"}); e == nil {
		t.Fatal("oversize accepted")
	}
	b, e := lifeFetch(c, lifeSource{URL: server.URL})
	if e != nil || string(b) != "ok" {
		t.Fatal(b, e)
	}
}

func TestLifePrintCandidates(t *testing.T) {
	p, ok := preset("ark-coding")
	if !ok {
		t.Fatal("missing preset")
	}
	now := time.Unix(1800000000, 0)
	s := lifeSource{ID: "test", URL: "https://example.invalid/catalog", Kind: "catalog"}
	v := lifeState{
		Success: now.Unix(),
		Models: map[string]lifeModel{
			"candidate-new":     {ID: "candidate-new", ContextK: 256, OutputK: 32},
			"candidate-unknown": {ID: "candidate-unknown"},
			"candidate-retired": {ID: "candidate-retired", Status: "retired"},
			"candidate-missing": {ID: "candidate-missing"},
			"candidate-expired": {ID: "candidate-expired", Retirement: now.Unix()},
			"candidate-invalid": {ID: "different-id"},
		},
		Missing: map[string]int64{"candidate-missing": now.Unix()},
	}
	var out bytes.Buffer
	lifePrintCandidates(&out, p, s, v, now)
	got := out.String()
	for _, want := range []string{"candidate-new context=256K output=32K", "candidate-unknown context=unknown output=unknown", "eligibility unverified", s.URL} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing candidate evidence: %s", want)
		}
	}
	for _, unwanted := range []string{"candidate-retired", "candidate-missing", "candidate-expired", "candidate-invalid"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("ineligible candidate shown: %s", unwanted)
		}
	}
	out.Reset()
	lifePrintCandidates(&out, p, s, v, now.Add(lifeTTL))
	if !strings.Contains(out.String(), "freshness=stale") {
		t.Fatal("expired observation not labeled stale")
	}
	out.Reset()
	v.Failed = true
	lifePrintCandidates(&out, p, s, v, now)
	if !strings.Contains(out.String(), "freshness=stale") {
		t.Fatal("failed refresh not labeled stale")
	}
	out.Reset()
	lifePrintCandidates(&out, p, s, v, now.Add(-time.Second))
	if out.Len() != 0 {
		t.Fatal("future observation accepted")
	}
	out.Reset()
	s.Kind = "retirement"
	lifePrintCandidates(&out, p, s, v, now)
	if out.Len() != 0 {
		t.Fatal("retirement notice treated as candidate catalog")
	}
}

func TestOpenRouterInvalidEvidence(t *testing.T) {
	b := []byte(`{"data":[{"id":"vendor/model","context_length":128000,"top_provider":{"max_completion_tokens":256000},"architecture":{"output_modalities":["text"]}},{"id":"vendor/other","expiration_date":"invalid","architecture":{"output_modalities":["text"]}},{"id":"vendor/","architecture":{"output_modalities":["text"]}}]}`)
	m, _, err := parseLife(lifeSource{Kind: "openrouter"}, b)
	if err != nil || len(m) != 2 || m["vendor/model"].Status != "unknown" || m["vendor/other"].Status != "unknown" {
		t.Fatal("invalid catalog evidence accepted", m, err)
	}
}

func TestMiniMaxLanguageHeading(t *testing.T) {
	for _, title := range []string{"Language", "Language Models", "Language models", "语言模型"} {
		b := []byte("# Catalog\n## " + title + "\n| Model | Context |\n| MiniMax-M9 | 256K |\n| MiniMax-M8 | unknown |\n## History\n| MiniMax-M1 | 128K |\n")
		m, _, err := parseLife(lifeSource{Kind: "minimax-api"}, b)
		if err != nil || len(m) != 1 || m["MiniMax-M9"].ContextK != 256 {
			t.Fatal("incorrect scoped model section", title, m, err)
		}
	}
}

func TestPositiveEvidenceNotRemoval(t *testing.T) {
	s := lifeSource{Kind: "minimax-plan"}
	now := time.Now()
	a, _, _ := lifeAdvance(s, lifeState{}, map[string]lifeModel{"MiniMax-M4": {ID: "MiniMax-M4"}}, "a", now)
	a, e, err := lifeAdvance(s, a, map[string]lifeModel{"MiniMax-M5": {ID: "MiniMax-M5"}}, "b", now.Add(time.Hour))
	if err != nil || len(e) != 1 || e[0].Kind != "newly-observed" || len(a.Models) != 2 || len(a.Missing) > 0 {
		t.Fatal(a, e, err)
	}
}

func TestStagedReminders(t *testing.T) {
	end := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	v := lifeState{Models: map[string]lifeModel{"old": {ID: "old", Retirement: end.Unix(), Replacement: "new"}}}
	for _, d := range []int{31, 30, 29, 14, 13, 7, 2, 1, 0} {
		var ev []lifeEvent
		v, ev = lifeReminders(v, end.Add(-time.Duration(d)*24*time.Hour))
		want := ""
		switch d {
		case 30, 14, 7, 1:
			want = fmt.Sprintf("retirement-within-%dd", d)
		case 0:
			want = "retirement-date-reached"
		}
		if want == "" && len(ev) > 0 || want != "" && (len(ev) != 1 || ev[0].Kind != want) {
			t.Fatal(d, ev)
		}
	}
	_, ev := lifeReminders(v, end.Add(time.Hour))
	if len(ev) != 0 {
		t.Fatal("duplicate reached", ev)
	}
}

func TestOfflineReminder(t *testing.T) {
	a := App{Root: t.TempDir()}
	s := lifeSource{ID: "offline", Kind: "retirement"}
	now := time.Now()
	v := lifeState{Checked: now.Unix(), Success: now.Unix(), Models: map[string]lifeModel{"old": {ID: "old", Retirement: now.Add(24 * time.Hour).Unix()}}}
	if e := writeJSON(a.Root+"/lifecycle-offline.json", v); e != nil {
		t.Fatal(e)
	}
	f := func(lifeSource) ([]byte, error) { return nil, errors.New("offline") }
	_, ev, e := a.lifeCheck(s, true, now, f)
	if e == nil || len(ev) != 1 || ev[0].Kind != "retirement-within-1d" {
		t.Fatal(ev, e)
	}
	_, ev, _ = a.lifeCheck(s, true, now.Add(25*time.Hour), f)
	if len(ev) != 1 || ev[0].Kind != "retirement-date-reached" {
		t.Fatal(ev)
	}
}

func TestCapabilityChanges(t *testing.T) {
	s := lifeSource{Kind: "ark", ID: "test"}
	at := time.Unix(1000, 0)
	v := lifeState{}
	check := func(c, o int, now time.Time) []lifeEvent {
		n, e, err := lifeAdvance(s, v, map[string]lifeModel{"m": {ID: "m", ContextK: c, OutputK: o}}, "", now)
		if err != nil {
			t.Fatal(err)
		}
		v = n
		return e
	}
	if len(check(256, 128, at)) != 0 {
		t.Fatal("first baseline")
	}
	if len(check(0, 0, at.Add(time.Second))) != 0 {
		t.Fatal("unknown false alert")
	}
	e := check(1024, 256, at.Add(2*time.Second))
	if len(e) != 2 || e[0].Kind != "context-changed" || e[1].Kind != "output-changed" {
		t.Fatal(e)
	}
	if len(check(1024, 256, at.Add(3*time.Second))) != 0 {
		t.Fatal("duplicate")
	}
	if _, _, err := lifeAdvance(s, v, map[string]lifeModel{}, "", at); err == nil {
		t.Fatal("stale observation")
	}
	c, o := parseLabeledLengths("最大输出：128K")
	if c != 0 || o != 128 {
		t.Fatal(c, o)
	}
}
