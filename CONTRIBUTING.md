# Contributing to Model Go

Thank you for helping improve MDLGo. The project is a lightweight security-oriented Claude Code CLI under Apache-2.0. English, Traditional Chinese and Simplified Chinese contributions are welcome.

## Reports and changes

Use GitHub Issues for ordinary bugs, compatibility observations and feature requests. Check existing issues and the current [release](https://github.com/yu-min/mdlgo/releases) first. Include the MDLGo and Claude Code versions, OS/architecture, provider/plan type (not account identifiers), expected versus actual behavior and a minimal sanitized reproduction.

For suspected security vulnerabilities, follow [SECURITY.md](SECURITY.md) and use private reporting if available. Never submit API keys, passphrases, Vault files, real authorization headers, prompts, session transcripts, private project content or personal identifiers. Replace them with synthetic values before posting.

Before a substantive PR, discuss scope in an Issue. Keep PRs small and explain the motivation, security impact, tests and documentation changes. Respect [AGENTS.md](AGENTS.md): no proxy, telemetry, session inspection, extra inference, background daemon or automatic configuration changes. Keep credential/endpoint binding and all fail-closed gates. Do not introduce an unreviewed dependency, cryptographic primitive or unlicensed copied material.

## Validation

Use the reviewed toolchain and vendor tree described in [license compliance](docs/LICENSE-COMPLIANCE.md). For code changes run gofmt, `go test -mod=vendor ./...`, `go vet -mod=vendor ./...`, `go test -mod=vendor -race ./...`, `make compliance` and relevant negative/integration tests in isolated temporary homes using synthetic credentials. Run `python3 tools/catalog_docs.py --check` and synchronize all three READMEs when changing generated catalog data. Report actual results and limitations. Documentation-only contributions should check links, language consistency and `git diff --check`; never modify generated tables by hand.

By submitting a contribution, you agree that the contributed material is available under the project's [Apache-2.0 license](LICENSE) unless explicitly agreed otherwise. Retain applicable third-party notices and verify that you have the right to contribute the material. Maintainer review is required before merging or publishing releases.
