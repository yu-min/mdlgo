package main

import "testing"

func TestNativeContextValidation(t *testing.T) {
	p := Profile{ID: "official", Provider: "Anthropic", Plan: "subscription", Auth: "native"}
	if err := validate(p); err != nil {
		t.Fatal(err)
	}
	p.Compact = 100000
	if err := validate(p); err == nil {
		t.Fatal("native compact override accepted")
	}
}

func TestMatchedContextLegacyBounds(t *testing.T) {
	p, ok := preset("kimi-code")
	if !ok {
		t.Fatal("missing Kimi Code preset")
	}
	p.Model = "k3.1-pro"
	p.Context = 262144
	p.Compact = 262144
	if err := validateContextBounds(p); err != nil {
		t.Fatal(err)
	}
	p.Compact = 128000
	if err := validateContextBounds(p); err == nil {
		t.Fatal("mismatched compact accepted")
	}
	p.Model = "k3.1-pro[1m]"
	p.Context = 1048576
	p.Compact = 1048576
	if err := validateContextBounds(p); err != nil {
		t.Fatal(err)
	}
}
