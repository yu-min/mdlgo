package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestVaultMalformedRecordBounds(t *testing.T) {
	p := sample()
	pw := []byte("synthetic passphrase")
	valid, err := seal(p, pw, []byte("synthetic credential"))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		edit func(*Record)
	}{
		{"version", func(r *Record) { r.Version = 3 }},
		{"kdf", func(r *Record) { r.KDF = "unknown" }},
		{"rounds", func(r *Record) { r.Rounds = 1 }},
		{"memory", func(r *Record) { r.MemoryKiB = 1 }},
		{"parallelism", func(r *Record) { r.Parallelism = 0 }},
		{"salt", func(r *Record) { r.Salt = r.Salt[:15] }},
		{"nonce", func(r *Record) { r.Nonce = r.Nonce[:11] }},
		{"ciphertext-short", func(r *Record) { r.Ciphertext = make([]byte, 16) }},
		{"ciphertext-long", func(r *Record) { r.Ciphertext = make([]byte, 8209) }},
		{"legacy-parameters", func(r *Record) {
			r.Version, r.KDF, r.Rounds = 1, "pbkdf2-hmac-sha256", rounds
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := valid
			tc.edit(&r)
			plain, err := unseal(p, pw, r)
			if err == nil || plain != nil || err.Error() != "unsupported or malformed vault record" {
				t.Fatal("record was not rejected before decryption")
			}
		})
	}
	q := p
	q.Provider = "different provider"
	if plain, err := unseal(q, pw, valid); err == nil || plain != nil {
		t.Fatal("provider binding lost")
	}
	q = p
	q.Model = "another-model"
	if plain, err := unseal(q, pw, valid); err != nil || !bytes.Equal(plain, []byte("synthetic credential")) {
		t.Fatal("model-only change invalidated credential")
	}
}

func TestCredentialInputBoundaries(t *testing.T) {
	p := sample()
	for _, key := range [][]byte{nil, []byte("a\nb"), []byte("a\rb"), []byte("a\x00b"), make([]byte, 8193)} {
		if validateCredential(p, key) == nil {
			t.Fatal("invalid credential accepted")
		}
		r, err := seal(p, []byte("synthetic passphrase"), key)
		if err == nil || len(r.Ciphertext) != 0 {
			t.Fatal("invalid credential encrypted")
		}
	}
	if _, err := seal(p, []byte("short"), []byte("synthetic")); err == nil {
		t.Fatal("short passphrase accepted")
	}
	if err := validateCredential(p, bytes.Repeat([]byte("x"), 8192)); err != nil {
		t.Fatal("maximum supported credential rejected", err)
	}
}

func TestProfileValidationNegativeMatrix(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Profile)
	}{
		{"invalid-id", func(p *Profile) { p.ID = "../other" }},
		{"provider", func(p *Profile) { p.Provider = "" }},
		{"plan", func(p *Profile) { p.Plan = "" }},
		{"auth", func(p *Profile) { p.Auth = "oauth" }},
		{"native-impostor", func(p *Profile) { p.Auth = "native" }},
		{"endpoint", func(p *Profile) { p.Endpoint = "http://example.invalid" }},
		{"model", func(p *Profile) { p.Model = "a b" }},
		{"context-negative", func(p *Profile) { p.Context = -1 }},
		{"context-limit", func(p *Profile) { p.Context = 10000001 }},
		{"compact-negative", func(p *Profile) { p.Compact = -1 }},
		{"compact-limit", func(p *Profile) { p.Compact = 10000001 }},
		{"compact-context", func(p *Profile) { p.Context, p.Compact = 128000, 200000 }},
		{"timeout-negative", func(p *Profile) { p.TimeoutMS = -1 }},
		{"timeout-limit", func(p *Profile) { p.TimeoutMS = 2147483648 }},
		{"effort", func(p *Profile) { p.Effort = "unbounded" }},
		{"role", func(p *Profile) { p.Roles = map[string]string{"invalid-role": "model-1"} }},
		{"role-model", func(p *Profile) { p.Roles = map[string]string{"haiku": "bad model"} }},
	}
	if err := validate(sample()); err != nil {
		t.Fatal("valid baseline rejected", err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := sample()
			tc.edit(&p)
			if validate(p) == nil {
				t.Fatal("invalid profile accepted")
			}
		})
	}
}

