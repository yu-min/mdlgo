package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type sourceAuditResult struct {
	count int
	err   error
	first error
}

// Only an explicit audit may retry once, at the identical compiled URL.
// Preserve the first failure; never turn an unparsed response into success.
func auditOneSource(c *http.Client, s lifeSource, fetch func(*http.Client, lifeSource) ([]byte, error)) sourceAuditResult {
	check := func() (int, error) {
		b, err := fetch(c, s)
		if err != nil {
			return 0, err
		}
		m, _, err := parseLife(s, b)
		return len(m), err
	}
	n, err := check()
	if err == nil {
		return sourceAuditResult{count: n}
	}
	// Retry transient timeouts or a document that arrived without its expected
	// table. Do not retry certificate failures, redirect or HTTP status errors.
	msg := err.Error()
	if !strings.Contains(msg, "timeout") && !strings.Contains(msg, "expected model table missing or changed") && !strings.Contains(msg, "expected Anthropic model status table missing or changed") {
		return sourceAuditResult{err: err}
	}
	n, second := check()
	return sourceAuditResult{count: n, err: second, first: err}
}

// Explicit, read-only audit of compiled public sources; never uses profile secrets or cache.
func auditSources(args []string) error {
	if len(args) > 1 {
		return errors.New("usage: mdlgo models sources [PRESET]")
	}
	reg := lifecycleRegistry()
	sources := map[string]lifeSource{}
	if len(args) == 1 {
		if args[0] == "ark" {
			args[0] = "ark-coding"
		}
		if len(reg[args[0]]) == 0 {
			return errors.New("no compiled source for preset")
		}
		for _, s := range reg[args[0]] {
			sources[s.ID] = s
		}
	} else {
		for _, ss := range reg {
			for _, s := range ss {
				sources[s.ID] = s
			}
		}
	}
	ids := make([]string, 0, len(sources))
	for id := range sources {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	// Explicit audit only: longer bounded deadline, same transport/size policy.
	c := updateClient()
	c.Timeout = 8 * time.Second
	defer c.CloseIdleConnections()
	results := make([]sourceAuditResult, len(ids))
	sem := make(chan struct{}, 4)
	hostSlots := map[string]chan struct{}{}
	for _, id := range ids {
		u, err := url.Parse(sources[id].URL)
		if err != nil || u.Hostname() == "" {
			return errors.New("invalid compiled source URL")
		}
		if hostSlots[u.Hostname()] == nil {
			hostSlots[u.Hostname()] = make(chan struct{}, 1)
		}
	}
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			u, _ := url.Parse(sources[id].URL)
			slot := hostSlots[u.Hostname()]
			slot <- struct{}{}
			defer func() { <-slot }()
			sem <- struct{}{}
			defer func() { <-sem }()
			attempt := 0
			results[i] = auditOneSource(c, sources[id], func(client *http.Client, source lifeSource) ([]byte, error) {
				if attempt > 0 {
					time.Sleep(2 * time.Second)
				}
				attempt++
				return lifeFetch(client, source)
			})
		}(i, id)
	}
	wg.Wait()
	failed := 0
	for i, id := range ids {
		s := sources[id]
		r := results[i]
		if r.first != nil {
			fmt.Printf("RETRY %s (%s): first attempt: %v; %s\n", id, s.Kind, r.first, s.URL)
		}
		if r.err != nil {
			failed++
			fmt.Printf("FAIL %s (%s): %v; %s\n", id, s.Kind, r.err, s.URL)
		} else {
			fmt.Printf("PASS %s (%s): %d model rows; %s\n", id, s.Kind, r.count, s.URL)
		}
	}
	fmt.Printf("Public source audit: %d/%d passed; no credentials, inference, or registry changes.\n", len(ids)-failed, len(ids))
	if failed > 0 {
		return errors.New("public source audit incomplete")
	}
	return nil
}

