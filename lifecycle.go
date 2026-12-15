package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// All network destinations are compiled in, never taken from a profile or response.
// A catalog observation is not a guarantee of account entitlement or retirement.
type lifeSource struct{ ID, URL, Kind string }
type lifeModel struct {
	ID           string `json:"id"`
	Retirement   int64  `json:"retirement,omitempty"`
	Replacement  string `json:"replacement,omitempty"`
	Status       string `json:"status,omitempty"`
	ContextK     int    `json:"context_k,omitempty"`
	OutputK      int    `json:"output_k,omitempty"`
	Capabilities string `json:"capabilities,omitempty"`
	Eligibility  string `json:"eligibility,omitempty"`
}
type lifeEvent struct {
	At     int64  `json:"at"`
	Kind   string `json:"kind"`
	Model  string `json:"model,omitempty"`
	Detail string `json:"detail,omitempty"`
}
type observedLimits struct {
	ContextK int `json:"context_k,omitempty"`
	OutputK  int `json:"output_k,omitempty"`
}
type lifeState struct {
	Limits    map[string]observedLimits `json:"limits,omitempty"`
	Checked   int64                     `json:"checked"`
	Success   int64                     `json:"success"`
	Failed    bool                      `json:"failed"`
	Digest    string                    `json:"digest,omitempty"`
	Models    map[string]lifeModel      `json:"models,omitempty"`
	Missing   map[string]int64          `json:"missing,omitempty"`
	Reminders map[string]int            `json:"reminders,omitempty"`
	Events    []lifeEvent               `json:"events,omitempty"`
}

const lifeTTL = 6 * time.Hour
const lifeRetry = 15 * time.Minute
const lifeMax = 4 << 20

