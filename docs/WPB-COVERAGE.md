# Beta.2 WP-B: coverage and security regression

Status: first implementation submitted for CI. Baseline: 37fcfd7f1ac70cf33cf7a8cef39199b956c954e2, WP-A merged. Targets: 75% overall statement coverage and 90% in explicitly identified security-critical functions (not a security certification). Targets are not claimed achieved. Review function-level coverage to prioritize subsequent cases; never add meaningless tests to reach a number.

Initial tests cover vault/KDF and credential input limits, profile and JSON schema, file size and hardlink write safety, state/settings conflicts, environment isolation across model switches, metadata request restrictions, signed metadata semantics and signer verification, context preview/persistence, custom model revisions, argument restrictions, completion, and bounded reader errors. All synthetic; no user credentials or inference.

CI repeats coverage in isolated homes with the identical reviewed toolchain, checks identical production blocks, retains all earlier test names and covered blocks, and requires an improvement. Reports contain only public code coverage and test names, retained for seven days. The report distinguishes overall coverage from per-file/function coverage; the security-critical target requires a reviewed function inventory. The existing four workflows run on this explicit branch, and bounded fuzz campaigns increase from 15 to 30 seconds per target. No release packaging on the development branch. Long-running release fuzzing, complete native matrix and PR gates belong to subsequent work packages.

繁體中文：第一輪補強安全邊界及錯誤處理測試；以實測覆蓋率、無回歸和分模組報表驗收，不預稱達標。不修改產品邏輯、不使用正式憑證、不發布版本。
简体中文：第一轮补强安全边界及错误处理测试；以实测覆盖率、无回归和分模块报告验收，不预称达标。不修改产品逻辑、不使用正式凭证、不发布版本。

## Iteration 2

Iteration 1 evidence (commit 9b9b2aee8a5b5def1ed5f00fe0934ad4ccbb1c8f): 124 tests, 2143/3719 covered statements (57.62%), no covered blocks lost. Formatting rejected one line; corrected. Linux ARM64 and offline Claude passed; macOS cancelled before execution, reason unconfirmed. Iteration 2 adds CI-isolated CLI and lock tests, fail-closed launcher/onboarding tests, cached model verification/lifecycle and completion matrices. Tests touching host process/ancestor policies require explicit disposable CI opt-in. No success-path in-process syscall.Exec is attempted. The existing synthetic CLI and signed metadata integration scripts also run on a separate instrumented binary inside a network namespace. Unit-only and combined coverage are reported separately; neither metric is silently substituted for the other. Successful syscall.Exec may not flush Go counters; no production instrumentation or policy change. The critical function inventory is explicit, with per-function targets and unmet cases reported (not hidden by averaging).

繁體中文：第二輪修正格式，深化 CLI、鎖、目錄、啟動前置檢查及本地模型證據。單元與離線整合覆蓋率分開統計；不變更產品邏輯。
简体中文：第二轮修正格式，深化 CLI、锁、目录、启动前置检查及本地模型证据。单元与离线集成覆盖率分别统计；不改变产品逻辑。

## Iteration 3: targeted critical boundaries

Iteration 2 coverage evidence (commit 8d006cb89c59708ffec0fd8232c82101e2bcc626, run 49587113233): 129 discovered tests, 2845/3719 unit statements (76.50%), 2975/3719 combined (79.99%), zero lost baseline blocks. 18/31 named critical functions meet 90%. The 75% unit floor now fails closed. Add authenticated-invalid vault plaintext, local TLS fixture using a constrained test-only dialer, archive rejection, CI-isolated filesystem and settings error cases, and Context mode/compact edge cases. Preserve the original cryptographic and filesystem implementation. Error returns from fixed-size AES/GCM constructors, entropy failures and filesystem race/I/O faults may be unreachable in deterministic functional tests; report them explicitly rather than weakening code or manufacturing coverage. Per-function 90% remains an objective, not a claim. Final CI pending.

繁體中文：第二輪整體單元覆蓋率 76.50%，聯合覆蓋率 79.99%，31 個關鍵函式中 18 個達 90%；第三輪補強可重現的安全失敗路徑，維持嚴格門禁。
简体中文：第二轮整体单元覆盖率 76.50%，联合覆盖率 79.99%，31 个关键函数中 18 个达 90%；第三轮补强可重现的安全失败路径，维持严格门禁。