func TestStrictJSONSchemaAndDepth(t *testing.T) {
	for _, raw := range []string{
		"{\"current\":\"demo\",\"unexpected\":1}",
		"{\"current\":1}",
		"{\"current\":\"demo\",\"CURRENT\":\"other\"}",
		"{\"current\":\"demo\"} []",
	} {
		var c Config
		if strictJSON([]byte(raw), &c) == nil {
			t.Fatal("invalid config accepted")
		}
	}
	var c Config
	if err := strictJSON([]byte("{\"current\":\"demo\"}"), &c); err != nil || c.Current != "demo" {
		t.Fatal(c, err)
	}
	if uniqueJSON([]byte(strings.Repeat("[", 65)+"0"+strings.Repeat("]", 65))) == nil {
		t.Fatal("excessive nesting accepted")
	}
	if err := uniqueJSON([]byte(strings.Repeat("[", 64) + "0" + strings.Repeat("]", 64))); err != nil {
		t.Fatal("supported nesting rejected", err)
	}
	if uniqueJSON([]byte("{\"a\":{\"x\":1,\"X\":2}}")) == nil {
		t.Fatal("nested duplicate accepted")
	}
}

func TestPrivateFileBoundariesAndAtomicPreservation(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "data")
	b := bytes.Repeat([]byte("x"), maxFile)
	if err := writeAtomic(p, b); err != nil {
		t.Fatal(err)
	}
	got, err := readPrivate(p)
	if err != nil || !bytes.Equal(got, b) {
		t.Fatal("supported file size rejected", err)
	}
	if err := writeAtomic(p, append(b, 'x')); err != nil {
		t.Fatal(err)
	}
	if _, err := readPrivate(p); err == nil {
		t.Fatal("oversized private file accepted")
	}
	if _, err := readPrivate(dir); err == nil {
		t.Fatal("directory accepted as a file")
	}
	if err := writeAtomic(p, []byte("original")); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "linked")
	if err := os.Link(p, link); err != nil {
		t.Fatal(err)
	}
	if err := writeAtomic(p, []byte("replacement")); err == nil {
		t.Fatal("hardlink write accepted")
	}
	if got, err := os.ReadFile(link); err != nil || string(got) != "original" {
		t.Fatal("rejected write changed existing bytes")
	}
	if err := privateDir("relative/path"); err == nil {
		t.Fatal("relative private directory accepted")
	}
	if err := writeAtomic(filepath.Join(dir, "absent", "file"), nil); err == nil {
		t.Fatal("missing parent accepted")
	}
}

