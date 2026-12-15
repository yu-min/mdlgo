# Beta.2 test suite consolidation

Status: technical acceptance passed on 2026-12-15. Baseline: `3a88e6f0292bec590b16f0b41e277a43a35ee17f` (public main). No changes to the executable, provider presets, cryptographic implementation, dependency inventory, installer, or the published Beta.1 Tag and assets.

The five Alpha-named Go test files are removed only after their 24 test functions have been relocated. Context review cases are merged into context_test.go. Vault, aliases, completion, signed catalog and context tests have function-oriented filenames. Registry, provider parsing, lifecycle, transport and wizard tests are consolidated into existing modules. Fourteen version-specific test function names are normalized. Existing helper functions and every assertion are retained; no test is deleted on the assumption of duplication.

| Previous | Destination |
| --- | --- |
| alpha7_test.go | vault_test.go, model_registry_test.go, lifecycle_extra_providers_test.go, lifecycle_test.go |
| alpha8_test.go | security_hardening_test.go, lifecycle_extra_providers_test.go |
| alpha9_test.go | aliases_test.go, completion_test.go, ux_test.go |
| alpha10_test.go | catalog_test.go, lifecycle_test.go, catalog_signed_test.go |
| alpha11_test.go | context_test.go, completion_test.go |
| context_review_test.go | context_test.go |
| main_test.go (vault and registry cases) | vault_test.go, model_registry_test.go |
| catalog_test.go (scoped aliases) | aliases_test.go |

Go test files: 22 to 21. Pre-commit source comparison of the 13 affected original files confirms all 92 functions (87 Test/Fuzz/Benchmark functions and five helpers) are preserved after name normalization. The one-time CI acceptance gate verified the full Go test inventory, exact function bodies, production coverage-block inventory and no loss of covered blocks on the same Go 1.27.5 toolchain. The gate and branch-specific triggers are removed after acceptance. Candidate packaging remains restricted to main; no new Beta.1 release bundle was produced from the refactor branch.

No external provider credentials, paid inference, live account compatibility, or new release is involved. Existing public metadata and offline real-Claude checks keep their existing scope.

繁體中文：本次僅重構測試套件，五份 Alpha 測試檔的 24 個測試全部保留，依模組歸類，並移除版本導向函式命名。以實際 CI 的測試清單、原始斷言和覆蓋率比對驗收；不改產品程式碼、不發布新版本。
简体中文：本次仅重构测试套件，五份 Alpha 测试文件的 24 个测试全部保留，按模块归类，并移除版本导向函数命名。以实际 CI 的测试清单、原始断言和覆盖率比对验收；不改产品代码、不发布新版本。

## Final acceptance

Tested commit: `24f11fcd6c9d6ca3fac0c4fd31c2583e60d08a7d`. All four workflows passed (five jobs); macOS was retried individually after an initial cancelled job without available logs. Linux ARM64's original successful result was retained.

- Linux acceptance: https://github.com/yu-min/mdlgo/actions/runs/49501587001
- Security: https://github.com/yu-min/mdlgo/actions/runs/49501587060
- Native ARM64 (attempt 2): https://github.com/yu-min/mdlgo/actions/runs/49501587243
- Offline Claude executable: https://github.com/yu-min/mdlgo/actions/runs/49501587101

106/106 discovered Test/Fuzz/Benchmark entries; 112/112 test-file functions including helpers preserved after normalization; 1,925/3,719 covered statements before and after (51.76%); zero lost blocks. The closure commit changes only workflow cleanup and this document. No new provider-account or live inference claim. No deletion of cases on the assumption of redundancy.

繁體中文：四組 CI、五個 Job 均通過；106 個測試及 112 個函式完整保留，覆蓋率維持 51.76%，零覆蓋區塊損失。一次性驗收配置已移除。
简体中文：四组 CI、五个 Job 均通过；106 个测试及 112 个函数完整保留，覆盖率维持 51.76%，零覆盖区块损失。一次性验收配置已移除。
