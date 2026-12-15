package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode"
)

// An independently versioned, signed metadata overlay. It is intentionally not
// used by the launcher policy, alias resolver, endpoint selection or transport.
const catalogSequence = 1
const catalogDomain = "mdlgo:model-metadata:v1\x00"

type metadataPack struct {
	Schema   int
	Sequence int
	Models   map[string][]catalogModel
}
type signedMetadata struct {
	Payload   []byte
	Signature []byte
	PublicKey []byte
}

func keyFingerprint(k []byte) string { h := sha256.Sum256(k); return hex.EncodeToString(h[:]) }
func metadataPath(a App) string      { return filepath.Join(a.Root, "model-metadata.json") }
func safeMetaText(s string) bool {
	if len(s) > 1000 {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}
func verifyMetadata(s signedMetadata) (metadataPack, error) {
	var p metadataPack
	if len(s.PublicKey) != ed25519.PublicKeySize || len(s.Signature) != ed25519.SignatureSize || len(s.Payload) > 1<<20 || !ed25519.Verify(s.PublicKey, append([]byte(catalogDomain), s.Payload...), s.Signature) {
		return p, errors.New("invalid metadata signature")
	}
	if e := strictJSON(s.Payload, &p); e != nil {
		return p, e
	}
	if p.Schema != 1 || p.Sequence < catalogSequence || p.Sequence > 1_000_000_000 || len(p.Models) == 0 {
		return p, errors.New("unsupported metadata schema or sequence")
	}
	base := modelCatalogRegistry()
	for id, rows := range p.Models {
		b, ok := base[id]
		if !ok || len(rows) > len(b.Models) {
			return p, errors.New("metadata scope not recognized")
		}
		if len(rows) == 0 {
			return p, errors.New("empty metadata scope")
		}
		seen := map[string]bool{}
		for _, m := range rows {
			found := false
			for _, v := range b.Models {
				if v.ID == m.ID && v.Status == m.Status {
					found = true
					break
				}
			}
			if !found || seen[m.ID] {
				return p, errors.New("metadata cannot add models or change lifecycle policy")
			}
			seen[m.ID] = true
			for _, n := range []int{m.ContextK, m.OutputK, m.ContextTokens, m.StandardContextTokens, m.MaxInputTokens, m.MaxOutputTokens} {
				if n < 0 || n > 100_000_000 {
					return p, errors.New("metadata limit out of range")
				}
			}
			for _, v := range []string{m.ContextLabel, m.OutputLabel, m.InputLabel, m.Modalities, m.SourceURL, m.Checked, m.Evidence, m.Eligibility} {
				if !safeMetaText(v) {
					return p, errors.New("unsafe metadata text")
				}
			}
			u, e := url.Parse(m.SourceURL)
			if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
				return p, errors.New("metadata requires HTTPS evidence URL")
			}
			if _, e := time.Parse("2006-01-02", m.Checked); e != nil {
				return p, errors.New("metadata requires review date")
			}
		}
	}
	return p, nil
}
func loadMetadata(a App) (signedMetadata, metadataPack, error) {
	v, err := readMetadataVersions(a)
	if err != nil {
		return signedMetadata{}, metadataPack{}, err
	}
	return validateMetadataVersions(v)
}
func mergeMetadata(base map[string]catalogEntry, p metadataPack) map[string]catalogEntry {
	for id, rows := range p.Models {
		e := base[id]
		for _, m := range rows {
			for i, v := range e.Models {
				if v.ID == m.ID {
					e.Models[i] = m
				}
			}
		}
		base[id] = e
	}
	return base
}
func displayCatalog() map[string]catalogEntry {
	b := modelCatalogRegistry()
	if a, e := completionApp(); e == nil {
		_, p, e := loadMetadata(a)
		if e == nil {
			return mergeMetadata(b, p)
		}
		if !os.IsNotExist(e) {
			fmt.Fprintln(os.Stderr, "[catalog] installed metadata invalid; using embedded reference")
		}
	}
	return b
}
func readMetadataInput(path string) (signedMetadata, error) {
	var s signedMetadata
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if e != nil {
		return s, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() {
		return s, errors.New("metadata must be a regular file")
	}
	b, e := limited(f)
	if e != nil {
		return s, e
	}
	e = strictJSON(b, &s)
	return s, e
}
func catalogCommand(a App, args []string) error {
	if len(args) > 0 && (args[0] == "history" || args[0] == "rollback") {
		return metadataVersionCommand(a, args)
	}
	if len(args) == 1 && args[0] == "export" {
		p := metadataPack{Schema: 1, Sequence: catalogSequence, Models: map[string][]catalogModel{}}
		for k, v := range modelCatalogRegistry() {
			if len(v.Models) > 0 {
				p.Models[k] = v.Models
			}
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(p)
	}
	if len(args) != 3 || (args[0] != "verify" && args[0] != "install") {
		return errors.New("usage: mdlgo models catalog export | verify FILE SHA256-FINGERPRINT | install FILE SHA256-FINGERPRINT | history | rollback SEQUENCE")
	}
	s, e := readMetadataInput(args[1])
	if e != nil {
		return e
	}
	if keyFingerprint(s.PublicKey) != strings.ToLower(args[2]) {
		return errors.New("signer fingerprint mismatch; obtain fingerprint independently")
	}
	p, e := verifyMetadata(s)
	if e != nil {
		return e
	}
	fmt.Printf("Verified metadata sequence %d; signer SHA256 %s; %d scopes (display only)\n", p.Sequence, keyFingerprint(s.PublicKey), len(p.Models))
	if args[0] == "verify" {
		return nil
	}
	if p.Sequence <= catalogSequence {
		return errors.New("sequence must exceed embedded catalog")
	}
	versions, e := readMetadataVersions(a)
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	next, e := advanceMetadataVersions(versions, s)
	if e != nil {
		return e
	}
	for _, line := range metadataDiff(displayCatalog(), p) {
		fmt.Println(line)
	}
	if e := confirmTTY("Install signed display metadata only? Type yes: "); e != nil {
		return e
	}
	return writeJSON(metadataVersionsPath(a), next)
}

func metadataDiff(old map[string]catalogEntry, p metadataPack) []string {
	var lines []string
	next := mergeMetadata(modelCatalogRegistry(), p)
	for id, entry := range next {
		for _, m := range entry.Models {
			for _, v := range old[id].Models {
				if v.ID == m.ID && v != m {
					c, i, o := capLabels(v)
					nc, ni, no := capLabels(m)
					lines = append(lines, fmt.Sprintf("%s/%s: context %s -> %s; input %s -> %s; output %s -> %s; modalities %s -> %s; eligibility %s -> %s; source %s -> %s (review %s -> %s); exact limits %d/%d/%d/%d -> %d/%d/%d/%d; evidence %s -> %s", id, m.ID, c, nc, i, ni, o, no, v.Modalities, m.Modalities, v.Eligibility, m.Eligibility, v.SourceURL, m.SourceURL, v.Checked, m.Checked, v.ContextTokens, v.StandardContextTokens, v.MaxInputTokens, v.MaxOutputTokens, m.ContextTokens, m.StandardContextTokens, m.MaxInputTokens, m.MaxOutputTokens, v.Evidence, m.Evidence))
				}
			}
		}
	}
	sort.Strings(lines)
	return lines
}
