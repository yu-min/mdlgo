package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAuthenticatedInvalidVaultPlaintextRejected(t *testing.T) {
	p := sample()
	pw := []byte("synthetic passphrase")
	r := Record{Version: 1, KDF: "pbkdf2-hmac-sha256", Rounds: rounds, Salt: bytes.Repeat([]byte{1}, 16), Nonce: bytes.Repeat([]byte{2}, 12)}
	k := derive(pw, r.Salt, r.Rounds)
	defer clear(k)
	block, err := aes.NewCipher(k)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	// Even authentic ciphertext must not yield an invalid credential.
	r.Ciphertext = gcm.Seal(nil, r.Nonce, []byte("invalid\ncredential"), bindingVersion(p, 1))
	plain, err := unseal(p, pw, r)
	if plain != nil || err == nil || err.Error() != "invalid API credential" {
		t.Fatal("authenticated invalid credential accepted")
	}
}

func TestApprovedPublicTransportWithLocalTLSFixture(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "registry.npmjs.org" || r.Method != "GET" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("incorrect metadata request")
		}
		_, _ = w.Write([]byte("{\"name\":\"@anthropic-ai/claude-code\",\"version\":\"2.1.346\"}"))
	}))
	defer server.Close()
	host, _, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	base := server.Client().Transport.(*http.Transport).Clone()
	base.Proxy = nil
	base.TLSClientConfig.ServerName = host
	base.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "registry.npmjs.org:443" {
			return nil, errors.New("unexpected fixture destination")
		}
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	client := &http.Client{Transport: publicTransport{base: base}, CheckRedirect: updateClient().CheckRedirect}
	defer client.CloseIdleConnections()
	if got, err := fetchRelease(client, npmClaude+"latest"); err != nil || got != "2.1.346" {
		t.Fatal(got, err)
	}
}

func TestMetadataAdvanceRejectsInvalidEnvelopeAndArchive(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	valid := testArchivedMetadata(t, key, 2)
	bad := valid
	bad.Signature = append([]byte(nil), valid.Signature...)
	bad.Signature[0] ^= 1
	if _, err := advanceMetadataVersions(metadataVersions{}, bad); err == nil {
		t.Fatal("invalid update accepted")
	}
	old := metadataVersions{Highest: 3, Active: 3, Packs: []signedMetadata{valid}}
	if _, err := advanceMetadataVersions(old, testArchivedMetadata(t, key, 4)); err == nil {
		t.Fatal("invalid existing archive accepted")
	}
}

