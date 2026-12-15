package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Public distribution metadata only. No credentials, npm configuration, or
// installed version are sent. Package-manager releases can lag these tags.
const npmClaude = "https://registry.npmjs.org/@anthropic-ai%2fclaude-code/"
const updateTTL = 6 * time.Hour
const retryTTL = 15 * time.Minute

var releaseRE = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)
var installedRE = regexp.MustCompile(`^([0-9]+\.[0-9]+\.[0-9]+)(?: \(Claude Code\))?$`)

type updateCache struct {
	CheckedAt int64  `json:"checked_at"`
	Version   string `json:"version"`
}

func compareRelease(a, b string) (int, error) {
	if !releaseRE.MatchString(a) || !releaseRE.MatchString(b) {
		return 0, errors.New("unrecognized release version")
	}
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range x {
		l, _ := strconv.Atoi(x[i])
		r, _ := strconv.Atoi(y[i])
		if l < r {
			return -1, nil
		}
		if l > r {
			return 1, nil
		}
	}
	return 0, nil
}
func updateChannel() (string, error) {
	s := os.Getenv("MDLGO_UPDATE_CHANNEL")
	if s == "" {
		s = "latest"
	}
	if s != "latest" && s != "stable" {
		return "", errors.New("MDLGO_UPDATE_CHANNEL must be latest or stable")
	}
	return s, nil
}
func updateClient() *http.Client {
	return &http.Client{Timeout: 2 * time.Second, Transport: publicTransport{base: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func fetchRelease(c *http.Client, endpoint string) (string, error) {
	req, e := http.NewRequest(http.MethodGet, endpoint, nil)
	if e != nil {
		return "", errors.New("invalid update endpoint")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "mdlgo-release-check")
	res, e := c.Do(req)
	if e != nil {
		return "", errors.New("release metadata unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("release metadata HTTP %d", res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 262145))
	if e != nil || len(b) > 262144 {
		return "", errors.New("invalid release metadata size")
	}
	var m struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if json.Unmarshal(b, &m) != nil || m.Name != "@anthropic-ai/claude-code" || !releaseRE.MatchString(m.Version) {
		return "", errors.New("invalid release metadata")
	}
	return m.Version, nil
}
func cachedRelease(path string, now time.Time, force bool, fetch func() (string, error)) (string, error) {
	var c updateCache
	if e := readJSON(path, &c); e == nil && !force {
		age := now.Sub(time.Unix(c.CheckedAt, 0))
		if age >= 0 {
			if c.Version == "" && age < retryTTL {
				return "", nil
			} // suppress repeated failures
			if releaseRE.MatchString(c.Version) && age < updateTTL {
				return c.Version, nil
			}
		}
	}
	v, e := fetch()
	if e != nil || !releaseRE.MatchString(v) {
		v = ""
		if e == nil {
			e = errors.New("invalid release version")
		}
	}
	// Cache failure only for backoff; never report stale version as current.
	if w := writeJSON(path, updateCache{now.Unix(), v}); w != nil && e == nil {
		return v, errors.New("cannot save update cache")
	}
	return v, e
}

// Bound output and time even if a broken wrapper fails to exit. No API key is
// loaded and the inherited environment is reduced to the native allowlist.
type boundedVersion struct{ bytes.Buffer }

func (b *boundedVersion) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 4096 {
		return 0, errors.New("oversized version output")
	}
	return b.Buffer.Write(p)
}
func installedRelease(path, home string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	cmd.Dir = home
	cmd.Env = envFor(os.Environ(), Profile{Auth: "native"}, nil, "")
	for i, s := range cmd.Env {
		if strings.HasPrefix(s, "HOME=") {
			cmd.Env[i] = "HOME=" + home
		}
	}
	cmd.Env = append(cmd.Env, "DISABLE_AUTOUPDATER=1")
	cmd.WaitDelay = 100 * time.Millisecond
	var out boundedVersion
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	if cmd.Run() != nil {
		return "", errors.New("cannot read Claude Code version")
	}
	match := installedRE.FindStringSubmatch(strings.TrimSpace(out.String()))
	if match == nil || !releaseRE.MatchString(match[1]) {
		return "", errors.New("unrecognized Claude Code version output")
	}
	return match[1], nil
}
func (a App) checkClaudeUpdate(path string, force bool) error {
	channel, e := updateChannel()
	if e != nil {
		return e
	}
	c := updateClient()
	defer c.CloseIdleConnections()
	v, e := cachedRelease(filepath.Join(a.Root, "claude-update-"+channel+".json"), time.Now(), force, func() (string, error) { return fetchRelease(c, npmClaude+channel) })
	if e != nil {
		return e
	}
	if v == "" {
		return nil
	}
	installed, e := installedRelease(path, a.Home)
	if e != nil {
		return e
	}
	cmp, e := compareRelease(installed, v)
	if e != nil {
		return e
	}
	if cmp < 0 {
		fmt.Fprintf(os.Stderr, "[update] Claude Code %s -> %s (%s npm release). Update manually using your original installation method. Native: claude update; other methods: see https://code.claude.com/docs/en/setup#update-claude-code\n", installed, v, channel)
	} else if force {
		fmt.Fprintf(os.Stderr, "[update] Installed %s; %s npm release %s. No newer version in this channel.\n", installed, channel, v)
	}
	return nil
}
