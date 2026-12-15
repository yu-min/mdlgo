package main

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func TestPublicSourceErrorClassification(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{context.DeadlineExceeded, "public source timeout"},
		{&net.DNSError{Err: "sensitive diagnostic", Name: "hidden.example"}, "public source DNS failure"},
		{&net.DNSError{IsTimeout: true}, "public source DNS timeout"},
		{x509.UnknownAuthorityError{}, "public source TLS failure"},
		{errors.New("private raw transport error"), "public source transport failure"},
	}
	for _, c := range cases {
		got := publicSourceError(c.err)
		if got == nil || got.Error() != c.want || strings.Contains(got.Error(), "hidden") {
			t.Fatalf("classification: %v; want %s", got, c.want)
		}
	}
	client := updateClient()
	defer client.CloseIdleConnections()
	if client.Timeout != 2*time.Second {
		t.Fatal("automatic metadata deadline changed")
	}
}