func TestCIFilesystemFailureBoundaries(t *testing.T) {
	a := isolatedCLIHome(t)
	if err := dispatch([]string{"init"}); err != nil {
		t.Fatal(err)
	}
	wide := filepath.Join(a.Home, "wide")
	if err := os.Mkdir(wide, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(wide, 0755); err != nil {
		t.Fatal(err)
	}
	if privateDir(wide) == nil {
		t.Fatal("non-private final directory accepted")
	}
	if safeParents(filepath.Join(a.Home, "missing", "child")) == nil {
		t.Fatal("missing ancestor accepted")
	}
	t.Setenv("HOME", "")
	if app, err := newApp(); err == nil {
		app.close()
		t.Fatal("missing home accepted")
	}
	t.Setenv("HOME", filepath.Join(a.Home, "missing"))
	if app, err := newApp(); err == nil {
		app.close()
		t.Fatal("nonexistent home accepted")
	}
	t.Setenv("HOME", a.Home)
	if err := os.Chmod(a.Home, 0777); err != nil {
		t.Fatal(err)
	}
	if app, err := newApp(); err == nil {
		app.close()
		t.Fatal("unsafe home accepted")
	}
	if err := os.Chmod(a.Home, 0700); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(a.Root, "lock")
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(a.Home, "sentinel")
	if err := writeAtomic(sentinel, []byte("preserve")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(sentinel, lock); err != nil {
		t.Fatal(err)
	}
	if app, err := newApp(); err == nil {
		app.close()
		t.Fatal("symlink lock accepted")
	}
	if got, err := os.ReadFile(sentinel); err != nil || string(got) != "preserve" {
		t.Fatal("rejected lock changed target")
	}
	denied := filepath.Join(a.Home, "denied")
	if err := os.Mkdir(denied, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(denied, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(denied, 0700) })
	if err := writeAtomic(filepath.Join(denied, "file"), []byte("x")); err == nil {
		t.Fatal("inaccessible write accepted")
	}
	if err := inspectSettings(filepath.Join(denied, "settings.json")); err == nil {
		t.Fatal("inaccessible settings treated as absent")
	}
	if privateDir(filepath.Join(denied, "child")) == nil {
		t.Fatal("inaccessible directory accepted")
	}
}

func TestCISettingsAndExecutableFailureBoundaries(t *testing.T) {
	a := isolatedCLIHome(t)
	d := filepath.Join(a.Home, ".claude")
	if err := os.Mkdir(d, 0700); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(d, "settings.json")
	if err := writeAtomic(settings, []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(settings, 0000); err != nil {
		t.Fatal(err)
	}
	if inspectSettings(settings) == nil {
		t.Fatal("unreadable settings accepted")
	}
	if err := os.Chmod(settings, 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeAtomic(settings, bytes.Repeat([]byte("x"), maxFile+1)); err != nil {
		t.Fatal(err)
	}
	if inspectSettings(settings) == nil {
		t.Fatal("oversized settings accepted")
	}
	if err := os.Remove(settings); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "/synthetic/custom")
	if a.checkSettings() == nil {
		t.Fatal("custom settings directory accepted")
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	managed := filepath.Join(d, "managed-settings.json")
	if err := writeAtomic(managed, []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if a.checkSettings() == nil {
		t.Fatal("managed settings ignored")
	}
	if err := os.Remove(managed); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(d, 0777); err != nil {
		t.Fatal(err)
	}
	if a.checkSettings() == nil {
		t.Fatal("writable settings directory accepted")
	}
	if err := os.Chmod(d, 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(a.Home, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if _, err := safeClaude(); err == nil {
		t.Fatal("missing Claude accepted")
	}
	fake := filepath.Join(bin, "claude")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nexit 99\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(bin, 0777); err != nil {
		t.Fatal(err)
	}
	if _, err := safeClaude(); err == nil {
		t.Fatal("Claude under writable ancestor accepted")
	}
}

func TestSavedContextPolicyRejectsInconsistentState(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	unknown := sample()
	unknown.ContextMode = "128k"
	kimi := mustPreset(t, "kimi-code")
	kimi.ContextMode = "default"
	kimi.Compact = 128000
	ark := mustPreset(t, "ark-coding")
	ark.Model = "deepseek-v4.1-flash[1m]"
	ark.ContextMode = "512k"
	ark.Context, ark.Compact = 512000, 256000
	ark.Roles = nil
	badCompact := ark
	badCompact.Compact = 99999
	badContext := ark
	badContext.Context = 256000
	badRole := ark
	badRole.Roles = map[string]string{"haiku": "synthetic-unknown"}
	for _, p := range []Profile{unknown, kimi, badCompact, badContext, badRole} {
		if validateContextBounds(p) == nil {
			t.Fatal("inconsistent saved policy accepted", p.ID, p.ContextMode)
		}
	}
	if err := validateContextBounds(ark); err != nil {
		t.Fatal("valid saved policy rejected", err)
	}
}

func TestContextCompactPolicyAdditionalCases(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ark := mustPreset(t, "ark-coding")
	ark.Model = "deepseek-v4.1-flash"
	ark.Context, ark.Compact, ark.ContextMode = 0, 0, ""
	ark.Roles = nil
	if q, err := applyContext(ark, "", "128k", false); err != nil || q.Compact != 128000 {
		t.Fatal("reviewed compact-only budget rejected", err)
	}
	unknown := sample()
	unknown.Context = 256000
	if q, err := applyContext(unknown, "", "128k", false); err != nil || q.Compact != 128000 {
		t.Fatal("conservative existing budget rejected", err)
	}
	unknown.Roles = map[string]string{"haiku": "synthetic-role"}
	if _, err := applyContext(unknown, "", "128k", false); err == nil {
		t.Fatal("unknown role allowed new compact budget")
	}
	unknown.Roles = nil
	if _, err := applyContext(unknown, "", "default", false); err == nil {
		t.Fatal("invented default accepted")
	}
	if _, err := applyContext(unknown, "discovered", "", false); err == nil {
		t.Fatal("discovered mode accepted without evidence")
	}
	unknown.Provider = ""
	if _, err := applyContext(unknown, "", "128k", false); err == nil {
		t.Fatal("invalid profile accepted")
	}
	role := ark
	role.Roles = map[string]string{"haiku": "synthetic-unknown"}
	if _, err := applyContext(role, "512k", "", false); err == nil {
		t.Fatal("unknown role allowed extended mode")
	}
	role.Compact = 128000
	if _, err := applyContext(role, "", "256k", false); err == nil {
		t.Fatal("unknown role allowed compact expansion")
	}
	role.Model = "deepseek-v4.1-flash[1m]"
	role.Roles = map[string]string{"haiku": "doubao-seed-2.0-mini"}
	role.Compact = 0
	if q, err := applyContext(role, "", "128k", false); err != nil || q.Compact != 128000 {
		t.Fatal("role-compatible compact rejected", err)
	}
	if _, err := applyContext(role, "", "default", false); err == nil {
		t.Fatal("role-incompatible default accepted")
	}
	q, err := applyContext(ark, "512k", "256k", false)
	if err != nil {
		t.Fatal(err)
	}
	if q, err = applyContext(q, "", "default", false); err != nil || q.Compact != 512000 {
		t.Fatal("reviewed mode default rejected", err)
	}
	kimi := mustPreset(t, "kimi-code")
	if q, err := applyContext(kimi, "", "default", false); err != nil || q.Compact != 262144 {
		t.Fatal("matched standard default rejected", err)
	}
	if q, err := applyContext(kimi, "", "256k", false); err != nil || q.Compact != 262144 {
		t.Fatal("matched standard explicit compact rejected", err)
	}
	q, err = applyContext(kimi, "max", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if q, err = applyContext(q, "", "1m", true); err != nil || q.Compact != 1048576 {
		t.Fatal("matched extended compact rejected", err)
	}
}
