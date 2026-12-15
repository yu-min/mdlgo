# Security / Threat model (Beta.1)

## Scope
Protect saved provider credentials against offline file theft, accidental key/config mixing, other unprivileged OS users under correct file permissions, unsafe static settings, and common accidental disclosure. AAD authentication detects endpoint/plan/provider/profile/auth substitution at unlock; this is **not** remote server identity pinning or runtime network policy. Explicitly approved custom endpoints receive the key. TLS uses OS trust roots. Provider registry and executable provenance are trusted by the user.

## Out of scope / open risks
- Same UID malicious processes, root, memory scraping, malicious Claude binary, malicious shells/hooks/plugins/MCP, runtime prompt injection, provider compromise, DNS/CA compromise, snapshots during active session, rollback of valid old ciphertext/config. Local encryption does not isolate a running Agent. No guarantee of zeroization in Go.
- Claude Code can reload settings after preflight. Known local routing conflicts and known managed file locations are checked, but actual effective runtime settings, MDM/cloud policy, remote configuration, filesystem races with external writers, redirects, and egress cannot be guaranteed. MDLGo lock serializes MDLGo only; onboarding checks process list and pre-write state but has a residual TOCTOU window. Close Claude Code before fix/restore. Onboarding state changes after MDLGo's write may make restoration semantically ambiguous. Recovery is field-level, not a complete file rollback.
- Shared Claude profile only. Sessions/history/MCP can be shared across providers; a resumed conversation may transmit prior content to the new provider. Review data classification before switching. No policy-enforced network or UID sandbox. Env allowlist can break SSH agents, enterprise proxies, custom certificates, cloud tooling or IDE integrations; this is an intentional conservative security tradeoff.
- Per-key passphrase encryption does not prevent offline guessing of weak passwords. New vault v2 records use Argon2id (64 MiB, 3 passes, 4 lanes); existing MDLGo PBKDF2 v1 records are still readable until explicitly migrated. PBKDF2 copies/snapshots remain CPU-hard only. No key recovery. Disk deletion does not securely erase SSD snapshots. Revoke keys upstream.
- Built-in subscription/API templates sharing endpoints cannot prove billing type or model entitlement. No automatic fallback, no inference or account API requests from MDLGo. User must verify provider plan, endpoint and terms.
- Parent path checks are defense in depth, not openat-based race-proof filesystem traversal against a malicious same-UID writer. No cryptographic signature on release artifacts; SHA-256 provides integrity, not publisher identity.
- No independent penetration test or live provider-account inference test. Beta.1 was built with reviewed Go 1.27.5 and standard unmodified upstream x/crypto v0.61.0 and x/sys v0.51.0. Offline real Claude executable checks and public source validation passed; they do not establish live integration or account entitlement.

## Next milestones
1. Independently audit credential encryption and integration of the standard upstream Argon2id implementation, explicit v1-to-v2 migration, terminal handling and secure directory descriptor APIs.
2. Validate real Claude Code launches and public model sources in controlled environments. Provider-account or inference probes are intentionally not part of the product.
3. Keep the Go toolchain and reviewed dependencies current; repeat vulnerability scanning and regenerate SBOMs for each release. Establish publisher signing and build attestation before production certification.
4. Improve independent signed model registry updates and notification reliability without modifying access settings or credentials.
5. Preserve zero-proxy, zero-daemon, zero-hooks, zero-extra-inference and zero-session-inspection boundaries.

Do not report real API keys in bug reports or test logs. Use synthetic credentials.

## Release installer and data scope
The offline installer checks the bundled SHA-256 manifest, not publisher identity. It refuses root and pre-existing destination or PATH commands. The application only uses its own data namespace and AAD domain. Privacy flags are set in every launched session, including native authentication. This is not a network sandbox; manual Claude updates are necessary.

## Release notification
The default launch-time update check makes one credential-free HTTPS GET to a fixed public npm package endpoint, before vault unlock. It is a new explicit network surface, not telemetry or an update installer. Network metadata such as source IP remains visible to the registry. Success cache: 6h; failure backoff: 15min; strict numeric versions, response size limit, 2s HTTP timeout, no proxy/redirect, stderr hints only. The version subprocess uses the sanitized native environment, home working directory and disables background updates. It is still the locally trusted Claude executable and may read local state; this is not sandboxing. No remote script or package is executed by MDLGo. The npm release tag is informational (not verified binary provenance or guaranteed availability through each installation method). Use `MDLGO_NO_UPDATE_CHECK=1` or `--no-update-check` to disable launch checks; explicit `update-check` still performs a query. TLS and registry trust remain dependencies. Live public source checks are point-in-time; a successful public check is not a live provider-account test.


## Model lifecycle notification
Fixed public source URLs are selected by the embedded preset provider/plan/endpoint/auth tuple, not mutable profile Source or arbitrary URLs. The selected profile is checked before credential unlock, with 6h success cache / 15min failure backoff. Manual checks can cover all configured third-party profiles or an explicit profile; no daemon, scheduler, or push transport. Each request uses the same credential-free HTTPS client as release checking (2s timeout, no environment proxy, no redirects, 4 MiB limit). Only normal network metadata and requested public URL are exposed. The lifecycle engine makes no requests to model inference or account APIs, no reading Vault keys, no remote code execution or auto-configuration updates. Public metadata is not signed or proof of account entitlements; HTML parsing is deliberately narrow, susceptible to provider layout/JS changes, incomplete tables and false document-change alerts. A missing entry alone is not treated as retired. Explicit schedules and status are reported separately. The local cache is owner-only, bounded, and written atomically, but not a cryptographically authenticated source or same-UID security boundary. Manual review is required for all remote observations. Source errors retain prior data and do not stop launch. Use `--no-model-check` or `MDLGO_NO_MODEL_CHECK=1` for automatic opt-out; separately disable release check for offline operation. Beta.1 passed 39/39 public source IDs; subsequent remote availability and document shape can change.

