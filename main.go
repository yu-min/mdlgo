package main

import (
	"bufio"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"golang.org/x/crypto/argon2"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

const version = "0.1.0-beta.1"
const rounds = 600000
const argonRounds = 3
const argonMemoryKiB = 65536
const argonParallelism = 4
const maxFile = 4 << 20

//go:embed presets/providers.json
var registryJSON []byte
var idRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
var modelRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+\-\[\]]{0,199}$`)

type Profile struct {
	ID           string            `json:"id"`
	Provider     string            `json:"provider"`
	Plan         string            `json:"plan"`
	Endpoint     string            `json:"endpoint,omitempty"`
	Auth         string            `json:"auth"`
	Model        string            `json:"model,omitempty"`
	Context      int               `json:"context,omitempty"`
	ContextMode  string            `json:"context_mode,omitempty"`
	Compact      int               `json:"compact,omitempty"`
	Effort       string            `json:"effort,omitempty"`
	TimeoutMS    int               `json:"timeout_ms,omitempty"`
	FullPrompt   bool              `json:"full_prompt,omitempty"`
	Source       string            `json:"source,omitempty"`
	Roles        map[string]string `json:"roles,omitempty"`
	Aliases      map[string]string `json:"aliases,omitempty"`
	CustomModels *customRegistry   `json:"custom_models,omitempty"`
}
type Record struct {
	Version     int    `json:"version"`
	KDF         string `json:"kdf"`
	Rounds      int    `json:"rounds"`
	MemoryKiB   uint32 `json:"memory_kib,omitempty"`
	Parallelism uint8  `json:"parallelism,omitempty"`
	Salt        []byte `json:"salt"`
	Nonce       []byte `json:"nonce"`
	Ciphertext  []byte `json:"ciphertext"`
}
type Config struct {
	Current string `json:"current"`
}
type App struct {
	Home, Root, Vault string
	lock              *os.File
}

// The access registry is independent of model defaults and discovery sources.
//
//go:embed presets/model-policy.json
var modelPolicyJSON []byte

type ProviderSpec struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Plan     string `json:"plan"`
	Endpoint string `json:"endpoint,omitempty"`
	Auth     string `json:"auth"`
	Source   string `json:"source,omitempty"`
}

func providers() []ProviderSpec {
	var p []ProviderSpec
	if err := strictJSON(registryJSON, &p); err != nil {
		panic("invalid access registry")
	}
	return p
}

type ModelPolicy struct {
	Model      string            `json:"model,omitempty"`
	Context    int               `json:"context,omitempty"`
	Compact    int               `json:"compact,omitempty"`
	Effort     string            `json:"effort,omitempty"`
	TimeoutMS  int               `json:"timeout_ms,omitempty"`
	FullPrompt bool              `json:"full_prompt,omitempty"`
	Roles      map[string]string `json:"roles,omitempty"`
}

func registry() []Profile {
	var policies map[string]ModelPolicy
	if err := strictJSON(modelPolicyJSON, &policies); err != nil {
		panic("invalid model policy registry")
	}
	var out []Profile
	for _, q := range providers() {
		m := policies[q.ID]
		p := Profile{ID: q.ID, Provider: q.Provider, Plan: q.Plan, Endpoint: q.Endpoint, Auth: q.Auth, Source: q.Source, Model: m.Model, Context: m.Context, Compact: m.Compact, Effort: m.Effort, TimeoutMS: m.TimeoutMS, FullPrompt: m.FullPrompt, Roles: m.Roles}
		out = append(out, p)
	}
	return out
}
func presetIdentity(p Profile) string {
	for _, q := range providers() {
		if p.Provider == q.Provider && p.Plan == q.Plan && p.Endpoint == q.Endpoint && p.Auth == q.Auth && (q.Endpoint != "" || q.Auth == "native") {
			return q.ID
		}
	}
	return ""
}
func preset(id string) (Profile, bool) {
	for _, p := range registry() {
		if p.ID == id {
			return p, true
		}
	}
	return Profile{}, false
}
func validID(id string) error {
	if !idRE.MatchString(id) {
		return errors.New("invalid profile ID")
	}
	return nil
}
func endpoint(s string) error {
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || u.ForceQuery || strings.ContainsAny(s, "\r\n\t \\") || u.RawPath != "" || strings.Contains(s, "%") {
		return errors.New("endpoint must be an HTTPS URL without credentials, encoded path, query or fragment")
	}
	if u.Port() != "" && u.Port() != "443" {
		return errors.New("only HTTPS port 443 is supported")
	}
	for _, part := range strings.Split(u.Path, "/") {
		if part == "." || part == ".." {
			return errors.New("ambiguous endpoint path")
		}
	}
	return nil
}
func validate(p Profile) error {
	if e := validID(p.ID); e != nil {
		return e
	}
	if p.Provider == "" || p.Plan == "" {
		return errors.New("missing provider or plan")
	}
	if p.Auth == "native" {
		if p.ID != "official" || p.Endpoint != "" || p.Model != "" || len(p.Roles) > 0 || len(p.Aliases) > 0 || p.CustomModels != nil {
			return errors.New("invalid native profile")
		}
		return validateContextBounds(p)
	}
	if p.Auth != "bearer" && p.Auth != "api-key" {
		return errors.New("unsupported auth type")
	}
	if e := endpoint(p.Endpoint); e != nil {
		return e
	}
	if !modelRE.MatchString(p.Model) {
		return errors.New("a valid model ID is required")
	}
	if p.Context < 0 || p.Context > 10000000 || p.Compact < 0 || p.Compact > 10000000 || (p.Context > 0 && p.Compact > p.Context) {
		return errors.New("invalid context window")
	}
	if p.TimeoutMS < 0 || p.TimeoutMS > 2147483647 {
		return errors.New("invalid timeout")
	}
	if p.Effort != "" && p.Effort != "low" && p.Effort != "medium" && p.Effort != "high" && p.Effort != "max" {
		return errors.New("invalid effort")
	}
	for k, v := range p.Roles {
		if _, ok := roleEnv[k]; !ok || !modelRE.MatchString(v) {
			return errors.New("invalid model mapping")
		}
	}
	if e := validateContextBounds(p); e != nil {
		return e
	}
	if e := validateCustomRegistry(p); e != nil {
		return e
	}
	return validateAliases(p)
}

// Domain separator binds secrets to this application.
func bindingVersion(p Profile, version int) []byte {
	b, _ := json.Marshal([]string{fmt.Sprintf("mdlgo-vault-v%d", version), p.ID, p.Provider, p.Plan, p.Endpoint, p.Auth})
	return b
}

// RFC 8018 PBKDF2, one 32-byte block with HMAC-SHA256. Kept small for review.
func derive(password, salt []byte, n int) []byte {
	h := hmac.New(sha256.New, password)
	h.Write(salt)
	h.Write([]byte{0, 0, 0, 1})
	u := h.Sum(nil)
	out := append([]byte(nil), u...)
	for i := 1; i < n; i++ {
		h.Reset()
		h.Write(u)
		u = h.Sum(u[:0])
		for j := range out {
			out[j] ^= u[j]
		}
	}
	clear(u)
	return out
}
func seal(p Profile, password, key []byte) (Record, error) {
	r := Record{Version: 2, KDF: "argon2id", Rounds: argonRounds, MemoryKiB: argonMemoryKiB, Parallelism: argonParallelism, Salt: make([]byte, 16), Nonce: make([]byte, 12)}
	if len(password) < 12 {
		return r, errors.New("vault passphrase must contain at least 12 bytes; use a long unique phrase")
	}
	if e := validateCredential(p, key); e != nil {
		return r, e
	}
	if _, e := rand.Read(r.Salt); e != nil {
		return r, e
	}
	if _, e := rand.Read(r.Nonce); e != nil {
		return r, e
	}
	k := argon2.IDKey(password, r.Salt, argonRounds, argonMemoryKiB, argonParallelism, 32)
	defer clear(k)
	b, e := aes.NewCipher(k)
	if e != nil {
		return r, e
	}
	g, e := cipher.NewGCM(b)
	if e != nil {
		return r, e
	}
	r.Ciphertext = g.Seal(nil, r.Nonce, key, bindingVersion(p, r.Version))
	return r, nil
}
func unseal(p Profile, password []byte, r Record) ([]byte, error) {
	legacy := r.Version == 1 && r.KDF == "pbkdf2-hmac-sha256" && r.Rounds == rounds && r.MemoryKiB == 0 && r.Parallelism == 0
	modern := r.Version == 2 && r.KDF == "argon2id" && r.Rounds == argonRounds && r.MemoryKiB == argonMemoryKiB && r.Parallelism == argonParallelism
	if (!legacy && !modern) || len(r.Salt) != 16 || len(r.Nonce) != 12 || len(r.Ciphertext) < 17 || len(r.Ciphertext) > 8208 {
		return nil, errors.New("unsupported or malformed vault record")
	}
	var k []byte
	if legacy {
		k = derive(password, r.Salt, r.Rounds)
	} else {
		k = argon2.IDKey(password, r.Salt, argonRounds, argonMemoryKiB, argonParallelism, 32)
	}
	defer clear(k)
	b, e := aes.NewCipher(k)
	if e != nil {
		return nil, e
	}
	g, e := cipher.NewGCM(b)
	if e != nil {
		return nil, e
	}
	v, e := g.Open(nil, r.Nonce, r.Ciphertext, bindingVersion(p, r.Version))
	if e != nil {
		return nil, errors.New("vault unlock failed: passphrase, binding or ciphertext invalid")
	}
	if e := validateCredential(p, v); e != nil {
		clear(v)
		return nil, e
	}
	return v, nil
}
func own(fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}
func privateDir(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("private directory must be absolute")
	}
	var ensure func(string) error
	ensure = func(d string) error {
		if d != filepath.Dir(d) {
			if e := ensure(filepath.Dir(d)); e != nil {
				return e
			}
		}
		fi, e := os.Lstat(d)
		if os.IsNotExist(e) {
			if e = os.Mkdir(d, 0700); e != nil {
				return e
			}
			fi, e = os.Lstat(d)
		}
		if e != nil {
			return e
		}
		if !fi.IsDir() || fi.Mode().Perm()&0022 != 0 || (!own(fi) && fi.Sys().(*syscall.Stat_t).Uid != 0) {
			return fmt.Errorf("unsafe directory: %s", d)
		}
		return nil
	}
	if e := ensure(path); e != nil {
		return e
	}
	fi, e := os.Lstat(path)
	if e != nil {
		return e
	}
	if !own(fi) || fi.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("unsafe private directory: %s (require owner and 0700)", path)
	}
	return nil
}
func safeParents(path string) error {
	for d := filepath.Dir(path); ; d = filepath.Dir(d) {
		fi, e := os.Lstat(d)
		if e != nil {
			return e
		}
		if !fi.IsDir() || fi.Mode().Perm()&0022 != 0 || (!own(fi) && fi.Sys().(*syscall.Stat_t).Uid != 0) {
			return fmt.Errorf("unsafe ancestor: %s", d)
		}
		if d == filepath.Dir(d) {
			return nil
		}
	}
}
func readPrivate(path string) ([]byte, error) {
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	fi, e := f.Stat()
	if e != nil {
		return nil, e
	}
	if !fi.Mode().IsRegular() || !own(fi) || fi.Mode().Perm()&0077 != 0 || fi.Sys().(*syscall.Stat_t).Nlink != 1 {
		return nil, fmt.Errorf("unsafe private file: %s (require regular owner-only file)", path)
	}
	return limited(f)
}
func limited(f io.Reader) ([]byte, error) {
	b, e := io.ReadAll(io.LimitReader(f, maxFile+1))
	if e != nil {
		return nil, e
	}
	if len(b) > maxFile {
		return nil, errors.New("file exceeds size limit")
	}
	return b, nil
}
func readJSON(path string, v any) error {
	b, e := readPrivate(path)
	if e != nil {
		return e
	}
	defer clear(b)
	return strictJSON(b, v)
}
func strictJSON(b []byte, v any) error {
	if e := uniqueJSON(b); e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return errors.New("invalid JSON schema")
	}
	return nil
}

// Match encoding/json's Unicode simple-fold equivalence, including non-ASCII
// variants of ASCII field names. ToLower alone does not cover every orbit.
func jsonKeyFold(s string) string {
	return strings.Map(func(r rune) rune {
		min := r
		for x := unicode.SimpleFold(r); x != r; x = unicode.SimpleFold(x) {
			if x < min {
				min = x
			}
		}
		return min
	}, s)
}
func uniqueJSON(b []byte) error {
	if !utf8.Valid(b) {
		return errors.New("invalid JSON UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	var walk func(int) error
	walk = func(depth int) error {
		if depth > 64 {
			return errors.New("JSON nesting limit")
		}
		t, e := d.Token()
		if e != nil {
			return e
		}
		switch t {
		case json.Delim('{'):
			seen := map[string]bool{}
			for d.More() {
				k, e := d.Token()
				if e != nil {
					return e
				}
				s, ok := k.(string)
				if !ok || seen[jsonKeyFold(s)] {
					return errors.New("duplicate or invalid JSON key")
				}
				seen[jsonKeyFold(s)] = true
				if e = walk(depth + 1); e != nil {
					return e
				}
			}
			_, e = d.Token()
			return e
		case json.Delim('['):
			for d.More() {
				if e = walk(depth + 1); e != nil {
					return e
				}
			}
			_, e = d.Token()
			return e
		}
		return nil
	}
	if e := walk(0); e != nil {
		return errors.New("invalid or ambiguous JSON")
	}
	if _, e := d.Token(); e != io.EOF {
		return errors.New("trailing JSON data")
	}
	return nil
}
func writeAtomic(path string, b []byte) error {
	if fi, e := os.Lstat(path); e == nil {
		if !fi.Mode().IsRegular() || !own(fi) || fi.Sys().(*syscall.Stat_t).Nlink != 1 {
			return errors.New("unsafe write target")
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".mdlgo-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if e = f.Chmod(0600); e != nil {
		return e
	}
	if _, e = f.Write(b); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	d, e := os.Open(filepath.Dir(path))
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func writeJSON(path string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	defer clear(b)
	return writeAtomic(path, append(b, '\n'))
}

// Only the current application namespace is used. No migration or discovery.
func resolveAppPaths(h string) (App, error) {
	return App{Home: h, Root: filepath.Join(h, ".config", "mdlgo"), Vault: filepath.Join(h, ".local", "share", "mdlgo", "vault")}, nil
}

func newApp() (App, error) {
	h, e := os.UserHomeDir()
	if e != nil {
		return App{}, e
	}
	h, e = filepath.EvalSymlinks(h)
	if e != nil {
		return App{}, e
	}
	a, e := resolveAppPaths(h)
	if e != nil {
		return a, e
	}
	for _, d := range []string{a.Root, filepath.Join(a.Root, "profiles"), a.Vault} {
		if e = privateDir(d); e != nil {
			return a, e
		}
		if e = safeParents(d); e != nil {
			return a, e
		}
	}
	f, e := os.OpenFile(filepath.Join(a.Root, "lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return a, e
	}
	fi, e := f.Stat()
	if e != nil || !fi.Mode().IsRegular() || !own(fi) || fi.Mode().Perm()&0077 != 0 || fi.Sys().(*syscall.Stat_t).Nlink != 1 {
		_ = f.Close() // preserve the primary lock error
		return a, errors.New("unsafe lock")
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		_ = f.Close() // preserve the primary lock error
		return a, errors.New("another mdlgo command holds the lock; retry")
	}
	a.lock = f
	return a, nil
}
func (a *App) close() {
	if a.lock != nil {
		_ = a.lock.Close() // best-effort cleanup of an advisory lock
		a.lock = nil
	}
}
func (a App) profilePath(id string) string { return filepath.Join(a.Root, "profiles", id+".json") }
func (a App) keyPath(id string) string     { return filepath.Join(a.Vault, id+".enc") }
func (a App) load(id string) (Profile, error) {
	var p Profile
	if e := validID(id); e != nil {
		return p, e
	}
	if id == "official" {
		p, _ = preset(id)
		return p, nil
	}
	if e := readJSON(a.profilePath(id), &p); e != nil {
		return p, e
	}
	if p.ID != id {
		return p, errors.New("profile ID mismatch")
	}
	return p, validate(p)
}
func (a App) current() (string, error) {
	var c Config
	e := readJSON(filepath.Join(a.Root, "config.json"), &c)
	if os.IsNotExist(e) {
		return "official", nil
	}
	if e != nil {
		return "", e
	}
	return c.Current, validID(c.Current)
}
func (a App) unlock(p Profile) ([]byte, error) {
	var r Record
	if e := readJSON(a.keyPath(p.ID), &r); e != nil {
		return nil, e
	}
	pw, e := secretPrompt("Vault passphrase: ")
	if e != nil {
		return nil, e
	}
	defer clear(pw)
	key, err := unseal(p, pw, r)
	if err != nil {
		return nil, err
	}
	if r.Version == 1 {
		// No silent migration on launch; explicit upgrade command keeps changes under user control.
		fmt.Fprintln(os.Stderr, "[vault] PBKDF2 record; run mdlgo key upgrade "+p.ID+" to migrate to Argon2id")
	}
	return key, nil
}
func (a App) setKey(p Profile, replace bool) error {
	if replace {
		old, e := a.unlock(p)
		if e != nil {
			return e
		}
		clear(old)
	}
	key, e := secretPrompt("API Key: ")
	if e != nil {
		return e
	}
	defer clear(key)
	pw, e := secretPrompt("New credential passphrase (12+ bytes): ")
	if e != nil {
		return e
	}
	defer clear(pw)
	confirm, e := secretPrompt("Confirm passphrase: ")
	if e != nil {
		return e
	}
	defer clear(confirm)
	if !hmac.Equal(pw, confirm) {
		return errors.New("passphrases do not match")
	}
	r, e := seal(p, pw, key)
	if e != nil {
		return e
	}
	return writeJSON(a.keyPath(p.ID), r)
}
func fs(name string) *flag.FlagSet {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	return f
}
func requireNoArgs(f *flag.FlagSet) error {
	if f.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	return nil
}
func (a App) add(args []string) error {
	if len(args) == 0 {
		return a.addWizard()
	}
	presetID := args[0]
	aliases := map[string]string{"glm": "glm-cn", "minimax": "minimax-cn", "kimi": "kimi-code", "mimo": "mimo-api", "ark": "ark-coding"}
	if v := aliases[presetID]; v != "" {
		presetID = v
	}
	p, ok := preset(presetID)
	if !ok || p.Auth == "native" {
		return errors.New("unknown or native preset")
	}
	f := fs("add")
	id := f.String("id", args[0], "")
	m := f.String("model", p.Model, "")
	ep := f.String("endpoint", p.Endpoint, "")
	auth := f.String("auth", p.Auth, "")
	ctx := f.Int("context", p.Context, "")
	compact := f.Int("compact", p.Compact, "")
	eff := f.String("effort", p.Effort, "")
	ephemeral := f.Bool("ephemeral", false, "")
	if e := f.Parse(args[1:]); e != nil {
		return errors.New("invalid add flags")
	}
	if e := requireNoArgs(f); e != nil {
		return e
	}
	if p.Endpoint != "" && *ep != p.Endpoint {
		return errors.New("built-in endpoint is fixed; use custom preset for another endpoint")
	}
	if p.ID != "custom" && *auth != p.Auth {
		return errors.New("built-in auth type is fixed; use custom preset for another auth type")
	}
	*m = modelAlias(p, *m)
	explicit := map[string]bool{}
	f.Visit(func(v *flag.Flag) { explicit[v.Name] = true })
	if *m != p.Model {
		p.Roles = nil
		if !explicit["context"] {
			*ctx = 0
		}
		if !explicit["compact"] {
			*compact = 0
		}
		if !explicit["effort"] {
			*eff = ""
		}
	}
	p.ID = *id
	p.Model = *m
	p.Endpoint = *ep
	p.Auth = *auth
	p.Context = *ctx
	p.Compact = *compact
	p.Effort = *eff
	if e := configureCatalog(&p); e != nil {
		return e
	}
	if e := validate(p); e != nil {
		return e
	}
	if reservedProfile(p.ID) {
		return errors.New("reserved profile ID")
	}
	for _, path := range []string{a.profilePath(p.ID), a.keyPath(p.ID)} {
		if _, e := os.Lstat(path); !os.IsNotExist(e) {
			return errors.New("profile or credential already exists (use a different ID)")
		}
	}
	fmt.Printf("Provider: %s\nPlan: %s\nEndpoint: %s\nAuth: %s\nModel: %s\n", p.Provider, p.Plan, p.Endpoint, p.Auth, p.Model)
	if e := confirmTTY("Trust this exact endpoint and plan? Type yes: "); e != nil {
		return e
	}
	if !*ephemeral {
		if e := a.setKey(p, false); e != nil {
			return e
		}
	}
	if e := writeJSON(a.profilePath(p.ID), p); e != nil {
		if !*ephemeral {
			_ = os.Remove(a.keyPath(p.ID))
		}
		return e
	}
	fmt.Println("Profile saved:", p.ID)
	return nil
}
func confirmTTY(prompt string) error {
	f, e := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if e != nil {
		return errors.New("interactive terminal required")
	}
	defer f.Close()
	fmt.Fprint(f, prompt)
	s, e := bufio.NewReader(io.LimitReader(f, 256)).ReadString('\n')
	if e != nil || strings.TrimSpace(s) != "yes" {
		return errors.New("cancelled")
	}
	return nil
}

var roleEnv = map[string]string{"opus": "ANTHROPIC_DEFAULT_OPUS_MODEL", "sonnet": "ANTHROPIC_DEFAULT_SONNET_MODEL", "haiku": "ANTHROPIC_DEFAULT_HAIKU_MODEL", "fable": "ANTHROPIC_DEFAULT_FABLE_MODEL", "subagent": "CLAUDE_CODE_SUBAGENT_MODEL"}

func protected(k string) bool {
	k = strings.ToUpper(k)
	return strings.HasPrefix(k, "ANTHROPIC_") || strings.HasPrefix(k, "CLAUDE_CODE_") || k == "CLAUDE_CONFIG_DIR" || k == "IS_DEMO" || strings.Contains(k, "PROXY") || strings.Contains(k, "CA_BUNDLE") || strings.HasPrefix(k, "NODE_") || strings.HasPrefix(k, "SSL_CERT_") || k == "AWS_CA_BUNDLE"
}
func envFor(base []string, p Profile, key []byte, model string) []string {
	var out []string
	for _, s := range base {
		k, _, ok := strings.Cut(s, "=")
		if !ok || protected(k) {
			continue
		}
		switch k {
		case "HOME", "USER", "LOGNAME", "PATH", "SHELL", "TERM", "COLORTERM", "LANG", "LANGUAGE", "TZ", "TMPDIR", "DISPLAY", "TERM_PROGRAM", "NO_COLOR":
			out = append(out, s)
		default:
			if strings.HasPrefix(k, "LC_") {
				out = append(out, s)
			}
		}
	}
	out = append(out, "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "DISABLE_TELEMETRY=1")
	if p.Auth == "native" {
		return out
	}
	out = append(out, "ANTHROPIC_BASE_URL="+p.Endpoint, "ANTHROPIC_MODEL="+model)
	auth := "ANTHROPIC_AUTH_TOKEN"
	if p.Auth == "api-key" {
		auth = "ANTHROPIC_API_KEY"
	}
	out = append(out, auth+"="+string(key))
	for role, k := range roleEnv {
		v := model
		if p.Roles[role] != "" && model == p.Model {
			v = p.Roles[role]
		}
		out = append(out, k+"="+v)
	}
	if p.Context > 0 && model == p.Model {
		v := fmt.Sprint(p.Context)
		out = append(out, "CLAUDE_CODE_MAX_CONTEXT_TOKENS="+v)
		if p.Compact == 0 {
			out = append(out, "CLAUDE_CODE_AUTO_COMPACT_WINDOW="+v)
		}
	}
	if p.Compact > 0 && model == p.Model {
		out = append(out, "CLAUDE_CODE_AUTO_COMPACT_WINDOW="+fmt.Sprint(p.Compact))
	}
	if p.TimeoutMS > 0 {
		out = append(out, "API_TIMEOUT_MS="+fmt.Sprint(p.TimeoutMS))
	}
	if p.FullPrompt {
		out = append(out, "CLAUDE_CODE_SIMPLE_SYSTEM_PROMPT=0")
	}
	if p.Effort != "" && model == p.Model {
		out = append(out, "CLAUDE_CODE_EFFORT_LEVEL="+p.Effort)
	}
	return out
}
func readState(path string) (map[string]json.RawMessage, []byte, error) {
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if os.IsNotExist(e) {
		return map[string]json.RawMessage{}, nil, nil
	}
	if e != nil {
		return nil, nil, e
	}
	defer f.Close()
	fi, e := f.Stat()
	if e != nil {
		return nil, nil, e
	}
	if !fi.Mode().IsRegular() || !own(fi) || fi.Mode().Perm()&0022 != 0 || fi.Sys().(*syscall.Stat_t).Nlink != 1 {
		return nil, nil, errors.New("unsafe Claude state file")
	}
	b, e := limited(f)
	if e != nil {
		return nil, nil, e
	}
	if e = uniqueJSON(b); e != nil {
		return nil, nil, e
	}
	var m map[string]json.RawMessage
	if e = json.Unmarshal(b, &m); e != nil || m == nil {
		return nil, nil, errors.New("expected a JSON object in Claude state")
	}
	return m, b, nil
}

type OnboardJournal struct {
	Present   bool            `json:"present"`
	Old       json.RawMessage `json:"old"`
	StatePath string          `json:"state_path"`
}

func (a App) onboard(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: mdlgo onboarding status|fix|restore [--yes]")
	}
	path := filepath.Join(a.Home, ".claude.json")
	journal := filepath.Join(a.Root, "onboarding.json")
	m, b, e := readState(path)
	if e != nil {
		return e
	}
	defer clear(b)
	old, exists := m["hasCompletedOnboarding"]
	done := string(old) == "true"
	if exists && !done && string(old) != "false" {
		return errors.New("unexpected onboarding field type")
	}
	switch args[0] {
	case "status":
		fmt.Printf("Onboarding completed: %t\nState file: %s\n", done, path)
		return nil
	case "fix", "restore":
	default:
		return errors.New("unknown onboarding action")
	}
	f := fs("onboarding")
	yes := f.Bool("yes", false, "")
	if e = f.Parse(args[1:]); e != nil || f.NArg() != 0 {
		return errors.New("invalid onboarding flags")
	}
	if e = managedCheck(a.Home); e != nil {
		return e
	}
	if e = customDirCheck(); e != nil {
		return e
	}
	if e = checkClaudeStopped(); e != nil {
		return e
	}
	if args[0] == "fix" {
		if done {
			fmt.Println("Onboarding already completed; unchanged")
			return nil
		}
		if _, e = os.Lstat(journal); !os.IsNotExist(e) {
			return errors.New("existing onboarding journal; restore before a new fix")
		}
		if !*yes {
			if e = confirmTTY("Mark onboarding complete (not login or workspace trust)? Type yes: "); e != nil {
				return e
			}
		}
		j := OnboardJournal{exists, old, path}
		if !exists {
			j.Old = json.RawMessage("null")
		}
		if e = writeJSON(journal, j); e != nil {
			return e
		}
		m["hasCompletedOnboarding"] = json.RawMessage("true")
		if e = compareState(path, b); e != nil {
			_ = os.Remove(journal)
			return e
		}
		if e = writeJSON(path, m); e != nil {
			return e
		}
		fmt.Println("Onboarding state updated; workspace trust and permissions unchanged")
		return nil
	}
	var j OnboardJournal
	if e = readJSON(journal, &j); e != nil {
		return errors.New("no valid mdlgo onboarding journal")
	}
	if j.StatePath != path || !done || (j.Present && string(j.Old) != "false") || (!j.Present && string(j.Old) != "null") {
		return errors.New("onboarding state changed or journal invalid; manual review required")
	}
	if !*yes {
		if e = confirmTTY("Restore original onboarding field? Type yes: "); e != nil {
			return e
		}
	}
	if j.Present {
		m["hasCompletedOnboarding"] = j.Old
	} else {
		delete(m, "hasCompletedOnboarding")
	}
	if e = compareState(path, b); e != nil {
		return e
	}
	if e = writeJSON(path, m); e != nil {
		return e
	}
	if e = os.Remove(journal); e != nil {
		return e
	}
	fmt.Println("Original onboarding field restored")
	return nil
}
func compareState(path string, old []byte) error {
	_, now, e := readState(path)
	defer clear(now)
	if e != nil {
		return e
	}
	if !bytes.Equal(old, now) {
		return errors.New("concurrent Claude state change; retry after closing Claude Code")
	}
	return nil
}
func customDirCheck() error {
	if os.Getenv("CLAUDE_CONFIG_DIR") != "" {
		return errors.New("custom CLAUDE_CONFIG_DIR not supported in alpha; use default profile or unset after reviewing")
	}
	return nil
}
func managedCheck(home string) error {
	paths := []string{"/etc/claude-code/managed-settings.json", "/etc/claude-code/managed-settings.d", "/etc/claude-code/managed-mcp.json", "/Library/Application Support/ClaudeCode/managed-settings.json", "/Library/Application Support/ClaudeCode/managed-settings.d", "/Library/Application Support/ClaudeCode/managed-mcp.json", filepath.Join(home, ".claude", "managed-settings.json")}
	for _, p := range paths {
		if _, e := os.Lstat(p); e == nil {
			return errors.New("managed policy detected; alpha cannot verify effective policy, refusing launch or onboarding modification")
		} else if !os.IsNotExist(e) {
			return errors.New("cannot inspect managed policy location")
		}
	}
	return nil
}
func inspectSettings(path string) error {
	fi, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	if !fi.Mode().IsRegular() || fi.Mode().Perm()&0022 != 0 || !own(fi) || fi.Sys().(*syscall.Stat_t).Nlink != 1 {
		return fmt.Errorf("unsafe settings file: %s", path)
	}
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return e
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil {
		return e
	}
	if !os.SameFile(fi, opened) || !opened.Mode().IsRegular() || opened.Mode().Perm()&0022 != 0 || !own(opened) || opened.Sys().(*syscall.Stat_t).Nlink != 1 {
		return fmt.Errorf("unsafe or changed settings file: %s", path)
	}
	b, e := limited(f)
	if e != nil {
		return e
	}
	defer clear(b)
	if e = uniqueJSON(b); e != nil {
		return fmt.Errorf("invalid settings JSON: %s", path)
	}
	var m map[string]json.RawMessage
	if e = json.Unmarshal(b, &m); e != nil || m == nil {
		return fmt.Errorf("invalid settings object: %s", path)
	}
	for k, v := range m {
		switch strings.ToLower(k) {
		case "apikeyhelper", "model", "modeloverrides", "availablemodels", "forceloginmethod", "forceloginorguuid", "awsauthrefresh", "awscredentialexport", "gcpauthrefresh", "otelheadershelper", "proxy", "credentialhelper", "allowedmodels", "anthropicbaseurl":
			return fmt.Errorf("potential auth/model conflict: %s in %s", k, path)
		case "env":
			var env map[string]json.RawMessage
			if e = json.Unmarshal(v, &env); e != nil {
				return fmt.Errorf("invalid env object: %s", path)
			}
			for n, value := range env {
				if (n == "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC" || n == "DISABLE_TELEMETRY") && privacyEnabled(value) {
					continue
				}
				return fmt.Errorf("settings env requires review: %s in %s", n, path)
			}
		}
	}
	return nil
}
func (a App) checkSettings() error {
	if e := customDirCheck(); e != nil {
		return e
	}
	if e := managedCheck(a.Home); e != nil {
		return e
	}
	cwd, e := os.Getwd()
	if e != nil {
		return e
	}
	cwd, e = filepath.EvalSymlinks(cwd)
	if e != nil {
		return e
	}
	dirs := []string{filepath.Join(a.Home, ".claude")}
	for d := cwd; ; d = filepath.Dir(d) {
		dirs = append(dirs, filepath.Join(d, ".claude"))
		if d == filepath.Dir(d) {
			break
		}
	}
	for _, d := range dirs {
		if fi, e := os.Lstat(d); e == nil {
			if !fi.IsDir() || !own(fi) || fi.Mode().Perm()&0022 != 0 {
				return fmt.Errorf("unsafe Claude settings directory: %s", d)
			}
		} else if !os.IsNotExist(e) {
			return e
		}
		for _, name := range []string{"settings.json", "settings.local.json"} {
			if e = inspectSettings(filepath.Join(d, name)); e != nil {
				return e
			}
		}
	}
	return nil
}

// Limit forwarded flags; arbitrary settings, plugins, auth, permission and routing options are not accepted.
func validateArgs(args []string) error {
	for i := 0; i < len(args); i++ {
		s := args[i]
		switch s {
		case "-p", "--print", "-c", "--continue", "--verbose":
		case "-r", "--resume":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				return errors.New("resume requires a session ID")
			}
			i++
		default:
			if strings.HasPrefix(s, "-") {
				return errors.New("unsupported Claude flag; alpha accepts -p, --print, --continue, --resume ID, --verbose only")
			}
		}
	}
	return nil
}
func safeClaude() (string, error) {
	p, e := exec.LookPath("claude")
	if e != nil {
		return "", errors.New("cannot find Claude Code executable in PATH")
	}
	p, e = filepath.Abs(p)
	if e != nil {
		return "", e
	}
	p, e = filepath.EvalSymlinks(p)
	if e != nil {
		return "", e
	}
	fi, e := os.Stat(p)
	if e != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0111 == 0 || fi.Mode().Perm()&0022 != 0 || (!own(fi) && fi.Sys().(*syscall.Stat_t).Uid != 0) {
		return "", errors.New("unsafe Claude executable")
	}
	if e = safeParents(p); e != nil {
		return "", e
	}
	return p, nil
}
func (a *App) run(args []string) error {
	var before, after []string
	split := false
	for _, s := range args {
		if s == "--" && !split {
			split = true
			continue
		}
		if split {
			after = append(after, s)
		} else {
			before = append(before, s)
		}
	}
	id, e := a.current()
	if e != nil {
		return e
	}
	if len(before) > 0 && !strings.HasPrefix(before[0], "-") {
		id = before[0]
		before = before[1:]
	}
	id, e = a.resolveProfile(id)
	if e != nil {
		return e
	}
	p, e := a.load(id)
	if e != nil {
		return e
	}
	positional := ""
	if len(before) > 0 && !strings.HasPrefix(before[0], "-") {
		positional = before[0]
		before = before[1:]
	}
	f := fs("run")
	m := f.String("model", p.Model, "")
	ephemeral := f.Bool("ephemeral", false, "")
	noUpdate := f.Bool("no-update-check", false, "")
	noLifecycle := f.Bool("no-model-check", false, "")
	contextMode := f.String("context", "", "")
	compactMode := f.String("compact", "", "")
	acceptExtended := f.Bool("accept-extended", false, "")
	if e = f.Parse(before); e != nil || f.NArg() != 0 {
		return errors.New("invalid run flags")
	}
	if positional != "" {
		duplicate := false
		f.Visit(func(v *flag.Flag) {
			if v.Name == "model" {
				duplicate = true
			}
		})
		if duplicate {
			return errors.New("choose positional model OR --model, not both")
		}
		*m = positional
	}
	*m = modelAlias(p, *m)
	if e = validateArgs(after); e != nil {
		return e
	}
	if e = a.checkSettings(); e != nil {
		return e
	}
	path, e := safeClaude()
	if e != nil {
		return e
	}
	originalExecutable, e := os.Stat(path)
	if e != nil {
		return e
	}
	if p.Auth == "native" {
		if *m != "" || *ephemeral {
			return errors.New("native mode does not accept model or key overrides in alpha")
		}
	} else {
		if !modelRE.MatchString(*m) {
			return errors.New("invalid model ID")
		}
		state, _, e := readState(filepath.Join(a.Home, ".claude.json"))
		if e != nil {
			return e
		}
		if string(state["hasCompletedOnboarding"]) != "true" {
			return errors.New("onboarding incomplete: close Claude and run mdlgo onboarding fix, or complete native onboarding")
		}
	}
	effective := selectModel(p, *m)
	if e := configureCatalog(&effective); e != nil {
		return e
	}
	// Refresh discovered evidence before deriving any execution budget.
	dynamicRequested := *contextMode == "discovered" || (*contextMode == "" && savedDiscoveredContext(effective))
	modelCheckEnabled := !*noLifecycle && os.Getenv("MDLGO_NO_MODEL_CHECK") != "1"
	if dynamicRequested && modelCheckEnabled {
		a.lifeRun(effective, false)
	}
	effective, e = applyContext(effective, *contextMode, *compactMode, *acceptExtended)
	if e != nil {
		return e
	}
	if e = validate(effective); e != nil {
		return e
	}
	if effective.ContextMode == "" && !*acceptExtended {
		for _, model := range append([]string{effective.Model}, roleModels(effective)...) {
			if q, ok := policyFor(effective, model); ok && q.EligibilityRequired && strings.HasSuffix(model, "[1m]") {
				return errors.New("extended context requires --accept-extended; use context set max --accept-extended to save explicit selection")
			}
		}
	}
	*m = effective.Model
	// Informational check runs before unlocking any provider credential.
	if !*noUpdate && os.Getenv("MDLGO_NO_UPDATE_CHECK") != "1" {
		if err := a.checkClaudeUpdate(path, false); err != nil {
			fmt.Fprintln(os.Stderr, "[update]", err, "(continuing launch)")
		}
	}
	if modelCheckEnabled && !dynamicRequested {
		a.lifeRun(effective, false)
	}
	printCapability(os.Stderr, effective, effective.Model)
	printContext(os.Stderr, effective)
	var key []byte
	if p.Auth != "native" {
		if *ephemeral {
			fmt.Fprintf(os.Stderr, "Ephemeral credential for %s (%s)\n", p.ID, p.Endpoint)
			if e = confirmTTY("Trust this endpoint for this session? Type yes: "); e != nil {
				return e
			}
			key, e = secretPrompt("API Key: ")
		} else {
			key, e = a.unlock(p)
		}
		if e != nil {
			return e
		}
		defer clear(key)
		if e := validateCredential(p, key); e != nil {
			return e
		}
	}
	// Repeat preflight after potentially long interactive credential entry.
	// This narrows, but cannot eliminate, races with external same-UID writers.
	if e = a.checkSettings(); e != nil {
		return e
	}
	finalPath, e := safeClaude()
	if e != nil {
		return e
	}
	finalExecutable, e := os.Stat(finalPath)
	if e != nil {
		return e
	}
	if finalPath != path || !os.SameFile(originalExecutable, finalExecutable) {
		return errors.New("claude executable changed during launch preparation; retry")
	}
	if dynamicRequested {
		if e = revalidateDynamicSession(effective, cachedModelRegistry(effective, time.Now())); e != nil {
			return e
		}
	}
	env := envFor(os.Environ(), effective, key, *m)
	for i, s := range env {
		if strings.HasPrefix(s, "HOME=") {
			env[i] = "HOME=" + a.Home
		}
	}
	fmt.Fprintf(os.Stderr, "Launching %s (%s), model: %s; optional traffic disabled. Provider credentials may be accessible to Claude subprocesses.\n", p.ID, p.Plan, effective.Model)
	a.close()
	return syscall.Exec(path, append([]string{path}, after...), env)
}
func (a App) doctor() error {
	fmt.Println("MDLGo", version)
	id, e := a.current()
	if e != nil {
		return e
	}
	p, e := a.load(id)
	if e != nil {
		return e
	}
	fmt.Printf("Current: %s (%s)\nEndpoint: %s\n", p.ID, p.Plan, p.Endpoint)
	if _, e = safeClaude(); e != nil {
		return e
	}
	fmt.Println("[OK] Claude executable validated")
	if e = a.checkSettings(); e != nil {
		return e
	}
	fmt.Println("[OK] inspected local settings; effective runtime policy not guaranteed")
	if p.Auth != "native" {
		var r Record
		if e = readJSON(a.keyPath(p.ID), &r); e != nil {
			if !os.IsNotExist(e) {
				return e
			}
			fmt.Println("[!] No saved credential; use --ephemeral or key set")
		} else {
			fmt.Println("[OK] encrypted credential record readable; binding verified on unlock")
		}
	}
	return a.onboard([]string{"status"})
}
func (a App) list() error {
	current, e := a.current()
	if e != nil {
		return e
	}
	fmt.Printf("%-22s %-16s %s\n", "PROFILE", "PLAN", "MODEL")
	fmt.Printf("%-22s %-16s %s\n", mark("official", current), "subscription", "native")
	entries, e := os.ReadDir(filepath.Join(a.Root, "profiles"))
	if e != nil {
		return e
	}
	for _, f := range entries {
		if !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		p, e := a.load(strings.TrimSuffix(f.Name(), ".json"))
		if e != nil {
			return e
		}
		fmt.Printf("%-22s %-16s %s\n", mark(p.ID, current), p.Plan, p.Model)
	}
	return nil
}
func mark(id, current string) string {
	if id == current {
		return id + " *"
	}
	return id
}
func help() {
	fmt.Print(`MDLGo — Security-first Claude Code provider switcher (alpha)
  mdlgo PROFILE [MODEL_OR_ALIAS]          launch directly (e.g. mdlgo ark flash)
  mdlgo pick                              numbered CLI profile/model/context selection
  mdlgo context show ID | preview|set ID MODE [--compact N|default] [--accept-extended]
  mdlgo add                               guided provider setup
  mdlgo alias list ID | set ID ALIAS MODEL | del ID ALIAS
  mdlgo completion bash|zsh               print shell completion script
  mdlgo models PRESET                         list scoped model capabilities
  mdlgo models catalog export|verify|install|history|rollback  offline signed metadata updates
  mdlgo models check|status|history [PROFILE]    model lifecycle observations
  mdlgo models sources [PRESET]            audit public sources without keys
  mdlgo models verify PROFILE [MODEL]           inspect local configuration and public evidence
  mdlgo providers [ID]                     list/show embedded presets
  mdlgo init                               initialize private directories
  mdlgo add PRESET [--id ID] [--model MODEL] [--endpoint HTTPS]
                 [--auth bearer|api-key] [--context N] [--compact N] [--effort LEVEL] [--ephemeral]
  mdlgo list | current | use ID | show ID
  mdlgo model set ID MODEL                 change default + all role mappings
  mdlgo model list|history ID | add|update ID MODEL [--context N] [--output N] | del ID MODEL | rollback ID VERSION
  mdlgo model map ID ROLE MODEL            set a specific role (opus/sonnet/haiku/fable/subagent)
  mdlgo key set ID | key rotate ID | key upgrade ID | key del ID
  mdlgo del ID                             delete profile and credential (remove also accepted)
  mdlgo onboarding status|fix|restore [--yes]
  mdlgo run [ID] [MODEL_OR_ALIAS | --model MODEL] [--context default|max|128k|256k|512k|1m|discovered] [--compact N|default] [--accept-extended] [--ephemeral] [--no-update-check] [--no-model-check] [-- CLAUDE_ARGS]
  mdlgo update-check                       check Claude Code release manually
  mdlgo doctor | version
