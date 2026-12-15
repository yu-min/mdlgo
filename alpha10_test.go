package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestAllPresetCatalogScopes(t *testing.T) {
	r := modelCatalogRegistry()
	if len(r) != len(registry()) {
		t.Fatal(len(r))
	}
	for _, p := range registry() {
		if _, ok := r[p.ID]; !ok {
			t.Fatal(p.ID)
		}
		if p.Endpoint == "" && p.Auth != "native" {
			continue
		}
		for _, m := range append([]string{p.Model}, mapValues(p.Roles)...) {
			if m == "" {
				continue
			}
			if _, ok := capability(p, m); !ok {
				t.Fatal(p.ID, m)
			}
		}
	}
	p, _ := preset("ark-coding")
	m, ok := capability(p, "flash")
	if !ok || m.ContextK != 1024 || m.OutputK != 384 {
		t.Fatal(m)
	}
	m, ok = capability(p, "mini")
	if !ok || m.ContextK != 256 {
		t.Fatal(m)
	}
	p.Endpoint = "https://example.com"
	if _, ok := capability(p, "deepseek-v4.1-flash"); ok {
		t.Fatal("cross endpoint")
	}
	p, _ = preset("ark-agent")
	if _, ok := capability(p, "glm-5.4"); ok {
		t.Fatal("cross plan")
	}
	p, _ = preset("kimi-code")
	m, ok = capability(p, p.Model)
	if !ok || m.ContextTokens != 1048576 || m.StandardContextTokens != 262144 || p.Context != 262144 {
		t.Fatal(m, p)
	}
	p, _ = preset("minimax-cn")
	m, ok = capability(p, p.Model)
	if !ok || p.Compact != 524288 || m.ContextLabel == "524288" {
		t.Fatal(m, p)
	}
	p, _ = preset("ark-coding")
	p.Aliases = map[string]string{"daily": "glm-5.4[1m]"}
	m, ok = capability(p, "daily")
	if !ok || m.ID != "glm-5.4" {
		t.Fatal(m)
	}
	for _, entry := range r {
		for _, m := range entry.Models {
			if m.ID == "kimi-k3" || m.ID == "doubao-embedding-vision" {
				t.Fatal(m)
			}
		}
	}
}
func mapValues(m map[string]string) []string {
	var out []string
	for _, v := range m {
		out = append(out, v)
	}
	return out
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
func TestSignedMetadataScope(t *testing.T) {
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	p, _ := preset("ark-coding")
	m, _ := capability(p, "mini")
	m.ContextLabel = "512K"
	m.ContextK = 512
	pack := metadataPack{Schema: 1, Sequence: 2, Models: map[string][]catalogModel{"ark-coding": {m}}}
	sign := func(v metadataPack) signedMetadata {
		b, _ := json.Marshal(v)
		return signedMetadata{b, ed25519.Sign(priv, append([]byte(catalogDomain), b...)), pub}
	}
	env := sign(pack)
	got, e := verifyMetadata(env)
	if e != nil {
		t.Fatal(e)
	}
	r := mergeMetadata(modelCatalogRegistry(), got)
	if x, _ := findCapability(r, p, "mini"); x.ContextK != 512 {
		t.Fatal(x)
	}
	if x, _ := capability(p, "mini"); x.ContextK != 256 {
		t.Fatal("policy changed")
	}
	if len(metadataDiff(modelCatalogRegistry(), got)) != 1 {
		t.Fatal("diff")
	}
	env.Payload[0] ^= 1
	if _, e = verifyMetadata(env); e == nil {
		t.Fatal("tamper")
	}
	m.ID = "unrecognized"
	pack.Models["ark-coding"] = []catalogModel{m}
	if _, e = verifyMetadata(sign(pack)); e == nil {
		t.Fatal("new selectable model")
	}
	m.ID = "doubao-seed-2.0-mini"
	m.Modalities = "\x1b[31m"
	pack.Models["ark-coding"] = []catalogModel{m}
	if _, e = verifyMetadata(sign(pack)); e == nil {
		t.Fatal("terminal control")
	}
	m.Modalities = "text"
	m.Status = "retired"
	pack.Models["ark-coding"] = []catalogModel{m}
	if _, e = verifyMetadata(sign(pack)); e == nil {
		t.Fatal("status override")
	}
	if strings.TrimSpace(keyFingerprint(pub)) == "" {
		t.Fatal("fingerprint")
	}
}