var lifeID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+\-]{0,199}$`)
var lifeDate = regexp.MustCompile(`模型服务下线\s*[:：]\s*(20[0-9]{2}-[0-9]{2}-[0-9]{2})\s+([0-9]{2}:[0-9]{2})(?::[0-9]{2})?\s*[（(]\s*UTC\+8\s*[）)]`)
var kimiDate = regexp.MustCompile(`将于\s*(20[0-9]{2}-[0-9]{2}-[0-9]{2})\s+([0-9]{2}:[0-9]{2})\s*[（(]UTC\+8[）)]\s*从 Kimi Code Plan 中下线`)
var kimiRetiring = regexp.MustCompile(`^([a-z0-9][a-z0-9.\-]*)\s*\(retiring (20[0-9]{2}-[0-9]{2}-[0-9]{2})\)$`)
var lifeTable = regexp.MustCompile(`(?is)<table\b[^>]*>(.*?)</table\s*>`)
var lifeRow = regexp.MustCompile(`(?is)<tr\b[^>]*>(.*?)</tr\s*>`)
var lifeCell = regexp.MustCompile(`(?is)<t[dh]\b[^>]*>(.*?)</t[dh]\s*>`)
var lifeJunk = regexp.MustCompile(`(?is)<!--.*?-->|<script\b[^>]*>.*?</script\s*>|<style\b[^>]*>.*?</style\s*>|<noscript\b[^>]*>.*?</noscript\s*>`)
var lifeTag = regexp.MustCompile(`(?s)<[^>]*>`)

func lifeText(s string) string {
	s = html.UnescapeString(lifeTag.ReplaceAllString(lifeJunk.ReplaceAllString(s, " "), " "))
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			if unicode.IsSpace(r) {
				return ' '
			}
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}
func lifeChatID(s string) bool {
	l := strings.ToLower(s)
	return lifeID.MatchString(s) && !strings.Contains(l, "embedding") && !strings.Contains(l, "rerank") && !strings.Contains(l, "-asr") && !strings.Contains(l, "-tts")
}

//go:embed presets/lifecycle-sources.json
var lifecycleRegistryJSON []byte

func lifecycleRegistry() map[string][]lifeSource {
	var v map[string][]lifeSource
	if err := strictJSON(lifecycleRegistryJSON, &v); err != nil {
		panic("invalid lifecycle registry")
	}
	return v
}
func lifeSources(p Profile) []lifeSource {
	// Match the immutable access identity only, never a user-supplied source URL.
	return lifecycleRegistry()[presetIdentity(p)]
}
func lifeRows(table string) [][]string {
	var rows [][]string
	for _, r := range lifeRow.FindAllStringSubmatch(table, -1) {
		var cells []string
		for _, c := range lifeCell.FindAllStringSubmatch(r[1], -1) {
			cells = append(cells, lifeText(c[1]))
		}
		if len(cells) > 0 {
			rows = append(rows, cells)
		}
	}
	return rows
}
func parseLife(src lifeSource, b []byte) (map[string]lifeModel, string, error) {
	models := map[string]lifeModel{}
	if isNewParser(src.Kind) {
		return parseProviderLife(src, b)
	}
	if src.Kind == "openrouter" {
		var v struct {
			Data []struct {
				ID          string   `json:"id"`
				Expiration  string   `json:"expiration_date"`
				Context     int      `json:"context_length"`
				Parameters  []string `json:"supported_parameters"`
				TopProvider struct {
					MaxOutput int `json:"max_completion_tokens"`
				} `json:"top_provider"`
				Architecture struct {
					Output []string `json:"output_modalities"`
					Input  []string `json:"input_modalities"`
				} `json:"architecture"`
			} `json:"data"`
		}
		if json.Unmarshal(b, &v) != nil || len(v.Data) < 1 || len(v.Data) > 10000 {
			return nil, "", errors.New("unrecognized public catalog")
		}
		for _, m := range v.Data {
			if !lifeChatID(m.ID) || strings.Count(m.ID, "/") != 1 || strings.HasSuffix(m.ID, "/") {
				continue
			}
			text := false
			for _, x := range m.Architecture.Output {
				if x == "text" {
					text = true
				}
			}
			if !text {
				continue
			}
			if _, ok := models[m.ID]; ok {
				return nil, "", errors.New("duplicate model")
			}
			lm := lifeModel{ID: m.ID, Status: "active", Eligibility: "public text model; account and routing unverified"}
			if openRouterToolCandidate(m.Architecture.Input, m.Parameters) {
				lm.Capabilities = "text input/output; tools; tool_choice"
				if !strings.HasPrefix(m.ID, "anthropic/claude-") {
					lm.Eligibility = "Messages gateway candidate; runtime and routing unverified"
				}
			}
			if m.Context >= 1000 && m.Context <= 100000000 {
				lm.ContextK = m.Context / 1000
			}
			if m.TopProvider.MaxOutput >= 1000 && m.TopProvider.MaxOutput <= 100000000 {
				lm.OutputK = m.TopProvider.MaxOutput / 1000
			}
			if lm.ContextK > 0 && lm.OutputK > lm.ContextK {
				lm.Status = "unknown"
			}
			if m.Expiration != "" {
				if t, e := time.Parse("2006-01-02", m.Expiration); e == nil {
					lm.Retirement = t.Unix()
				} else {
					lm.Status = "unknown"
				}
			}
			models[m.ID] = lm
		}
	} else {
		raw := lifeJunk.ReplaceAllString(string(b), " ")
		txt := lifeText(raw)
		if len(txt) < 200 {
			return nil, "", errors.New("document has no usable rendered content")
		}
		digest := fmt.Sprintf("%x", sha256.Sum256([]byte(txt)))
		if src.Kind == "document" {
			return nil, digest, nil
		}
		// Anthropic can return Markdown instead of rendered HTML. Accept only
		// the explicitly identified model-status table, not deprecation history.
		if src.Kind == "anthropic" && len(lifeTable.FindAllStringSubmatch(raw, -1)) == 0 {
			m, err := parseAnthropicMarkdown(raw)
			if err != nil {
				return nil, "", err
			}
			return m, digest, nil
		}
		found := false
		for _, t := range lifeTable.FindAllStringSubmatch(raw, -1) {
			rows := lifeRows(t[1])
			if len(rows) < 2 {
				continue
			}
			h := strings.Join(rows[0], " ")
			if src.Kind == "kimi" {
				if rows[0][0] != "Model ID" {
					continue
				}
				found = true
				for _, cell := range rows[0][1:] {
					m := lifeModel{ID: cell, Status: "active", Eligibility: "documented Kimi Code model"}
					if match := kimiRetiring.FindStringSubmatch(cell); match != nil {
						m.ID = match[1]
						m.Status = "deprecated"
						if d := kimiDate.FindStringSubmatch(txt); d != nil && d[1] == match[2] {
							if t, e := time.ParseInLocation("2006-01-02 15:04", d[1]+" "+d[2], time.FixedZone("UTC+8", 8*3600)); e == nil {
								m.Retirement = t.Unix()
								if (m.ID == "k3" || m.ID == "k3-256k") && d[1] == "2026-12-18" && strings.Contains(txt, "切换至 K3.1 Pro") {
									m.Replacement = "k3.1-pro"
								}
							}
						}
					}
					if lifeChatID(m.ID) {
						models[m.ID] = m
					}
				}
				continue
			} else if src.Kind == "anthropic" {
				if !strings.Contains(h, "API model name") || !strings.Contains(h, "Current state") || !strings.Contains(h, "retirement date") {
					continue
				}
				found = true
				for _, r := range rows[1:] {
					if len(r) != 4 || !lifeChatID(r[0]) || !strings.HasPrefix(r[0], "claude-") {
						continue
					}
					status := strings.ToLower(r[1])
					if status != "active" && status != "legacy" && status != "deprecated" && status != "retired" {
						continue
					}
					m := lifeModel{ID: r[0], Status: status}
					if status == "deprecated" || status == "retired" {
						if t, e := time.Parse("January 2, 2006", r[3]); e == nil {
							m.Retirement = t.Unix()
						}
					}
					models[m.ID] = m
				}
				continue
			} else if src.Kind == "ark" || src.Kind == "ark-agent" {
				if !strings.Contains(h, "模型名称") || !strings.Contains(h, "长度限制") || !strings.Contains(h, "输入模态") {
					continue
				}
			} else {
				if !strings.Contains(h, "下线计划") || !strings.Contains(h, "建议迁移模型") {
					continue
				}
			}
			found = true
			for _, r := range rows[1:] {
				if src.Kind == "ark-agent" {
					// Last seven cells: model, lengths, modalities and four plan tiers.
					// Category cells may be merged with rowspan. Require explicit text-generation label.
					if len(r) < 8 {
						continue
					}
					n := len(r) - 7
					if !strings.HasPrefix(r[n-1], "文本生成") {
						continue
					}
					r = r[n : n+3]
				}
				if len(r) < 3 {
					continue
				}
				id := strings.Fields(r[0])
				if len(id) == 0 || !lifeChatID(id[0]) {
					continue
				}
				m := lifeModel{ID: id[0]}
				if src.Kind == "ark" || src.Kind == "ark-agent" {
					if len(id) > 1 && m.ID != "ark-code-latest" && !strings.Contains(r[0], "即将下线") {
						continue
					}
					m.ContextK, m.OutputK = parseLabeledLengths(r[1])
					m.Capabilities = r[2]
					m.Status = "active"
					m.Eligibility = "documented plan model; tier unverified"
					if strings.Contains(r[0], "即将下线") {
						m.Status = "deprecated"
					}
					if !strings.Contains(r[1], "上下文") && m.ID != "ark-code-latest" {
						continue
					}
					if rejectRemovedModels(Profile{Model: m.ID}) != nil {
						continue
					}
				}
				if src.Kind == "retirement" {
					match := lifeDate.FindStringSubmatch(r[1])
					if match == nil {
						continue
					}
					d, e := time.ParseInLocation("2006-01-02 15:04", match[1]+" "+match[2], time.FixedZone("UTC+8", 8*3600))
					if e != nil {
						continue
					}
					m.Retirement = d.Unix()
					if lifeChatID(r[2]) {
						m.Replacement = r[2]
					}
				}
				if old, ok := models[m.ID]; ok && old != m {
					return nil, "", errors.New("ambiguous model rows")
				}
				models[m.ID] = m
			}
		}
		if !found || len(models) == 0 {
			return nil, "", errors.New("expected model table missing or changed; no lifecycle inference")
		}
		return models, digest, nil
	}
	if len(models) == 0 {
		return nil, "", errors.New("empty usable catalog")
	}
	return models, "", nil
}

// Classify failures without echoing raw network errors, response bodies or redirect targets.
func publicSourceError(err error) error {
	if err == nil {
		return nil
	}
	var dns *net.DNSError
	var cert *tls.CertificateVerificationError
	var unknown x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var host x509.HostnameError
	var record tls.RecordHeaderError
	var timeout net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("public source timeout")
	case errors.As(err, &dns):
		if dns.IsTimeout {
			return errors.New("public source DNS timeout")
		}
		return errors.New("public source DNS failure")
	case errors.As(err, &cert), errors.As(err, &unknown), errors.As(err, &invalid), errors.As(err, &host), errors.As(err, &record):
		return errors.New("public source TLS failure")
	case errors.As(err, &timeout) && timeout.Timeout():
		return errors.New("public source timeout")
	default:
		return errors.New("public source transport failure")
	}
}
func lifeFetch(c *http.Client, s lifeSource) ([]byte, error) {
	req, e := http.NewRequest(http.MethodGet, s.URL, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "mdlgo-lifecycle-check")
	req.Header.Set("Accept", "application/json, text/html, text/plain, text/markdown")
	r, e := c.Do(req)
	if e != nil {
		return nil, publicSourceError(e)
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("public source HTTP %d", r.StatusCode)
	}
	if r.ContentLength > lifeMax {
		return nil, fmt.Errorf("public source size exceeds %d bytes", lifeMax)
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, lifeMax+1))
	if e != nil {
		return nil, fmt.Errorf("public source body read failed: %w", publicSourceError(e))
	}
	if len(b) > lifeMax {
		return nil, fmt.Errorf("public source size exceeds %d bytes", lifeMax)
	}
	return b, nil
}
func lifeAdvance(s lifeSource, old lifeState, models map[string]lifeModel, digest string, now time.Time) (lifeState, []lifeEvent, error) {
	ts := now.Unix()
	if old.Success > ts {
		return old, nil, errors.New("observation clock precedes last successful check")
	}
	next := old
	next.Checked = ts
	next.Success = ts
	next.Failed = false
	var events []lifeEvent
	emit := func(k, m, d string) { events = append(events, lifeEvent{ts, k, m, d}) }
	if s.Kind == "document" {
		if old.Digest != "" && old.Digest != digest {
			emit("document-changed", "", "review official notices; no model status inferred")
		}
		next.Digest = digest
	} else if s.Kind == "retirement" || s.Kind == "mimo-retirement" {
		// Never infer a revoked retirement from a missing or incomplete notice row.
		next.Models = map[string]lifeModel{}
		for k, v := range old.Models {
			next.Models[k] = v
		}
		for id, m := range models {
			if prior, ok := old.Models[id]; !ok || prior != m {
				if old.Success != 0 || m.Retirement > ts {
					emit("retirement-announced", id, lifeRetireDetail(m))
				}
			}
			next.Models[id] = m
		}
		next.Digest = digest
	} else if s.Kind == "minimax-plan" || s.Kind == "glm-featured" || s.Kind == "deepseek-featured" || s.Kind == "kimi-api" || s.Kind == "qwen-api" || s.Kind == "qwen-token" {
		// Integration examples/featured lists are positive evidence, not exhaustive.
		next.Models = map[string]lifeModel{}
		for id, m := range old.Models {
			next.Models[id] = m
		}
		for id, m := range models {
			if _, ok := old.Models[id]; !ok && old.Success != 0 {
				emit("newly-observed", id, "official example/featured list; check provider plan terms")
			}

			next.Models[id] = m
		}
		next.Digest = digest
	} else {
		prev := old.Models
		if old.Success == 0 && s.Kind == "kimi" {
			prev = map[string]lifeModel{}
			for _, id := range []string{"k3.1-pro", "k3.1-pro-highspeed", "k3", "k3-256k", "kimi-for-coding", "kimi-for-coding-highspeed"} {
				prev[id] = lifeModel{ID: id}
			}
		}
		if old.Success == 0 && s.ID == "ark-coding-catalog" {
			prev = map[string]lifeModel{}
			for _, m := range arkCatalog {
				prev[m.ID] = lifeModel{ID: m.ID}
			}
		}
		// Reject grossly incomplete responses; not a mass retirement signal.
		previousListed := len(prev) - len(old.Missing)
		if previousListed > 3 && len(models)*2 < previousListed {
			return old, nil, errors.New("catalog shrank by more than half; manual review required")
		}
		next.Models = map[string]lifeModel{}
		next.Missing = map[string]int64{}
		for id, m := range models {

			next.Models[id] = m
			if prev == nil && m.Retirement > ts {
				emit("retirement-announced", id, lifeRetireDetail(m))
			}
			if prev != nil {
				if prior, ok := prev[id]; !ok {
					emit("newly-listed", id, "public catalog; check provider documentation")
				} else if old.Missing[id] != 0 {
					emit("listed-again", id, "public catalog restored")
				} else if m.Status == "retired" && prior.Status != "retired" {
					emit("status-retired", id, "officially retired")
				} else if m.Retirement > 0 && m.Retirement != prior.Retirement {
					emit("retirement-announced", id, lifeRetireDetail(m))
				} else if m.Status != prior.Status && (m.Status == "deprecated" || m.Status == "retired" || m.Status == "legacy") {
					emit("status-"+m.Status, id, "official model status")
				}

			}
		}
		for id, m := range prev {
			if _, ok := models[id]; ok {
				continue
			}
			first := old.Missing[id]
			if first == 0 {
				first = ts
				emit("missing-once", id, "not listed; retirement not confirmed")
			} else if first > 0 && ts-first >= int64(lifeTTL/time.Second) {
				first = -first
				emit("no-longer-listed", id, "absent in separate checks; confirm official retirement")
			}
			next.Models[id] = m
			next.Missing[id] = first
		}
		next.Digest = digest
	}

	// Compare only positive observations from the same source and model ID; preserve
	// comparison baselines independently of the current observation and timestamp.
	if s.Kind != "document" && s.Kind != "retirement" && s.Kind != "mimo-retirement" {
		next.Limits = map[string]observedLimits{}
		for id, v := range old.Limits {
			next.Limits[id] = v
		}
		for id, m := range models {
			prior, ok := next.Limits[id]
			if !ok {
				v := old.Models[id]
				prior = observedLimits{v.ContextK, v.OutputK}
			}
			if old.Success > 0 && ts >= old.Success && old.Missing[id] == 0 {
				if m.ContextK > 0 && prior.ContextK > 0 && m.ContextK != prior.ContextK {
					emit("context-changed", id, fmt.Sprintf("context %dK -> %dK; public observation only", prior.ContextK, m.ContextK))
				}
				if m.OutputK > 0 && prior.OutputK > 0 && m.OutputK != prior.OutputK {
					emit("output-changed", id, fmt.Sprintf("max output %dK -> %dK; public observation only", prior.OutputK, m.OutputK))
				}
			}
			if m.ContextK > 0 {
				prior.ContextK = m.ContextK
			}
			if m.OutputK > 0 {
				prior.OutputK = m.OutputK
			}
			next.Limits[id] = prior
		}
	}

	sort.Slice(events, func(i, j int) bool {
		if events[i].Kind != events[j].Kind {
			return events[i].Kind < events[j].Kind
		}
		return events[i].Model < events[j].Model
	})
	next.Events = append(append([]lifeEvent(nil), old.Events...), events...)
	if len(next.Events) > 100 {
		next.Events = next.Events[len(next.Events)-100:]
	}
	return next, events, nil
}
func lifeRetireDetail(m lifeModel) string {
	d := time.Unix(m.Retirement, 0).UTC().Format(time.RFC3339)
	if m.Replacement != "" {
		d += "; replacement: " + m.Replacement
	}
	return d
}
func (a App) lifeRead(s lifeSource) (lifeState, error) {
	var v lifeState
	e := readJSON(filepath.Join(a.Root, "lifecycle-"+s.ID+".json"), &v)
	if os.IsNotExist(e) {
		return lifeState{}, nil
	}
	return v, e
}
func (a App) lifeCheck(s lifeSource, force bool, now time.Time, fetch func(lifeSource) ([]byte, error)) (lifeState, []lifeEvent, error) {
	v, ev, err := a.lifeCheckFetch(s, force, now, fetch)
	next, rem := lifeReminders(v, now)
	if len(rem) > 0 {
		if b, e := json.Marshal(next); e != nil || len(b) >= maxFile {
			return v, ev, errors.New("lifecycle reminder cache too large")
		}
		if e := writeJSON(filepath.Join(a.Root, "lifecycle-"+s.ID+".json"), next); e != nil {
			return v, ev, e
		}
		v = next
		ev = append(ev, rem...)
	}
	return v, ev, err
}
func (a App) lifeCheckFetch(s lifeSource, force bool, now time.Time, fetch func(lifeSource) ([]byte, error)) (lifeState, []lifeEvent, error) {
	old, e := a.lifeRead(s)
	if e != nil {
		return old, nil, errors.New("invalid lifecycle cache; review locally")
	}
	age := now.Sub(time.Unix(old.Checked, 0))
	ttl := lifeTTL
	if old.Failed {
		ttl = lifeRetry
	}
	if !force && age >= 0 && age < ttl {
		return old, nil, nil
	}
	b, e := fetch(s)
	var models map[string]lifeModel
	var digest string
	if e == nil {
		models, digest, e = parseLife(s, b)
	}
	var next lifeState
	var events []lifeEvent
	if e == nil {
		next, events, e = lifeAdvance(s, old, models, digest, now)
	}
	if e != nil {
		old.Checked = now.Unix()
		old.Failed = true
		_ = writeJSON(filepath.Join(a.Root, "lifecycle-"+s.ID+".json"), old)
		return old, nil, e
	}
	if blob, err := json.Marshal(next); err != nil || len(blob) >= maxFile {
		return old, nil, errors.New("lifecycle snapshot too large; previous observations preserved")
	}
	if e = writeJSON(filepath.Join(a.Root, "lifecycle-"+s.ID+".json"), next); e != nil {
		return old, nil, errors.New("cannot persist lifecycle observation")
	}
	return next, events, nil
}
func lifeSelected(p Profile, id string) bool {
	if strings.TrimSuffix(p.Model, "[1m]") == id {
		return true
	}
	for _, m := range p.Roles {
		if strings.TrimSuffix(m, "[1m]") == id {
			return true
		}
	}
	return false
}
func lifeWarnings(w io.Writer, p Profile, s lifeSource, v lifeState, now time.Time) {
	ids := make([]string, 0, len(v.Models))
	for id := range v.Models {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if !lifeChatID(id) || !lifeSelected(p, id) {
			continue
		}
		m := v.Models[id]
		if m.Retirement > 0 {
			status := "scheduled retirement"
			if m.Retirement <= now.Unix() {
				status = "published retirement date reached"
			}
			if m.Status == "retired" {
				status = "officially retired"
			}
			fmt.Fprintf(w, "[models] %s: %s %s (%s); %s\n", p.ID, id, status, lifeRetireDetail(m), s.URL)
		} else if m.Status == "retired" || m.Status == "deprecated" || m.Status == "legacy" {
			fmt.Fprintf(w, "[models] %s: %s official status %s (%s)\n", p.ID, id, m.Status, s.URL)
		} else if v.Missing[id] != 0 {
			fmt.Fprintf(w, "[models] %s: configured model %s is absent from last catalog; retirement unconfirmed (%s)\n", p.ID, id, s.URL)
		}
	}
}
func lifePrintEvent(w io.Writer, s lifeSource, e lifeEvent) {
	if e.Model != "" && !lifeChatID(e.Model) {
		return
	}
	fmt.Fprintf(w, "[models] %s %s: %s %s %s (%s)\n", time.Unix(e.At, 0).UTC().Format(time.RFC3339), s.ID, e.Kind, e.Model, e.Detail, s.URL)
}
func (a App) lifeRun(p Profile, force bool) {
	c := updateClient()
	defer c.CloseIdleConnections()
	now := time.Now()
	for _, s := range lifeSources(p) {
		v, ev, e := a.lifeCheck(s, force, now, func(s lifeSource) ([]byte, error) { return lifeFetch(c, s) })
		if e != nil {
			fmt.Fprintf(os.Stderr, "[models] %s: %v (continuing)\n", s.ID, e)
		}
		for _, x := range ev {
			lifePrintEvent(os.Stderr, s, x)
		}
		if v.Failed && e == nil {
			fmt.Fprintf(os.Stderr, "[models] %s: last check failed; using cached observations if any\n", s.ID)
		}
		lifeWarnings(os.Stderr, p, s, v, now)
	}
}

// Observations are display-only and must never change launch configuration.
func lifePrintCandidates(w io.Writer, p Profile, s lifeSource, v lifeState, now time.Time) {
	if v.Success <= 0 || v.Success > now.Unix() || s.Kind == "document" || s.Kind == "retirement" || s.Kind == "mimo-retirement" {
		return
	}
	freshness := "fresh"
	if v.Failed || now.Sub(time.Unix(v.Success, 0)) >= lifeTTL {
		freshness = "stale"
	}
	known := map[string]bool{}
	for _, m := range modelCatalogRegistry()[presetIdentity(p)].Models {
		known[m.ID] = true
	}
	var ids []string
	for id, m := range v.Models {
		if known[id] || id != m.ID || !lifeChatID(id) || v.Missing[id] != 0 || m.Status == "retired" || (m.Retirement > 0 && m.Retirement <= now.Unix()) {
			continue
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		m := v.Models[id]
		context, output := "unknown", "unknown"
		if m.ContextK > 0 && m.ContextK <= 100000 {
			context = fmt.Sprintf("%dK", m.ContextK)
		}
		if m.OutputK > 0 && m.OutputK <= 100000 {
			output = fmt.Sprintf("%dK", m.OutputK)
		}
		fmt.Fprintf(w, "[candidate] %s: %s context=%s output=%s; observed=%s; source=%s; freshness=%s; eligibility unverified; not selectable automatically\n", p.ID, id, context, output, time.Unix(v.Success, 0).UTC().Format(time.RFC3339), s.URL, freshness)
	}
}

func (a App) lifecycle(args []string) error {
	if len(args) < 1 || len(args) > 2 || (args[0] != "check" && args[0] != "status" && args[0] != "history") {
		return errors.New("usage: mdlgo models check|status|history [PROFILE]")
	}
	var profiles []Profile
	if len(args) == 2 {
		id, e := a.resolveProfile(args[1])
		if e != nil {
			return e
		}
		p, e := a.load(id)
		if e != nil {
			return e
		}
		profiles = append(profiles, p)
	} else {
		entries, e := os.ReadDir(filepath.Join(a.Root, "profiles"))
		if e != nil {
			return e
		}
		for _, x := range entries {
			if !strings.HasSuffix(x.Name(), ".json") {
				continue
			}
			p, e := a.load(strings.TrimSuffix(x.Name(), ".json"))
			if e != nil {
				return e
			}
			profiles = append(profiles, p)
		}
		if len(profiles) == 0 {
			fmt.Println("No configured profiles; specify official or add a provider.")
			return nil
		}
	}
	c := updateClient()
	defer c.CloseIdleConnections()
	seen := map[string]lifeState{}
	now := time.Now()
	failed := false
	for _, p := range profiles {
		sources := lifeSources(p)
		if len(sources) == 0 {
			fmt.Printf("%s: no verified public source for this profile\n", p.ID)
		}
		states := map[lifeSource]lifeState{}
		for _, s := range sources {
			v, ok := seen[s.ID]
			if !ok {
				var e error
				var ev []lifeEvent
				if args[0] == "check" {
					v, ev, e = a.lifeCheck(s, true, now, func(s lifeSource) ([]byte, error) { return lifeFetch(c, s) })
					for _, x := range ev {
						lifePrintEvent(os.Stdout, s, x)
					}
				} else {
					v, e = a.lifeRead(s)
				}
				if e != nil {
					fmt.Printf("%s: %v\n", s.ID, e)
					failed = true
				}
				seen[s.ID] = v
				if args[0] == "history" {
					for _, x := range v.Events {
						lifePrintEvent(os.Stdout, s, x)
					}
				} else {
					last := "never"
					if v.Success > 0 {
						last = time.Unix(v.Success, 0).UTC().Format(time.RFC3339)
					}
					fmt.Printf("%s: last successful check %s; last attempt failed=%t; source=%s\n", s.ID, last, v.Failed, s.URL)
				}
			}
			lifeWarnings(os.Stdout, p, s, v, now)
			states[s] = v
		}
		if args[0] != "history" {
			printRegistryEvidence(os.Stdout, p, buildModelRegistry(p, displayCatalog()[presetIdentity(p)], states, now))
		}
	}
	if failed {
		return errors.New("one or more lifecycle sources could not be checked; previous observations preserved")
	}
	return nil
}
