package main

import (
	"errors"
	"net/http"
)

// Only public documentation and distribution metadata. No credentialed requests,
// inference, caller-supplied endpoints, request bodies or redirect following.
type publicTransport struct{ base *http.Transport }

func allowedPublicRequest(r *http.Request) bool {
	if r == nil || r.URL == nil || r.Method != http.MethodGet || (r.Body != nil && r.Body != http.NoBody) || r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		return false
	}
	if r.URL.Scheme != "https" || r.URL.User != nil || r.URL.Fragment != "" || r.URL.Opaque != "" || r.Host != r.URL.Host {
		return false
	}
	for k, values := range r.Header {
		if len(values) != 1 {
			return false
		}
		switch http.CanonicalHeaderKey(k) {
		case "Accept":
			if values[0] != "application/json" && values[0] != "application/json, text/html, text/plain, text/markdown" {
				return false
			}
		case "User-Agent":
			if values[0] != "mdlgo-release-check" && values[0] != "mdlgo-lifecycle-check" {
				return false
			}
		default:
			return false
		}
	}
	url := r.URL.String()
	if url == npmClaude+"latest" || url == npmClaude+"stable" {
		return true
	}
	for _, sources := range lifecycleRegistry() {
		for _, s := range sources {
			if url == s.URL {
				return true
			}
		}
	}
	return false
}
func (t publicTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if !allowedPublicRequest(r) {
		return nil, errors.New("request outside public metadata policy")
	}
	return t.base.RoundTrip(r)
}
func (t publicTransport) CloseIdleConnections() { t.base.CloseIdleConnections() }
