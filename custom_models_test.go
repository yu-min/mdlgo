package main

import "testing"

func TestCustomRegistryRevisionIsolation(t *testing.T) {
	p, ok := preset("glm-cn")
	if !ok {
		t.Fatal("missing preset")
	}
	input := map[string]customModel{"example-model": {ContextTokens: 262144, OutputTokens: 32768}}
	first := nextCustomRegistry(nil, input)
	input["example-model"] = customModel{ContextTokens: 524288}
	second := nextCustomRegistry(first, input)
	if first.Models["example-model"].ContextTokens != 262144 || second.History[0].Models["example-model"].ContextTokens != 262144 {
		t.Fatal("revision mutated")
	}
	third := nextCustomRegistry(second, second.History[0].Models)
	p.CustomModels = third
	if err := validateCustomRegistry(p); err != nil {
		t.Fatal(err)
	}
	if third.Version != 3 || third.Models["example-model"].OutputTokens != 32768 {
		t.Fatal("rollback failed")
	}
	if _, ok := policyFor(p, "example-model"); ok {
		t.Fatal("custom metadata became execution policy")
	}
	for i := 0; i < 20; i++ {
		p.CustomModels = nextCustomRegistry(p.CustomModels, input)
	}
	if len(p.CustomModels.History) != 10 {
		t.Fatal("history not bounded")
	}
}

func TestCustomRegistryValidation(t *testing.T) {
	p, _ := preset("glm-cn")
	for _, id := range []string{"-bad", "bad model", "kimi-k3", "embedding-model", "model[1m]"} {
		if validateCustomModels(p, map[string]customModel{id: {}}) == nil {
			t.Fatalf("accepted invalid model %q", id)
		}
	}
	if validateCustomModels(p, map[string]customModel{"example-model": {ContextTokens: 1000, OutputTokens: 2000}}) == nil {
		t.Fatal("accepted inconsistent limits")
	}
	p.CustomModels = nextCustomRegistry(nil, map[string]customModel{"example-model": {}})
	p.Auth = "native"
	if validateCustomRegistry(p) == nil {
		t.Fatal("native registry accepted")
	}
}
