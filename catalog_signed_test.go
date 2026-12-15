package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"
)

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