Short add names (saved under the short name): glm, minimax, kimi, mimo, ark.
Alpha: some model IDs or endpoints require explicit input. No automatic installation, proxy,
telemetry, arbitrary settings injection, bulk tests or remote registry.
`)
}
func dispatch(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		help()
		return nil
	}
	if args[0] == "version" || args[0] == "--version" {
		fmt.Println(version)
		return nil
	}
	if args[0] == "completion" {
		return printCompletion(args[1:])
	}
	if args[0] == "_complete" {
		return completeCLI(args[1:])
	}
	if len(args) >= 2 && args[0] == "models" && args[1] == "sources" {
		return auditSources(args[2:])
	}
	if len(args) >= 2 && args[0] == "models" && args[1] == "catalog" && len(args) >= 3 && (args[2] == "export" || args[2] == "verify") {
		return catalogCommand(App{}, args[2:])
	}
	if args[0] == "models" && (len(args) < 2 || (args[1] != "check" && args[1] != "status" && args[1] != "history" && args[1] != "verify" && args[1] != "catalog")) {
		if len(args) != 2 {
			return errors.New("usage: mdlgo models PRESET")
		}
		id := args[1]
		if alias := map[string]string{"ark": "ark-coding", "glm": "glm-cn", "minimax": "minimax-cn", "kimi": "kimi-code", "mimo": "mimo-api"}[id]; alias != "" {
			id = alias
		}
		p, ok := preset(id)
		if !ok {
			return errors.New("unknown preset")
		}
		printCatalog(p)
		return nil
	}
	if args[0] == "providers" {
		if len(args) == 2 {
			p, ok := preset(args[1])
			if !ok {
				return errors.New("unknown preset")
			}
			b, _ := json.MarshalIndent(profileDisplay(p), "", "  ")
			fmt.Println(string(b))
			return nil
		}
		if len(args) != 1 {
			return errors.New("unexpected arguments")
		}
		fmt.Printf("%-22s %-16s %s\n", "PRESET", "PLAN", "MODEL (blank = explicit required)")
		for _, p := range registry() {
			fmt.Printf("%-22s %-16s %s\n", p.ID, p.Plan, p.Model)
		}
		return nil
	}
	if os.Getuid() == 0 || os.Geteuid() == 0 {
		return errors.New("refusing to run as root; use an unprivileged account")
	}
	syscall.Umask(0077)
	a, e := newApp()
	if e != nil {
		return e
	}
	defer a.close()
	rest := args[1:]
	one := func() (string, error) {
		if len(rest) != 1 {
			return "", errors.New("expected one profile ID")
		}
		return a.resolveProfile(rest[0])
	}
	switch args[0] {
	case "models":
		if len(rest) > 0 && rest[0] == "catalog" {
			return catalogCommand(a, rest[1:])
		}
		if len(rest) > 0 && rest[0] == "verify" {
			return a.verifyModel(rest[1:])
		}
		return a.lifecycle(rest)
	case "init":
		if len(rest) != 0 {
			return errors.New("unexpected arguments")
		}
		fmt.Println("Private MDLGo directories ready; use mdlgo add to create encrypted credentials")
		return nil
	case "add":
		return a.add(rest)
	case "alias":
		return a.aliasCommand(rest)
	case "context":
		return a.contextCommand(rest)
	case "list":
		return a.list()
	case "current":
		v, e := a.current()
		if e == nil {
			fmt.Println(v)
		}
		return e
	case "use":
		id, e := one()
		if e != nil {
			return e
		}
		if _, e = a.load(id); e != nil {
			return e
		}
		return writeJSON(filepath.Join(a.Root, "config.json"), Config{id})
	case "show":
		id, e := one()
		if e != nil {
			return e
		}
		p, e := a.load(id)
		if e != nil {
			return e
		}
		b, _ := json.MarshalIndent(profileDisplay(p), "", "  ")
		fmt.Println(string(b))
		return nil
	case "model":
		if len(rest) > 0 && rest[0] != "set" && rest[0] != "map" {
			return a.customModelCommand(rest)
		}
		if len(rest) == 4 && rest[0] == "map" {
			id, e := a.resolveProfile(rest[1])
			if e != nil {
				return e
			}
			p, e := a.load(id)
			if e != nil {
				return e
			}
			if p.Auth == "native" {
				return errors.New("native profile is immutable")
			}
			if p.Roles == nil {
				p.Roles = map[string]string{}
			}
			p.Roles[rest[2]] = modelAlias(p, rest[3])
			role := p
			role.Model = p.Roles[rest[2]]
			role.ContextMode = ""
			role.Context = 0
			role.Compact = 0
			if e = configureCatalog(&role); e != nil {
				return e
			}
			if e = validate(p); e != nil {
				return e
			}
			return writeJSON(a.profilePath(p.ID), p)
		}
		if len(rest) != 3 || rest[0] != "set" {
			return errors.New("usage: mdlgo model set ID MODEL | mdlgo model map ID ROLE MODEL")
		}
		id, e := a.resolveProfile(rest[1])
		if e != nil {
			return e
		}
		p, e := a.load(id)
		if e != nil {
			return e
		}
		if p.Auth == "native" {
			return errors.New("native profile is immutable")
		}
		selected := modelAlias(p, rest[2])
		if selected != p.Model {
			p.Model = selected
			p.Roles = nil
			p.Context = 0
			p.ContextMode = ""
			p.Compact = 0
			p.Effort = ""
		}
		if e = configureCatalog(&p); e != nil {
			return e
		}
		if e = validate(p); e != nil {
			return e
		}
		return writeJSON(a.profilePath(p.ID), p)
	case "key":
		if len(rest) != 2 {
			return errors.New("usage: mdlgo key set|rotate|del|upgrade ID")
		}
		id, e := a.resolveProfile(rest[1])
		if e != nil {
			return e
		}
		p, e := a.load(id)
		if e != nil {
			return e
		}
		if p.Auth == "native" {
			return errors.New("native credentials managed by Claude")
		}
		switch rest[0] {
		case "set":
			if _, e = os.Lstat(a.keyPath(p.ID)); !os.IsNotExist(e) {
				return errors.New("credential exists: use key rotate")
			}
			if e = confirmTTY("Save credential for " + p.Endpoint + "? Type yes: "); e != nil {
				return e
			}
			return a.setKey(p, false)
		case "upgrade":
			return a.upgradeKey(p)
		case "rotate":
			if e = confirmTTY("Replace credential for " + p.Endpoint + "? Type yes: "); e != nil {
				return e
			}
			return a.setKey(p, true)
		case "del", "remove":
			if e = confirmTTY("Remove saved credential (does not revoke upstream)? Type yes: "); e != nil {
				return e
			}
			return os.Remove(a.keyPath(p.ID))
		}
		return errors.New("unknown key operation")
	case "del", "remove":
		id, e := one()
		if e != nil {
			return e
		}
		p, e := a.load(id)
		if e != nil {
			return e
		}
		if p.Auth == "native" {
			return errors.New("cannot remove official profile")
		}
		if e = confirmTTY("Delete profile and encrypted credential? Type yes: "); e != nil {
			return e
		}
		current, e := a.current()
		if e != nil {
			return e
		}
		if current == id {
			if e = writeJSON(filepath.Join(a.Root, "config.json"), Config{"official"}); e != nil {
				return e
			}
		}
		if e = os.Remove(a.keyPath(id)); e != nil && !os.IsNotExist(e) {
			return e
		}
		return os.Remove(a.profilePath(id))
	case "onboarding":
		return a.onboard(rest)
	case "run":
		return a.run(rest)
	case "pick":
		if len(rest) != 0 {
			return errors.New("usage: mdlgo pick")
		}
		return a.pick()
	case "update-check":
		if len(rest) != 0 {
			return errors.New("usage: mdlgo update-check")
		}
		if e = a.checkSettings(); e != nil {
			return e
		}
		path, e := safeClaude()
		if e != nil {
			return e
		}
		return a.checkClaudeUpdate(path, true)
	case "doctor":
		return a.doctor()
	}
	if validID(args[0]) == nil {
		return a.run(args)
	}
	return errors.New("unknown command; see mdlgo --help")
}
func main() {
	if e := dispatch(os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, "mdlgo:", e)
		os.Exit(1)
	}
}