func TestProfileReadFailClosed(t *testing.T) {
	a := App{Root: t.TempDir()}
	if err := os.Mkdir(filepath.Join(a.Root, "profiles"), 0700); err != nil {
		t.Fatal(err)
	}
	if got, err := a.current(); err != nil || got != "official" {
		t.Fatal(got, err)
	}
	if _, err := a.load("../outside"); err == nil {
		t.Fatal("invalid profile path accepted")
	}
	p := sample()
	if err := writeJSON(a.profilePath("other"), p); err != nil {
		t.Fatal(err)
	}
	if _, err := a.load("other"); err == nil {
		t.Fatal("profile ID substitution accepted")
	}
	if err := writeJSON(a.profilePath(p.ID), p); err != nil {
		t.Fatal(err)
	}
	if got, err := a.load(p.ID); err != nil || !reflect.DeepEqual(got, p) {
		t.Fatal(got, err)
	}
	cfg := filepath.Join(a.Root, "config.json")
	if err := writeJSON(cfg, Config{Current: "../outside"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.current(); err == nil {
		t.Fatal("invalid saved current profile accepted")
	}
	if err := writeAtomic(cfg, []byte("{\"current\":\"demo\",\"unexpected\":1}")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.current(); err == nil {
		t.Fatal("unknown config field accepted")
	}
	if err := writeJSON(cfg, Config{Current: p.ID}); err != nil {
		t.Fatal(err)
	}
	if got, err := a.current(); err != nil || got != p.ID {
		t.Fatal(got, err)
	}
}

func TestClaudeStateReadValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	m, b, err := readState(path)
	if err != nil || len(m) != 0 || b != nil {
		t.Fatal("missing state was not handled as empty", err)
	}
	for _, raw := range []string{"null", "[]", "{", "{\"a\":1,\"A\":2}"} {
		if err := writeAtomic(path, []byte(raw)); err != nil {
			t.Fatal(err)
		}
		if _, _, err := readState(path); err == nil {
			t.Fatal("invalid state accepted")
		}
	}
	if err := writeAtomic(path, []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0666); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readState(path); err == nil {
		t.Fatal("writable state accepted")
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	link := path + "-link"
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readState(link); err == nil {
		t.Fatal("symlinked state accepted")
	}
}

func TestSettingsConflictMatrixReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := inspectSettings(path); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"apiKeyHelper", "model", "modelOverrides", "availableModels", "forceLoginMethod", "forceLoginOrgUUID", "awsAuthRefresh", "awsCredentialExport", "gcpAuthRefresh", "otelHeadersHelper", "proxy", "credentialHelper", "allowedModels", "anthropicBaseURL"} {
		b, err := json.Marshal(map[string]string{key: "synthetic"})
		if err != nil {
			t.Fatal(err)
		}
		if err := writeAtomic(path, b); err != nil {
			t.Fatal(err)
		}
		if err := inspectSettings(path); err == nil {
			t.Fatal("conflicting setting accepted", key)
		}
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, b) {
			t.Fatal("inspection modified settings")
		}
	}
	for _, raw := range []string{"null", "[]", "{\"env\":[]}", "{\"env\":{\"DISABLE_TELEMETRY\":true}}", "{\"env\":{\"DISABLE_TELEMETRY\":\"0\"}}"} {
		if err := writeAtomic(path, []byte(raw)); err != nil {
			t.Fatal(err)
		}
		if err := inspectSettings(path); err == nil {
			t.Fatal("unsafe settings accepted")
		}
	}
	if err := writeAtomic(path, []byte("{\"env\":{\"DISABLE_TELEMETRY\":\"1\"},\"permissions\":{\"deny\":[\"Read(/synthetic)\"]}}")); err != nil {
		t.Fatal(err)
	}
	if err := inspectSettings(path); err != nil {
		t.Fatal("valid settings rejected", err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "/synthetic/custom")
	if customDirCheck() == nil {
		t.Fatal("custom config directory accepted")
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	if err := customDirCheck(); err != nil {
		t.Fatal(err)
	}
}

func TestLaunchEnvironmentModelSwitch(t *testing.T) {
	p := sample()
	p.Context, p.Compact, p.TimeoutMS = 256000, 128000, 3000
	p.Effort, p.FullPrompt = "high", true
	p.Roles = map[string]string{"haiku": "role-model"}
	base := []string{"PATH=/usr/bin", "LC_ALL=C", "broken", "NODE_OPTIONS=old", "SSL_CERT_FILE=old", "AWS_CA_BUNDLE=old", "https_proxy=old", "ANTHROPIC_MODEL=old", "CLAUDE_CONFIG_DIR=old", "OPENAI_API_KEY=old"}
	collect := func(model string) map[string]string {
		m := map[string]string{}
		for _, raw := range envFor(base, p, []byte("synthetic"), model) {
			k, v, ok := strings.Cut(raw, "=")
			if !ok || v == "old" {
				t.Fatal("unsafe inherited value")
			}
			if _, ok := m[k]; ok {
				t.Fatal("duplicate environment key", k)
			}
			m[k] = v
		}
		return m
	}
	same := collect(p.Model)
	for k, want := range map[string]string{"PATH": "/usr/bin", "LC_ALL": "C", "ANTHROPIC_AUTH_TOKEN": "synthetic", "ANTHROPIC_DEFAULT_HAIKU_MODEL": "role-model", "CLAUDE_CODE_MAX_CONTEXT_TOKENS": "256000", "CLAUDE_CODE_AUTO_COMPACT_WINDOW": "128000", "CLAUDE_CODE_EFFORT_LEVEL": "high", "API_TIMEOUT_MS": "3000", "CLAUDE_CODE_SIMPLE_SYSTEM_PROMPT": "0", "DISABLE_TELEMETRY": "1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1"} {
		if same[k] != want {
			t.Fatal("missing or wrong value", k)
		}
	}
	other := collect("alternate")
	for _, k := range []string{"CLAUDE_CODE_MAX_CONTEXT_TOKENS", "CLAUDE_CODE_AUTO_COMPACT_WINDOW", "CLAUDE_CODE_EFFORT_LEVEL"} {
		if _, ok := other[k]; ok {
			t.Fatal("old model policy leaked", k)
		}
	}
	if other["ANTHROPIC_DEFAULT_HAIKU_MODEL"] != "alternate" {
		t.Fatal("old role leaked")
	}
	p.Compact = 0
	if collect(p.Model)["CLAUDE_CODE_AUTO_COMPACT_WINDOW"] != "256000" {
		t.Fatal("default compact window not derived")
	}
}

func TestPublicTransportRequestBoundaries(t *testing.T) {
	newRequest := func() *http.Request {
		r, err := http.NewRequest("GET", npmClaude+"latest", nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, v := range []string{"application/json", "application/json, text/html, text/plain, text/markdown"} {
		r := newRequest()
		r.Header.Set("Accept", v)
		r.Header.Set("User-Agent", "mdlgo-lifecycle-check")
		if !allowedPublicRequest(r) {
			t.Fatal("reviewed metadata headers rejected")
		}
	}
	cases := []struct {
		name string
		edit func(*http.Request)
	}{
		{"nil-url", func(r *http.Request) { r.URL = nil }},
		{"content-length", func(r *http.Request) { r.ContentLength = 1 }},
		{"chunked", func(r *http.Request) { r.TransferEncoding = []string{"chunked"} }},
		{"fragment", func(r *http.Request) { r.URL.Fragment = "unexpected" }},
		{"opaque", func(r *http.Request) { r.URL.Opaque = "unexpected" }},
		{"multi-header", func(r *http.Request) { r.Header["Accept"] = []string{"application/json", "application/json"} }},
		{"wrong-accept", func(r *http.Request) { r.Header.Set("Accept", "text/xml") }},
		{"wrong-agent", func(r *http.Request) { r.Header.Set("User-Agent", "unknown") }},
	}
	if allowedPublicRequest(nil) {
		t.Fatal("nil request accepted")
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRequest()
			tc.edit(r)
			if allowedPublicRequest(r) {
				t.Fatal("invalid metadata request accepted")
			}
			if _, err := (publicTransport{}).RoundTrip(r); err == nil {
				t.Fatal("invalid request reached transport")
			}
		})
	}
	c := updateClient()
	defer c.CloseIdleConnections()
	tr, ok := c.Transport.(publicTransport)
	if !ok || tr.base.Proxy != nil || tr.base.TLSClientConfig.MinVersion < tls.VersionTLS12 || tr.base.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("unsafe public client configuration")
	}
	if err := c.CheckRedirect(newRequest(), nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatal("redirect policy changed")
	}
}

func TestSignedMetadataRejectionMatrix(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s := testArchivedMetadata(t, key, 2)
	if _, err := verifyMetadata(s); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		edit func(*metadataPack, *catalogModel)
	}{
		{"schema", func(p *metadataPack, m *catalogModel) { p.Schema = 2 }},
		{"old-sequence", func(p *metadataPack, m *catalogModel) { p.Sequence = 0 }},
		{"large-sequence", func(p *metadataPack, m *catalogModel) { p.Sequence = 1000000001 }},
		{"empty-scope", func(p *metadataPack, m *catalogModel) { p.Models["glm-cn"] = nil }},
		{"unknown-scope", func(p *metadataPack, m *catalogModel) { p.Models["unknown"] = []catalogModel{*m} }},
		{"duplicate", func(p *metadataPack, m *catalogModel) { p.Models["glm-cn"] = []catalogModel{*m, *m} }},
		{"negative-limit", func(p *metadataPack, m *catalogModel) { m.OutputK = -1 }},
		{"large-limit", func(p *metadataPack, m *catalogModel) { m.ContextTokens = 100000001 }},
		{"long-label", func(p *metadataPack, m *catalogModel) { m.ContextLabel = strings.Repeat("x", 1001) }},
		{"format-control", func(p *metadataPack, m *catalogModel) { m.Evidence = "\u202e" }},
		{"insecure-url", func(p *metadataPack, m *catalogModel) { m.SourceURL = "http://example.invalid" }},
		{"credential-url", func(p *metadataPack, m *catalogModel) { m.SourceURL = "https://user@example.invalid" }},
		{"invalid-date", func(p *metadataPack, m *catalogModel) { m.Checked = "not-a-date" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var p metadataPack
			if err := json.Unmarshal(s.Payload, &p); err != nil {
				t.Fatal(err)
			}
			tc.edit(&p, &p.Models["glm-cn"][0])
			b, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			envelope := signedMetadata{Payload: b, Signature: ed25519.Sign(key, append([]byte(catalogDomain), b...)), PublicKey: s.PublicKey}
			if _, err := verifyMetadata(envelope); err == nil {
				t.Fatal("correctly signed but unsafe metadata accepted")
			}
		})
	}
	for _, bad := range []signedMetadata{
		{Payload: s.Payload, Signature: s.Signature[:63], PublicKey: s.PublicKey},
		{Payload: s.Payload, Signature: s.Signature, PublicKey: s.PublicKey[:31]},
		{Payload: make([]byte, (1<<20)+1), Signature: s.Signature, PublicKey: s.PublicKey},
	} {
		if _, err := verifyMetadata(bad); err == nil {
			t.Fatal("malformed signed envelope accepted")
		}
	}
}