func (a App) verifyModel(args []string) error {
	if len(args) < 1 || len(args) > 2 {
		return errors.New("usage: mdlgo models verify PROFILE [MODEL]")
	}
	id, e := a.resolveProfile(args[0])
	if e != nil {
		return e
	}
	p, e := a.load(id)
	if e != nil {
		return e
	}
	model := ""
	for _, s := range args[1:] {
		if !strings.HasPrefix(s, "-") && model == "" {
			model = s
		} else {
			return errors.New("invalid verification arguments")
		}
	}
	if p.Auth == "native" {
		return errors.New("native account: no fixed model configuration to inspect")
	}
	if model != "" {
		selected := modelAlias(p, model)
		if selected != p.Model {
			p.Model = selected
			p.Roles = nil
			p.Context = 0
			p.ContextMode = ""
			p.Compact = 0
			p.Effort = ""
		}
	}
	if e = configureCatalog(&p); e != nil {
		return e
	}
	if e = validate(p); e != nil {
		return e
	}
	if e = rejectRemovedModels(p); e != nil {
		return e
	}
	printContext(os.Stdout, p)
	fmt.Printf("Profile: %s (%s); model: %s\n", p.ID, p.Plan, p.Model)
	fmt.Println("Public catalog evidence only; account access and runtime compatibility are not checked.")
	roles := []string{"main", "opus", "sonnet", "haiku", "fable", "subagent"}
	now := time.Now()
	blocked := false
	for _, role := range roles {
		m := p.Roles[role]
		if m == "" || role == "main" {
			m = p.Model
		}
		base := strings.TrimSuffix(m, "[1m]")
		found := false
		fmt.Printf("%s: %s\n", role, m)
		for _, entry := range displayCatalog()[presetIdentity(p)].Models {
			if entry.ID == base {
				found = true
				c, i, o := capLabels(entry)
				fmt.Printf("  catalog: context=%s max-input=%s output=%s modalities=%s; status=%s; evidence=%s\n", c, i, o, entry.Modalities, entry.Status, entry.Evidence)
				if entry.Eligibility != "" {
					fmt.Println("  Eligibility:", entry.Eligibility)
				}
				if original, ok := capability(p, m); ok && m != base && original.ContextK > 0 && original.ContextK < 1024 {
					blocked = true
					fmt.Println("  incompatible declared 1M context")
				}
			}
		}
		for _, s := range lifeSources(p) {
			v, err := a.lifeRead(s)
			if err != nil {
				fmt.Printf("  %s: invalid local cache\n", s.ID)
				continue
			}
			if v.Success <= 0 || v.Success > now.Unix() {
				fmt.Printf("  %s: no valid observation timestamp\n", s.ID)
				continue
			}
			if item, ok := v.Models[base]; ok && item.ID == base {
				found = true
				fmt.Printf("  %s: observed %s; status=%s context=%dK output=%dK eligibility=%s\n", s.ID, time.Unix(v.Success, 0).UTC().Format(time.RFC3339), item.Status, item.ContextK, item.OutputK, item.Eligibility)
				if v.Missing[base] != 0 || v.Failed || now.Sub(time.Unix(v.Success, 0)) > lifeTTL {
					fmt.Println("  warning: absent, stale or failed source; verify provider")
				}
				if item.Status == "retired" || (item.Retirement > 0 && item.Retirement <= now.Unix()) {
					blocked = true
					fmt.Println("  warning: retirement reported or date reached")
				}
				if m != base && item.ContextK > 0 && item.ContextK < 1024 && !v.Failed && v.Missing[base] == 0 && now.Sub(time.Unix(v.Success, 0)) < lifeTTL {
					blocked = true
					fmt.Println("  incompatible declared 1M context")
				}
			}
		}
		if !found {
			fmt.Println("  no public catalog evidence; unknown")
		}
	}
	if blocked {
		return errors.New("model compatibility warning: review model mappings")
	}
	fmt.Println("No inference performed. This is configuration and public catalog evidence only.")
	return nil
}
