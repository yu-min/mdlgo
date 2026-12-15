# Public source validation

MDLGo's compiled source registry has 39 source IDs, some sharing the same official URL. Public HTTPS GET is credential-free and read-only. `mdlgo models sources` verifies actual response parsing; missing, malformed or ambiguous evidence fails closed. No inferred entitlement or retirement from unavailable sources.

The first public Beta.1 binary build commit `92adab7f5021d213c191e289a412a5d2fdbbca66` passed **39/39** public source IDs in [Linux CI run 49436396754](https://github.com/yu-min/mdlgo/actions/runs/49436396754) on 2026-12-15, with no credentials, inference or registry changes. This is point-in-time evidence, not an availability guarantee. Kimi inventory is separate from Messages eligibility; Qwen plan/region scopes stay separate; OpenRouter non-native text/tool-capable models remain candidates rather than runtime-certified. See [source registry](../presets/lifecycle-sources.json), [security](../SECURITY.md) and [acceptance](BETA1-ACCEPTANCE.md).