func TestCatalogVerifyDoesNotInstall(t *testing.T) {
	a := App{Root: t.TempDir()}
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s := testArchivedMetadata(t, key, 2)
	file := filepath.Join(a.Root, "input.json")
	if err := writeJSON(file, s); err != nil {
		t.Fatal(err)
	}
	if err := catalogCommand(a, []string{"verify", file, "wrong-fingerprint"}); err == nil {
		t.Fatal("incorrect signer accepted")
	}
	if err := catalogCommand(a, []string{"verify", file, keyFingerprint(s.PublicKey)}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(metadataVersionsPath(a)); !os.IsNotExist(err) {
		t.Fatal("verify wrote archive")
	}
	if err := metadataVersionCommand(a, []string{"history"}); err != nil {
		t.Fatal(err)
	}
	if err := catalogCommand(a, []string{"unknown"}); err == nil {
		t.Fatal("unknown catalog command accepted")
	}
}

func TestContextBudgetParsingAndReset(t *testing.T) {
	for raw, want := range map[string]int{"1": 1, "128k": 128000, "1m": 1000000, "10m": 10000000, "10000000": 10000000} {
		if got, err := parseBudget(raw); err != nil || got != want {
			t.Fatal(raw, got, err)
		}
	}
	for _, raw := range []string{"", "0", "0k", "k", "m", "-1", "1.5m", "128K", "11m", "10000001", "1000000000000", " 128k"} {
		if _, err := parseBudget(raw); err == nil {
			t.Fatal("invalid budget", raw)
		}
	}
	p := sample()
	p.Context, p.Compact = 256000, 128000
	q, err := applyContext(p, "reset", "", false)
	if err != nil || q.Context != 0 || q.Compact != 0 || p.Context != 256000 {
		t.Fatal(q, err)
	}
	if _, err := applyContext(p, "reset", "128k", false); err == nil {
		t.Fatal("reset accepted compact override")
	}
	for _, id := range []string{"official", "kimi-code"} {
		if _, err := applyContext(mustPreset(t, id), "reset", "", false); err == nil {
			t.Fatal("reset bypassed provider policy", id)
		}
	}
	if _, err := applyContext(p, "max", "", false); err == nil {
		t.Fatal("unknown context policy promoted to reviewed")
	}
}

func TestContextCommandPreviewAndPersistence(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	a := App{Root: t.TempDir()}
	if err := os.Mkdir(filepath.Join(a.Root, "profiles"), 0700); err != nil {
		t.Fatal(err)
	}
	p := mustPreset(t, "ark-coding")
	p.Model = "deepseek-v4.1-flash[1m]"
	path := a.profilePath(p.ID)
	if err := writeJSON(path, p); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.contextCommand([]string{"show", p.ID}); err != nil {
		t.Fatal(err)
	}
	if err := a.contextCommand([]string{"preview", p.ID, "512k", "--compact", "256k"}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"set", p.ID, "keep"}, {"set", p.ID, "512k", "--compact", "1m"}, {"set", p.ID, "512k", "--unknown"}, {"unknown", p.ID}, {"set", p.ID, ""}} {
		if err := a.contextCommand(args); err == nil {
			t.Fatal("invalid context command accepted", args)
		}
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, before) {
		t.Fatal("preview or rejected command changed profile")
	}
	if err := a.contextCommand([]string{"set", p.ID, "512k", "--compact", "256k"}); err != nil {
		t.Fatal(err)
	}
	q, err := a.load(p.ID)
	if err != nil || q.Context != 512000 || q.Compact != 256000 || !bytes.Equal(bindingVersion(p, 2), bindingVersion(q, 2)) {
		t.Fatal("saved context changed access identity or budget", err)
	}
}

