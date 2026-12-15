package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Tests that touch dispatch's real UID, lock, ancestor and process checks are
// opt-in on disposable, non-root CI runners, never a user's workstation.
func isolatedCLIHome(t *testing.T) App {
	t.Helper()
	if os.Getenv("MDLGO_CI_ISOLATED") != "1" || os.Getuid() == 0 {
		t.Skip("requires disposable non-root CI")
	}
	h, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	h, err = filepath.EvalSymlinks(h)
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(h, "mdlgo-wpb-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	t.Setenv("HOME", root)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("MDLGO_NO_UPDATE_CHECK", "1")
	t.Setenv("MDLGO_NO_MODEL_CHECK", "1")
	t.Chdir(root)
	mask := syscall.Umask(0077)
	t.Cleanup(func() { syscall.Umask(mask) })
	a, err := resolveAppPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestCIPrivateDirectoriesLockAndCompletion(t *testing.T) {
	a := isolatedCLIHome(t)
	if _, err := completionApp(); err == nil {
		t.Fatal("uninitialized completion accepted")
	}
	if err := dispatch([]string{"_complete", "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a.Root); !os.IsNotExist(err) {
		t.Fatal("completion created state")
	}
	locked, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	defer locked.close()
	if another, err := newApp(); err == nil {
		another.close()
		t.Fatal("duplicate lock accepted")
	}
	locked.close()
	if err := os.Chmod(filepath.Join(a.Root, "lock"), 0644); err != nil {
		t.Fatal(err)
	}
	if another, err := newApp(); err == nil {
		another.close()
		t.Fatal("non-private lock accepted")
	}
	if err := os.Chmod(filepath.Join(a.Root, "lock"), 0600); err != nil {
		t.Fatal(err)
	}
	again, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	again.close()
	for _, d := range []string{a.Root, filepath.Join(a.Root, "profiles"), a.Vault} {
		if fi, err := os.Stat(d); err != nil || fi.Mode().Perm() != 0700 {
			t.Fatal("directory is not private", d, err)
		}
	}
	if _, err := completionApp(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(a.Home, "unsafe")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0777); err != nil {
		t.Fatal(err)
	}
	if privateDir(filepath.Join(path, "child")) == nil || safeParents(filepath.Join(path, "child")) == nil {
		t.Fatal("unsafe ancestor accepted")
	}
	link := filepath.Join(a.Home, "linked")
	if err := os.Symlink(a.Root, link); err != nil {
		t.Fatal(err)
	}
	if privateDir(link) == nil || safeParents(filepath.Join(link, "child")) == nil {
		t.Fatal("symlink directory accepted")
	}
	if err := os.Chmod(filepath.Join(a.Root, "profiles"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := completionApp(); err == nil {
		t.Fatal("unsafe completion directory accepted")
	}
}

func TestCIDispatchProfileLifecycle(t *testing.T) {
	a := isolatedCLIHome(t)
	ok := func(args ...string) {
		t.Helper()
		if err := dispatch(args); err != nil {
			t.Fatal(args, err)
		}
	}
	reject := func(args ...string) {
		t.Helper()
		if err := dispatch(args); err == nil {
			t.Fatal("unexpected success", args)
		}
	}
	ok("help")
	ok("version")
	ok("providers")
	ok("providers", "ark-coding")
	ok("models", "ark")
	ok("models", "custom")
	ok("completion", "bash")
	ok("completion", "zsh")
	ok("models", "catalog", "export")
	reject("completion", "unknown")
	reject("completion")
	reject("providers", "unknown-preset")
	reject("providers", "ark", "extra")
	reject("models", "unknown-preset")
	reject("models")
	reject("models", "sources", "unknown-preset")
	reject("models", "sources", "a", "b")
	if _, err := os.Stat(a.Root); !os.IsNotExist(err) {
		t.Fatal("read-only commands created state")
	}
	ok("init")
	reject("init", "extra")
	p := sample()
	if err := writeJSON(a.profilePath(p.ID), p); err != nil {
		t.Fatal(err)
	}
	ok("current")
	ok("list")
	ok("use", p.ID)
	ok("show", p.ID)
	if got, err := a.current(); err != nil || got != p.ID {
		t.Fatal(got, err)
	}
	record, err := seal(p, []byte("synthetic passphrase"), []byte("synthetic credential"))
	if err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(a.keyPath(p.ID), record); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(a.keyPath(p.ID))
	if err != nil {
		t.Fatal(err)
	}
	ok("model", "map", p.ID, "haiku", "role-model")
	q, err := a.load(p.ID)
	if err != nil || q.Roles["haiku"] != "role-model" {
		t.Fatal(q, err)
	}
	ok("model", "set", p.ID, "replacement")
	q, err = a.load(p.ID)
	if err != nil || q.Model != "replacement" || len(q.Roles) != 0 || !bytes.Equal(bindingVersion(p, 2), bindingVersion(q, 2)) {
		t.Fatal("model mutation escaped its scope", err)
	}
	ok("alias", "list", p.ID)
	ok("alias", "set", p.ID, "daily", "replacement")
	ok("alias", "del", p.ID, "daily")
	ok("model", "list", p.ID)
	ok("models", "catalog", "history")
	ok("onboarding", "status")
	ok("key", "upgrade", p.ID)
	for _, args := range [][]string{
		{"use"}, {"show", "missing"}, {"model", "map", p.ID, "invalid", "other"},
		{"model", "set", "official", "other"}, {"model", "map", "official", "haiku", "other"},
		{"model", "set", p.ID}, {"key"}, {"key", "unknown", p.ID},
		{"key", "set", "official"}, {"key", "set", p.ID}, {"del", "official"},
		{"pick", "extra"}, {"update-check", "extra"}, {"onboarding", "unknown"},
		{"add", "official"}, {"add", "unknown-preset"}, {"add", "ark", "--bad"},
		{"add", "ark", "extra"}, {"add", "ark", "--endpoint", "https://example.invalid"},
		{"add", "ark", "--auth", "api-key"}, {"add", "ark", "--id", "official"},
		{"add", "custom", "--id", p.ID, "--endpoint", "https://example.com/api", "--model", "replacement", "--auth", "bearer"},
		{"run", p.ID, "--invalid"}, {"run", p.ID, "replacement", "--model", "other"},
		{"run", p.ID, "--", "--settings=bad"}, {"run", "missing"}, {"invalid command"},
	} {
		reject(args...)
	}
	if got, err := os.ReadFile(a.keyPath(p.ID)); err != nil || !bytes.Equal(got, before) {
		t.Fatal("non-credential operations modified vault")
	}
	ok("use", "official")
	if got, err := a.current(); err != nil || got != "official" {
		t.Fatal(got, err)
	}
}

func TestCILaunchPreflightAndOnboardingIsolation(t *testing.T) {
	a := isolatedCLIHome(t)
	if err := dispatch([]string{"init"}); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(a.Home, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	fake := filepath.Join(bin, "claude")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nexit 99\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if path, err := safeClaude(); err != nil || path != fake {
		t.Fatal(path, err)
	}
	if err := os.Chmod(fake, 0777); err != nil {
		t.Fatal(err)
	}
	if _, err := safeClaude(); err == nil {
		t.Fatal("writable executable accepted")
	}
	if err := os.Chmod(fake, 0700); err != nil {
		t.Fatal(err)
	}
	p := sample()
	if err := writeJSON(a.profilePath(p.ID), p); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(a.Home, ".claude.json")
	if err := writeAtomic(state, []byte("{\"hasCompletedOnboarding\":false,\"projects\":{\"synthetic\":{\"hasTrustDialogAccepted\":false}}}")); err != nil {
		t.Fatal(err)
	}
	if err := a.run([]string{p.ID}); err == nil || !strings.Contains(err.Error(), "onboarding incomplete") {
		t.Fatal("launch did not stop before credential access", err)
	}
	if err := a.run([]string{"official", "--model", "other"}); err == nil || !strings.Contains(err.Error(), "native mode") {
		t.Fatal("native override not rejected", err)
	}
	d := filepath.Join(a.Home, ".claude")
	if err := os.Mkdir(d, 0700); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(d, "settings.json")
	if err := writeAtomic(settings, []byte("{\"model\":\"other\"}")); err != nil {
		t.Fatal(err)
	}
	if err := a.run([]string{p.ID}); err == nil || !strings.Contains(err.Error(), "conflict") {
		t.Fatal("settings conflict not rejected", err)
	}
	if err := os.Remove(settings); err != nil {
		t.Fatal(err)
	}
	if err := a.onboard([]string{"fix", "--yes"}); err != nil {
		t.Fatal(err)
	}
	m, _, err := readState(state)
	if err != nil || string(m["hasCompletedOnboarding"]) != "true" || !strings.Contains(string(m["projects"]), "false") {
		t.Fatal("onboarding mutated workspace trust", err)
	}
	if err := a.run([]string{p.ID, "--model", "bad model"}); err == nil || !strings.Contains(err.Error(), "invalid model") {
		t.Fatal("invalid model not rejected", err)
	}
	if err := a.run([]string{p.ID}); !os.IsNotExist(err) {
		t.Fatal("missing vault did not stop before handoff", err)
	}
	if err := a.doctor(); err != nil {
		t.Fatal(err)
	}
	if err := a.onboard([]string{"fix", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if err := a.onboard([]string{"restore", "--yes"}); err != nil {
		t.Fatal(err)
	}
	m, _, err = readState(state)
	if err != nil || string(m["hasCompletedOnboarding"]) != "false" || !strings.Contains(string(m["projects"]), "false") {
		t.Fatal("restore lost original state", err)
	}
	if err := a.onboard([]string{"restore", "--yes"}); err == nil {
		t.Fatal("restore without journal accepted")
	}
	if err := writeAtomic(state, []byte("{\"hasCompletedOnboarding\":\"false\"}")); err != nil {
		t.Fatal(err)
	}
	if err := a.onboard([]string{"status"}); err == nil {
		t.Fatal("invalid state field accepted")
	}
}

func TestModelVerificationAndLifecycleCache(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	a := App{Root: t.TempDir()}
	if err := os.Mkdir(filepath.Join(a.Root, "profiles"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := a.lifecycle([]string{"status"}); err != nil {
		t.Fatal(err)
	}
	p := mustPreset(t, "ark-coding")
	p.Model = "deepseek-v4.1-flash"
	p.Context, p.Compact, p.ContextMode = 0, 0, ""
	p.Roles = nil
	if err := writeJSON(a.profilePath(p.ID), p); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	sources := lifeSources(p)
	if len(sources) == 0 {
		t.Fatal("expected sources")
	}
	for _, s := range sources {
		v := lifeState{Checked: now.Unix(), Success: now.Unix(), Models: map[string]lifeModel{
			p.Model: {ID: p.Model, ContextK: 1024, OutputK: 128},
		}, Events: []lifeEvent{{At: now.Unix(), Kind: "newly-observed", Model: p.Model}}}
		if err := writeJSON(filepath.Join(a.Root, "lifecycle-"+s.ID+".json"), v); err != nil {
			t.Fatal(err)
		}
	}
	before, err := os.ReadFile(a.profilePath(p.ID))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.verifyModel([]string{p.ID}); err != nil {
		t.Fatal(err)
	}
	if err := a.verifyModel([]string{p.ID, "flash"}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{nil, {"missing"}, {"official"}, {p.ID, "--flag"}, {p.ID, "kimi-k3"}} {
		if err := a.verifyModel(args); err == nil {
			t.Fatal("unsafe verification accepted", args)
		}
	}
	for _, args := range [][]string{{"status"}, {"history", p.ID}, {"status", p.ID}} {
		if err := a.lifecycle(args); err != nil {
			t.Fatal(args, err)
		}
	}
	// All sources have a fresh local cache. Never initiate a network request.
	a.lifeRun(p, false)
	s := sources[0]
	v := lifeState{Checked: now.Unix(), Success: now.Unix(), Models: map[string]lifeModel{
		p.Model: {ID: p.Model, Status: "retired", Retirement: now.Add(-time.Hour).Unix()},
	}}
	if err := writeJSON(filepath.Join(a.Root, "lifecycle-"+s.ID+".json"), v); err != nil {
		t.Fatal(err)
	}
	if err := a.verifyModel([]string{p.ID}); err == nil {
		t.Fatal("retired model warning did not block verification")
	}
	if got, err := os.ReadFile(a.profilePath(p.ID)); err != nil || !bytes.Equal(got, before) {
		t.Fatal("read-only inspection modified profile")
	}
}

func TestCompletionCommandMatrix(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p := mustPreset(t, "ark-coding")
	p.Aliases = map[string]string{"daily": "glm-5.4"}
	profiles := map[string]Profile{"ark": p, "official": mustPreset(t, "official")}
	cases := []struct {
		words []string
		want  []string
	}{
		{[]string{"completion", ""}, []string{"bash", "zsh"}},
		{[]string{"onboarding", ""}, []string{"fix", "restore", "status"}},
		{[]string{"onboarding", "fix", ""}, []string{"--yes"}},
		{[]string{"key", ""}, []string{"del", "rotate", "set", "upgrade"}},
		{[]string{"key", "set", ""}, []string{"ark", "official"}},
		{[]string{"model", "map", "ark", ""}, []string{"fable", "haiku", "opus", "sonnet", "subagent"}},
		{[]string{"model", "add", "ark", "other", "--"}, []string{"--context", "--output"}},
		{[]string{"models", "catalog", ""}, []string{"export", "history", "install", "rollback", "verify"}},
		{[]string{"context", "preview", "ark", "max", "--"}, []string{"--accept-extended", "--compact"}},
		{[]string{"show", ""}, []string{"ark", "official"}},
		{[]string{"add", "ark", "--e"}, []string{"--effort", "--endpoint", "--ephemeral"}},
		{[]string{"alias", "del", "ark", ""}, []string{"daily"}},
	}
	for _, tc := range cases {
		if got := completeWords(tc.words, profiles); !reflect.DeepEqual(got, tc.want) {
			t.Fatal(tc.words, got, tc.want)
		}
	}
}
