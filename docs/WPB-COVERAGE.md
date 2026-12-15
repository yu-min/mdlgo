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

## Iteration 4: final critical fault coverage and persistent gate

Iteration 3 evidence: commit 410f661e5c3af7b640d630bb582a728dae8cb6e4, run 49588006719, 136 discovered tests, 2894/3719 unit statements (77.82%), 3023/3719 combined (81.29%), zero lost original blocks; 27/31 critical functions reach 90%. Security, both ARM64 native jobs and offline real-Claude passed. Linux failed only on Ark Agent personal source (first response missing expected table, retry timeout, 38/39). The full source audit remains mandatory.

Iteration 4 exercises actual kernel EIO for fchmod/write/fsync/renameat and readlinkat on a dedicated Linux OS thread. The thread is retired, no production fault hook or new dependency. Portable CI tests exercise post-rename directory-open/durability failure, and missing working directory. Confirm that pre-rename faults preserve original bytes, temporary files are removed, and a post-rename durability failure is returned even if new bytes already exist. A persistent Linux gate retains the 75% overall and 90% per-critical-function raw targets. The four fixed-contract defensive returns in seal are recorded separately, bound to main.go blob 85acb7aa099bbb9f97356e095b6a75d4fd23694c, pinned Go 1.27.5 and exact uncovered blocks; no statements excluded from raw metrics. Go crypto/rand.Read fills its buffer or fatally terminates on system entropy failure; fixed 32-byte AES key and default GCM parameters make the two constructor error returns non-reproducible with these inputs. No production changes, no removal of defensive checks, no manufactured coverage. This source-bound exception is a proposed engineering review disposition, not a claim of raw 90%; maintainer review remains required before final integration. Any other missed critical function blocks the persistent gate. CI must verify the actual results.

繁體中文：第四輪新增隔離系統 I/O 故障注入、目錄與工作路徑失敗測試，建立持續覆蓋率門禁。seal 四個固定契約防禦分支以來源綁定例外單獨記錄，原始覆蓋率不變，須維護者審查。完整公開來源稽核不可跳過。
简体中文：第四轮新增隔离系统 I/O 故障注入、目录与工作路径失败测试，建立持续覆盖率门禁。seal 四个固定契约防御分支以源码绑定例外单独记录，原始覆盖率不变，须维护者审查。完整公开来源审计不可跳过。
