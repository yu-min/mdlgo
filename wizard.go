package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

func wizardLine(r *bufio.Reader, w io.Writer, prompt string) (string, error) {
	fmt.Fprint(w, prompt)
	b, e := r.ReadSlice('\n')
	if e != nil {
		return "", errors.New("selection cancelled or input too long")
	}
	s := strings.TrimSpace(string(b))
	if s == "/cancel" {
		return "", errors.New("selection cancelled")
	}
	return s, nil
}

// Build the same validated add arguments used by the non-interactive selection path.
// No credential is requested until the exact endpoint and plan are confirmed by add.
func wizardArgs(r *bufio.Reader, w io.Writer) ([]string, error) {
	var entries []Profile
	for _, p := range registry() {
		if p.Auth != "native" {
			entries = append(entries, p)
		}
	}
	fmt.Fprintln(w, "Choose provider / region / billing plan (0/q cancel):")
	for i, p := range entries {
		fmt.Fprintf(w, " %2d. %-20s %-18s %s\n", i+1, p.ID, p.Plan, p.Provider)
	}
	n, e := menuChoice(r, w, "Provider preset: ", len(entries))
	if e != nil {
		return nil, e
	}
	p := entries[n-1]
	fmt.Fprintf(w, "Selected: %s (%s)\nEndpoint: %s\nAuth: %s\n", p.Provider, p.Plan, p.Endpoint, p.Auth)
	id, e := wizardLine(r, w, "Profile ID ["+p.ID+"]: ")
	if e != nil {
		return nil, e
	}
	if id == "" {
		id = p.ID
	}
	if validID(id) != nil || reservedProfile(id) {
		return nil, errors.New("invalid or reserved profile ID")
	}
	args := []string{p.ID, "--id", id}
	if p.Endpoint == "" {
		ep, e := wizardLine(r, w, "HTTPS endpoint: ")
		if e != nil {
			return nil, e
		}
		if e = endpoint(ep); e != nil {
			return nil, e
		}
		args = append(args, "--endpoint", ep)
		p.Endpoint = ep
	}
	if p.ID == "custom" {
		auth, e := wizardLine(r, w, "Authentication [bearer/api-key]: ")
		if e != nil {
			return nil, e
		}
		if auth == "" {
			auth = p.Auth
		}
		if auth != "bearer" && auth != "api-key" {
			return nil, errors.New("invalid auth type")
		}
		args = append(args, "--auth", auth)
		p.Auth = auth
	}
	for _, x := range aliasesFor(p) {
		fmt.Fprintf(w, "  %-15s %s\n", x.Name, x.Model)
	}
	dynamic := map[string]bool{}
	for _, id := range registryDynamicChoices(p, cachedModelRegistry(p, time.Now())) {
		dynamic[id] = true
		fmt.Fprintf(w, "  %-15s [discovered; confirm account access; default context only]\n", id)
	}
	model, e := wizardLine(r, w, "Model or alias ["+p.Model+"]: ")
	if e != nil {
		return nil, e
	}
	if model == "" {
		model = p.Model
	}
	if !modelRE.MatchString(model) {
		return nil, errors.New("model ID is required")
	}
	if dynamic[model] {
		confirm, err := wizardLine(r, w, "Confirm model access in your plan? Type yes: ")
		if err != nil || confirm != "yes" {
			return nil, errors.New("cancelled")
		}
	}
	args = append(args, "--model", model)
	store, e := wizardLine(r, w, "Credential mode [1=encrypted Vault, 2=ephemeral; default 1]: ")
	if e != nil {
		return nil, e
	}
	switch store {
	case "", "1":
	case "2":
		args = append(args, "--ephemeral")
	default:
		return nil, errors.New("invalid credential mode")
	}
	return args, nil
}
func (a App) addWizard() error {
	f, e := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if e != nil {
		return errors.New("guided setup requires a terminal")
	}
	args, e := wizardArgs(bufio.NewReaderSize(f, 4096), f)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return a.add(args)
}