func TestCustomModelCommandsPreserveAccessIdentity(t *testing.T) {
	a := App{Root: t.TempDir()}
	if err := os.Mkdir(filepath.Join(a.Root, "profiles"), 0700); err != nil {
		t.Fatal(err)
	}
	p := sample()
	if err := writeJSON(a.profilePath(p.ID), p); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		if err := a.customModelCommand(args); err != nil {
			t.Fatal(args, err)
		}
	}
	run("list", p.ID)
	run("add", p.ID, "synthetic-model", "--context", "256000", "--output", "32000")
	run("update", p.ID, "synthetic-model", "--context", "512000")
	run("list", p.ID)
	run("history", p.ID)
	run("del", p.ID, "synthetic-model")
	run("rollback", p.ID, "1")
	q, err := a.load(p.ID)
	if err != nil || q.CustomModels == nil || q.CustomModels.Version != 4 || q.CustomModels.Models["synthetic-model"].ContextTokens != 256000 || !bytes.Equal(bindingVersion(p, 2), bindingVersion(q, 2)) || q.Model != p.Model {
		t.Fatal("custom model operation changed execution identity", err)
	}
	before, err := os.ReadFile(a.profilePath(p.ID))
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", p.ID, "synthetic-model"}, {"update", p.ID, "missing"}, {"del", p.ID, "missing"}, {"rollback", p.ID, "999"}, {"rollback", p.ID, "bad"}, {"add", p.ID, "bad-model", "--output", "-1"}, {"list", "official"}, {"unknown", p.ID}} {
		if err := a.customModelCommand(args); err == nil {
			t.Fatal("invalid custom model command accepted", args)
		}
	}
	if got, err := os.ReadFile(a.profilePath(p.ID)); err != nil || !bytes.Equal(got, before) {
		t.Fatal("failed custom model command changed profile")
	}
}