## Registry and vault
Independent typed access and model policy registries; model lifecycle source mapping uses the immutable provider/plan/endpoint/auth tuple. Public observations cannot alter access settings, credentials, model defaults or aliases. No remote registry installation. Source audit is explicit, read-only and credential-free. Tiered cached date warnings are informational. Public sources may be incomplete, positive-only, stale or account-specific; document-change is not proof of retirement.

MDLGo has no inference or account API client. The only application HTTP transport accepts GET requests to exact compiled public URLs with no request body, credentials, cookies, custom host or arbitrary headers. Model configuration checks are local; no Hooks, transcript inspection, response parsing, MCP injection or traffic monitoring. This is a restriction of MDLGo itself, not an OS-level sandbox of Claude Code.

New vault v2 uses the standard unmodified upstream x/crypto v0.61.0 Argon2id implementation, AES-256-GCM with version-specific AAD and fixed KDF parameters. Source provenance and licensing are in docs/CRYPTO-PROVENANCE.md. The reviewed Go 1.27.5 compiler and exact vendor inventory are pinned; this is not independent security certification. Review security advisories and audit dependencies before production deployment. Existing v1 record upgrades are explicit, atomic and do not affect backups.

## Release compliance
See THIRD_PARTY_NOTICES.md and tools/release-policy.json. SPDX inventories cover application and toolchain-vendored dependencies; the developer gate fails closed if a scanner is unavailable, the toolchain is below its reviewed floor, or any dependency or notice is unapproved. Public Beta binaries are for evaluation, not production certification.

## Usability trust boundaries
- Alias names are restricted to lowercase ASCII, digits and hyphens, at most 32 characters; each profile has at most 64 custom aliases. Targets are literal validated model IDs, not shell fragments or alias chains. Embedded aliases, known catalog IDs and current model/role names cannot be shadowed. Unknown manually entered model IDs are not proof of entitlement. Neither alias management nor completion reads credentials or changes endpoint binding. Same-UID file tampering remains outside the isolation guarantees.
- Guided add reuses the existing endpoint/auth/plan validation and explicit trust confirmation. No additional network request or Claude configuration change is introduced.
- Completion scripts are static text emitted on request. The completion callback reads safe local profile metadata only, does not acquire a write lock or initialize any state, and returns filtered candidates; it does not evaluate profile strings. No shell startup file changes. Bash callback and native macOS Zsh callback tested.
- The zero-inference HTTP allowlist and normal-launch no-write policy are unchanged. Beta.1's source and four binary known-vulnerability scans passed with the reviewed dependency baseline. This does not prove absence of defects.

## Signed model metadata
The optional offline Ed25519 envelope is display-only, explicitly installed with an independently obtained signer fingerprint and terminal confirmation. It is never used to select endpoints, credentials, launch flags, aliases or models. There is no embedded publisher key, automatic download or production signature. The private local envelope includes the signer and sequence; normal CLI rejects replay/rollback and signer changes, but same-UID tampering of local state remains outside guarantees. See docs/SIGNED-CATALOG.md.

## Context switching boundary

The compiled context policy is scoped to exact access identity and model. Signed metadata and lifecycle observations cannot alter it. Context flags affect only the next process; only explicit `context set` writes the MDLGo Profile. Validate known bounds and role mappings, require Kimi eligibility acknowledgment for extended mode, and do not disable compaction. Local context/compact values are not hard server limits; the client version, provider entitlement, later in-client changes and normal request costs remain outside MDLGo control. No extra inference, session inspection or settings write is added. See docs/CONTEXT-POLICY.md.

## Beta.1 security verification

The reviewed baseline uses Go 1.27.5 and unmodified upstream x/crypto v0.61.0 and x/sys v0.51.0. CI runs Gosec with explicit source-bound residual review, Staticcheck, redacted Gitleaks, bounded fuzzing, dependency and binary vulnerability scans, and isolated tests. These checks do not guarantee absence of vulnerabilities or protection against same-UID/root attacks. See docs/VALIDATION.md and docs/SAST-REVIEW.md. Report vulnerabilities privately to the maintainer; do not include credentials, Vault files or session content.

## Supported versions and responsible disclosure

`v0.1.0-beta.1` is the current public evaluation release. No GA support or response-time SLA is claimed. Check [Releases](https://github.com/yu-min/mdlgo/releases/tag/v0.1.0-beta.1) and [release provenance](docs/RELEASE-PROVENANCE.md) before installation.

Please use [private vulnerability reporting](https://github.com/yu-min/mdlgo/security/advisories/new) if available. Otherwise contact the maintainer privately to arrange a secure reporting channel. Do not disclose a suspected vulnerability, exploitable detail or credential in a public Issue. Include only a sanitized version/platform, affected component, minimal synthetic reproduction, impact and any suggested fix. Never send real API keys, passphrases, Vault files, session transcripts or private source code. Coordinate disclosure with the maintainer. No bug-bounty commitment is implied.
