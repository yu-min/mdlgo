package main

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestExplicitSourceAuditRetry(t *testing.T) {
	src := lifeSource{ID: "fixed", URL: "https://example.invalid/doc", Kind: "document"}
	body := []byte(strings.Repeat("Public documentation. ", 20))
	for _, tc := range []struct {
		name      string
		first     error
		second    error
		wantCalls int
	}{
		{"timeout recovered", errors.New("public source timeout"), nil, 2},
		{"timeout persists", errors.New("public source timeout"), errors.New("public source timeout"), 2},
		{"TLS not retried", errors.New("public source TLS failure"), nil, 1},
		{"redirect not retried", errors.New("public source HTTP 302"), nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			r := auditOneSource(nil, src, func(_ *http.Client, got lifeSource) ([]byte, error) {
				calls++
				if got != src {
					t.Fatal("changed source")
				}
				if calls == 1 {
					return nil, tc.first
				}
				return body, tc.second
			})
			if calls != tc.wantCalls || (r.first != nil) != (calls == 2) {
				t.Fatal(calls, r)
			}
			wantErr := calls == 1 || tc.second != nil
			if (r.err != nil) != wantErr {
				t.Fatal(r)
			}
		})
	}
}
