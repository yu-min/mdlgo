# Beta.1 release provenance and integrity

Published 2026-12-15 as a [public pre-release](https://github.com/yu-min/mdlgo/releases/tag/v0.1.0-beta.1), not GA. Post-release verification: 2026-12-15.

## Source identity

- Exact binary build and CI commit: [`92adab7f5021d213c191e289a412a5d2fdbbca66`](https://github.com/yu-min/mdlgo/commit/92adab7f5021d213c191e289a412a5d2fdbbca66).
- Published Tag `v0.1.0-beta.1` resolves to [`8eb54ccc7755f0467e9420220506338b61e584c6`](https://github.com/yu-min/mdlgo/commit/8eb54ccc7755f0467e9420220506338b61e584c6).
- The [comparison](https://github.com/yu-min/mdlgo/compare/92adab7f5021d213c191e289a412a5d2fdbbca66...8eb54ccc7755f0467e9420220506338b61e584c6) contains only six inserted lines in each of three README files (brand slogan). There are no executable, dependency, preset, installer, workflow or test changes between those two commits.
- The release is **not** a binary build from the Tag's exact Git tree. Existing Tag and uploaded files are preserved; this record discloses the documentation-only difference. The Tag's automatically generated source archives include the slogan, whereas the binary bundle contains the earlier README.
- Every binary's Go build metadata was inspected without executing it: Go 1.27.5, CGO_ENABLED=0, the exact build revision above and vcs.modified=false. AMD64 builds include x/crypto v0.61.0 and x/sys v0.51.0; ARM64 builds include x/crypto v0.61.0.

## Evidence

All four workflows completed successfully on the same binary build commit:

| Check | Run |
| --- | --- |
| Linux acceptance, four builds, source and binary vulnerability checks, installer, public metadata 39/39 | [49436396754](https://github.com/yu-min/mdlgo/actions/runs/49436396754) |
| Native ARM64 (Linux/macOS), completion and tests | [49436396644](https://github.com/yu-min/mdlgo/actions/runs/49436396644) |
| Offline real Claude executable check | [49436396593](https://github.com/yu-min/mdlgo/actions/runs/49436396593) |
| Security hardening, Gosec, Staticcheck, Gitleaks, bounded fuzz | [49436396780](https://github.com/yu-min/mdlgo/actions/runs/49436396780) |

## Release asset verification

The original [CI artifact 16831766644](https://github.com/yu-min/mdlgo/actions/runs/49436396754/artifacts/16831766644) was downloaded and independently hashed. Its ZIP SHA-256 is `752a0672d2b23bbee549595d05c664d27c9d4122c864c6c84092e55fdce2666e`, matching the GitHub artifact API. The two extracted files match the corresponding Release asset sizes and GitHub-reported SHA-256 digests:

| Asset | Bytes | SHA-256 |
| --- | ---: | --- |
| mdlgo-0.1.0-beta.1-candidate.tar.gz | 12701710 | `7211ac66711f08b6609494ac1cca626bc82a1a91370f688e0de412acefd0e5d2` |
| mdlgo-0.1.0-beta.1-candidate.tar.gz.sha256 | 102 | `41f7fecd92febb484a36bdbd17417ada21b168824df0b4422f4b32fee4f58cd6` |

This is independently computed original-artifact hashes compared with the Release API's digests; it is not a separate download of the public Release files. The checksum sidecar contains the archive hash above. The original archive was inspected: all four binary checksums and all 35 entries in BUNDLE-SHA256SUMS match. The four target-specific SPDX 2.3 inventories declare MDLGo 0.1.0-beta.1 / Apache-2.0, Go 1.27.5, and distinct BSD-3-Clause dependencies. Root LICENSE, NOTICE and third-party notices are included.

| Binary | SHA-256 |
| --- | --- |
| mdlgo-linux-amd64 | `8849d941775d83e87c635ac62aaa7d9ab6b2ea9059eb1ba5fd8cbaba4ab37096` |
| mdlgo-linux-arm64 | `eadd3a66a2f3acc1fd3c3cc9b37afe456d30d899dd7415f348b86783548604e2` |
| mdlgo-darwin-amd64 | `8fd036c3293bdf8794fed415f875a9eb617dfc1369145d97ac0601db71ece7af` |
| mdlgo-darwin-arm64 | `5c8828a1b773f40c988b55a322c46726b7083f3c9777d9d3cc2a365c4cb6d3c5` |

The original Actions artifact expires on 2026-12-22; the release assets remain the distribution channel. These are integrity checks and first-party CI evidence, not an independent security audit, publisher signature or cryptographic build attestation. Verify the archive before installation and refuse a mismatch. Do not silently replace or retag an existing public version.

繁體中文：Beta.1 的實際建置 Commit 為 92adab7，Tag 指向僅新增三語 README 標語的 8eb54cc。原 CI 套件已獨立計算雜湊，與 GitHub Release API 公布的兩個附件 digest 一致；四個執行檔及 35 項套件檔案校驗通過。尚未建立發布者數位簽章。

简体中文：Beta.1 的实际构建 Commit 为 92adab7，Tag 指向仅新增三语 README 标语的 8eb54cc。原 CI 安装包已独立计算哈希，与 GitHub Release API 公布的两个附件 digest 一致；四个可执行文件及 35 项包内文件校验通过。尚未建立发布者数字签名。
