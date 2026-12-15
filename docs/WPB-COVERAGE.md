# Beta.2 WP-B: coverage and security regression

Status: first implementation submitted for CI. Baseline: 37fcfd7f1ac70cf33cf7a8cef39199b956c954e2, WP-A merged. Targets: 75% overall statement coverage and 90% in explicitly identified security-critical functions (not a security certification). Targets are not claimed achieved. Review function-level coverage to prioritize subsequent cases; never add meaningless tests to reach a number.

Initial tests cover vault/KDF and credential input limits, profile and JSON schema, file size and hardlink write safety, state/settings conflicts, environment isolation across model switches, metadata request restrictions, signed metadata semantics and signer verification, context preview/persistence, custom model revisions, argument restrictions, completion, and bounded reader errors. All synthetic; no user credentials or inference.

CI repeats coverage in isolated homes with the identical reviewed toolchain, checks identical production blocks, retains all earlier test names and covered blocks, and requires an improvement. Reports contain only public code coverage and test names, retained for seven days. The report distinguishes overall coverage from per-file/function coverage; the security-critical target requires a reviewed function inventory. The existing four workflows run on this explicit branch, and bounded fuzz campaigns increase from 15 to 30 seconds per target. No release packaging on the development branch. Long-running release fuzzing, complete native matrix and PR gates belong to subsequent work packages.

繁體中文：第一輪補強安全邊界及錯誤處理測試；以實測覆蓋率、無回歸和分模組報表驗收，不預稱達標。不修改產品邏輯、不使用正式憑證、不發布版本。
简体中文：第一轮补强安全边界及错误处理测试；以实测覆盖率、无回归和分模块报告验收，不预称达标。不修改产品逻辑、不使用正式凭证、不发布版本。