func TestForwardedArgumentBoundaries(t *testing.T) {
	for _, args := range [][]string{{"--resume"}, {"--resume", "--verbose"}, {"-r", "-p"}, {"--model=x"}, {"--settings=x"}, {"--permission-mode=unsafe"}, {"--"}, {"-unknown"}} {
		if validateArgs(args) == nil {
			t.Fatal("unsafe or incomplete arguments accepted", args)
		}
	}
	for _, args := range [][]string{{"-r", "synthetic-session"}, {"--resume", "synthetic-session", "--verbose"}, {"--print", "synthetic prompt"}, {"--continue"}} {
		if err := validateArgs(args); err != nil {
			t.Fatal("supported arguments rejected", err)
		}
	}
}

func TestCompletionProfilesExcludeInvalidFiles(t *testing.T) {
	a := App{Root: t.TempDir()}
	dir := filepath.Join(a.Root, "profiles")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	p := mustPreset(t, "ark-coding")
	if err := writeJSON(a.profilePath(p.ID), p); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"bad.json", "official.json", "list.json", "UPPER.json", "ignore.txt"} {
		if err := writeAtomic(filepath.Join(dir, name), []byte("invalid")); err != nil {
			t.Fatal(err)
		}
	}
	profiles := completionProfiles(a)
	if len(profiles) != 3 || profiles["ark"].ID != p.ID || profiles["official"].Auth != "native" {
		t.Fatal("completion exposed invalid profiles or lost scoped alias")
	}
}

type coverageTestReader struct{}

func (coverageTestReader) Read([]byte) (int, error) {
	return 0, fmt.Errorf("synthetic read failure")
}

func TestLimitedReaderFailureAndBound(t *testing.T) {
	if _, err := limited(coverageTestReader{}); err == nil {
		t.Fatal("reader failure swallowed")
	}
	if b, err := limited(strings.NewReader("synthetic")); err != nil || string(b) != "synthetic" {
		t.Fatal("valid reader rejected", err)
	}
	if _, err := limited(io.LimitReader(bytes.NewReader(make([]byte, maxFile+1)), int64(maxFile+1))); err == nil {
		t.Fatal("oversized reader accepted")
	}
}
