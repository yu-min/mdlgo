# Beta.2 test suite consolidation

Status: implementation prepared; CI acceptance required. Baseline: `3a88e6f0292bec590b16f0b41e277a43a35ee17f` (public main). No changes to the executable, provider presets, cryptographic implementation, dependency inventory, installer, or the published Beta.1 Tag and assets.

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

Go test files: 22 to 21. Pre-commit source comparison of the 13 affected original files confirms all 92 functions (87 Test/Fuzz/Benchmark functions and five helpers) are preserved after name normalization. CI additionally checks the full Go test inventory, exact function bodies, production coverage-block inventory and no loss of covered blocks on the same Go toolchain. The four existing workflows run on this explicit refactor branch. Candidate packaging is restricted to main, so this refactor does not produce a new release bundle. Branch-specific CI comparison is a one-time acceptance gate; remove or generalize the branch-specific trigger and baseline when the maintainer approves integration.

No external provider credentials, paid inference, live account compatibility, or new release is involved. Existing public metadata and offline real-Claude checks keep their existing scope.

繁體中文：本次僅重構測試套件，五份 Alpha 測試檔的 24 個測試全部保留，依模組歸類，並移除版本導向函式命名。以實際 CI 的測試清單、原始斷言和覆蓋率比對驗收；不改產品程式碼、不發布新版本。
简体中文：本次仅重构测试套件，五份 Alpha 测试文件的 24 个测试全部保留，按模块归类，并移除版本导向函数命名。以实际 CI 的测试清单、原始断言和覆盖率比对验收；不改产品代码、不发布新版本。
