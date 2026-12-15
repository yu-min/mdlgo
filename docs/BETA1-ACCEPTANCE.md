# Beta.1 acceptance

Public pre-release published 2026-12-15. Binary build commit [`92adab7f5021d213c191e289a412a5d2fdbbca66`](https://github.com/yu-min/mdlgo/commit/92adab7f5021d213c191e289a412a5d2fdbbca66) is the clean public root. Historical private development Git objects, PRs and logs were not imported.

| Acceptance gate | Result |
| --- | --- |
| [Linux acceptance](https://github.com/yu-min/mdlgo/actions/runs/49436396754) | PASS: gofmt, unit/race/vet, generated catalog, vendor reproduction, compliance, four SBOM/builds, mock CLI/signature/installer, source and four binary known-vulnerability scans, 39/39 public sources |
| [Native ARM64](https://github.com/yu-min/mdlgo/actions/runs/49436396644) | PASS: Linux ARM64 and macOS ARM64 native tests, CLI and Zsh callback |
| [Offline real Claude executable](https://github.com/yu-min/mdlgo/actions/runs/49436396593) | PASS: pinned real Linux Claude executable/version check; no inference |
| [Security hardening](https://github.com/yu-min/mdlgo/actions/runs/49436396780) | PASS: source-bound Gosec review (10 reviewed residual findings, 0 unreviewed), Staticcheck, Gitleaks tracked tree and one-commit history (0 findings), bounded fuzz, isolated CLI |
| [Release provenance](RELEASE-PROVENANCE.md) | PASS: original CI ZIP digest, both Release asset digests, four binary hashes and 35 internal manifest entries; exact build metadata verified. Tag differs only in README branding; disclosed, not retagged. |

The CI commit is not the later documentation commit or the Tag's exact tree. Known-vulnerability scans are point-in-time. No real provider-account inference, native Intel Mac execution, actual macOS Claude integration, independent security audit or publisher signature is claimed. The release is for controlled evaluation, not production certification.

繁體中文：四組 CI 同一建置 Commit 全數通過，39/39 公開來源通過；SAST 10 項已審核、0 項未審核，Gitleaks 零發現。仍有上述 Beta 限制。
简体中文：四组 CI 同一构建 Commit 全部通过，39/39 公开来源通过；SAST 10 项已审核、0 项未审核，Gitleaks 零发现。仍有上述 Beta 限制。
