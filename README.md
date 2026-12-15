<h1 align="center">MDLGo — Model Go</h1>

<p align="center"><strong>Switch Freely. Stay Secure.</strong><br>
Your Models. Your Keys. Your Control.</p>

<p align="center">
  <a href="https://github.com/yu-min/mdlgo/releases/tag/v0.1.0-beta.1"><img alt="Pre-release v0.1.0-beta.1" src="https://img.shields.io/badge/prerelease-v0.1.0--beta.1-d4a72c?style=flat"></a>
  <a href="LICENSE"><img alt="Apache License 2.0" src="https://img.shields.io/badge/license-Apache--2.0-007ec6?style=flat"></a>
  <a href="go.mod"><img alt="Go 1.27.5" src="https://img.shields.io/badge/Go-1.27.5-00ADD8?style=flat&amp;logo=go&amp;logoColor=white"></a>
  <a href="https://github.com/yu-min/mdlgo/releases/tag/v0.1.0-beta.1"><img alt="macOS and Linux" src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux-64748b?style=flat"></a>
  <a href="SECURITY.md"><img alt="Zero Proxy" src="https://img.shields.io/badge/proxy-none-16803c?style=flat"></a>
  <a href="SECURITY.md"><img alt="Zero Telemetry" src="https://img.shields.io/badge/telemetry-none-16803c?style=flat"></a>
</p>

<p align="center">
  <a href="README.md">English</a> · <a href="README.zh-TW.md">繁體中文</a> · <a href="README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://github.com/yu-min/mdlgo/releases/tag/v0.1.0-beta.1">Download Beta.1</a> · <a href="#quick-start">Quick start</a> · <a href="docs/RELEASE-PROVENANCE.md">Release verification</a>
</p>

MDLGo is a lightweight, security-oriented Go CLI for selecting AI model providers and models before launching Claude Code. It manages provider plans, model settings, encrypted API credentials and public model lifecycle notifications. Claude Code connects directly to the selected provider; MDLGo does not proxy inference traffic or inspect conversations.

> **First public Beta.** Intended for controlled evaluation, not production certification. Provider-account entitlement, actual model inference and native macOS AMD64 execution are not verified. See [validation](docs/VALIDATION.md).

## Features

- Short launch commands, numbered selection menus, per-profile aliases and Bash/Zsh completion (native macOS Zsh callback tested).
- Embedded provider presets, separated by region and billing plan: Anthropic, GLM/Z.ai, MiniMax, Kimi, Xiaomi MiMo, Volcengine Ark, DeepSeek, Qwen, OpenRouter and custom endpoints. Model eligibility depends on the actual account and plan.
- Argon2id (64 MiB, 3 passes, 4 lanes) and AES-256-GCM for new saved credentials, authenticated binding to profile/provider/plan/endpoint/auth type, per-credential passphrases and optional ephemeral keys.
- Separate provider, model policy, catalog and lifecycle-source registries. Public observations never automatically modify credentials, endpoints, models or billing plans.
- Public model additions, retirement announcements, 30/14/7/1-day reminders, history and Claude Code update notices; no automatic installation or model migration.
- No proxy, daemon, hooks injection, application telemetry, extra inference requests or session inspection.

## Requirements and installation

Claude Code must be installed separately. Target platforms: Linux and macOS, AMD64 and ARM64. Linux AMD64/ARM64 and macOS ARM64 have native CI evidence; macOS AMD64 is cross-compiled only. Use a non-root account.

### Install the published binaries (recommended)

Download the [four-platform bundle](https://github.com/yu-min/mdlgo/releases/download/v0.1.0-beta.1/mdlgo-0.1.0-beta.1-candidate.tar.gz) and [SHA-256 checksum](https://github.com/yu-min/mdlgo/releases/download/v0.1.0-beta.1/mdlgo-0.1.0-beta.1-candidate.tar.gz.sha256) from the official release. Verify the outer archive before extracting it:

```sh
# Run in the directory containing BOTH downloaded release files.
if command -v sha256sum >/dev/null 2>&1; then
  sha256sum -c mdlgo-0.1.0-beta.1-candidate.tar.gz.sha256
else
  shasum -a 256 -c mdlgo-0.1.0-beta.1-candidate.tar.gz.sha256
fi
```

Proceed only if verification succeeds. The installer checks the per-platform binary hash, rejects root and existing commands, and installs in `~/.local/bin`:

```sh
tar -xzf mdlgo-0.1.0-beta.1-candidate.tar.gz
cd mdlgo-beta1-bundle
sh install.sh
export PATH="$HOME/.local/bin:$PATH"
mdlgo version
```

Expected version: `0.1.0-beta.1`. SHA-256 verifies integrity, not publisher identity; see [release provenance](docs/RELEASE-PROVENANCE.md). Do not install if the archive or manifest does not match.

### Build from source (optional)

Build from the source checkout with the reviewed Go 1.27.5 toolchain. Standard upstream vendoring permits offline builds; review dependency and toolchain compatibility before use.

```sh
go version
go test -mod=vendor ./...
go vet -mod=vendor ./...
CGO_ENABLED=0 go build -mod=vendor -trimpath -ldflags='-s -w' -o mdlgo .
mkdir -p "$HOME/.local/bin"
# First check that no existing command or destination would be replaced.
command -v mdlgo || true
# Install only if the destination is free.
if [ ! -e "$HOME/.local/bin/mdlgo" ] && [ ! -L "$HOME/.local/bin/mdlgo" ] && ! command -v mdlgo >/dev/null 2>&1; then
  install -m 755 ./mdlgo "$HOME/.local/bin/mdlgo"
fi
export PATH="$HOME/.local/bin:$PATH"
mdlgo version
```

For the published binary bundle, follow the archive verification steps above and run `sh install.sh` inside the bundle. The installer detects the OS and CPU architecture (`sh install.sh --print-target` displays the target), checks SHA-256, refuses root and existing commands, and installs to `~/.local/bin`. The checksum is not a publisher signature. `install.sh` alone in the source checkout is not a binary bundle installer.

For explicit replacement use `sh install.sh --upgrade CURRENT_SHA256` with a verified new bundle. To roll back, run `sh install.sh --rollback CURRENT_SHA256` from the previous verified bundle; its manifest must match the archived executable. `sh install.sh --uninstall CURRENT_SHA256` removes only the executable; configuration, Vault and the archived binary remain. Verify release manifests through a trusted channel. Operations are serialized; same-user adversarial filesystem races are not a security boundary.

## Quick start

```sh
mdlgo init
mdlgo providers
mdlgo add                     # guided provider/region/plan setup
mdlgo add ark                 # personal Ark Coding Plan only
mdlgo add kimi                # Kimi Code
mdlgo onboarding status
mdlgo onboarding fix          # only if needed; explicitly approves one field change
mdlgo ark flash               # deepseek-v4.1-flash[1m]
mdlgo ark glm                 # glm-5.4[1m]
mdlgo kimi
mdlgo pick                    # numbered menu
mdlgo run official            # native Anthropic authentication
```

During `add`, confirm the exact endpoint and plan and enter the API key and passphrase through hidden terminal input. Do not paste credentials into commands, issues or repositories. The `mimo` preset is pay-as-you-go API; use `mimo-plan-cn` for the Chinese Token Plan. `glm` is the China Coding Plan, `glm-global` is Z.ai, `minimax` is the China subscription preset. `ark-agent` is distinct from `ark`/`ark-coding`. Always verify billing eligibility in the provider console. Some providers share API and subscription endpoints; MDLGo cannot determine which entitlement an API key has.

## Everyday commands

| Command | Purpose |
|---|---|
| `mdlgo list` / `mdlgo show ark` | View configured profiles and nonsecret settings |
| `mdlgo models ark` | List catalog models and aliases |
| `mdlgo alias set ark daily flash` | Save a per-profile model alias |
| `mdlgo ark daily` | Launch using the alias |
| `mdlgo alias list ark` / `mdlgo alias del ark daily` | Manage aliases |
| `mdlgo del ark` / `mdlgo key del ark` | Delete profile and local credential / delete credential only (`remove` remains accepted) |
| `mdlgo model set ark flash` / `mdlgo use ark` / `mdlgo run` | Save and launch defaults |
| `mdlgo model map ark haiku 'glm-5.3-flash[1m]'` | Set a role-specific model (quote IDs containing brackets in a shell) |
| `mdlgo models verify ark flash` | Offline configuration check, not an account or inference test |
| `mdlgo doctor` | Local diagnostics |
| `mdlgo key rotate ark` / `mdlgo key upgrade ark` | Rotate a credential or explicitly upgrade an existing MDLGo PBKDF2 record |
| `mdlgo onboarding restore` | Restore the original onboarding field after closing Claude Code |

Bash: `source <(mdlgo completion bash)`

Zsh: run `autoload -Uz compinit; compinit`, then `source <(mdlgo completion zsh)`.

Completion is read-only and opt-in. MDLGo does not modify shell startup files. Use `mdlgo add` to choose the credential mode; an ephemeral profile requires `mdlgo run ID --ephemeral` and does not persist its API key.

## Context window switching

Keep the saved configuration by omitting `--context`. Context and compact flags on a launch are session-only. To preview or explicitly save a profile, use:

```sh
mdlgo ark flash --context default
mdlgo ark flash --context 128k
mdlgo ark flash --context 512k --compact 256k
mdlgo ark flash --context max
mdlgo context preview ark 512k --compact 256k
mdlgo context set ark 256k --compact 128k
mdlgo context show ark
mdlgo context set ark default
mdlgo context set ark keep --compact 128k
mdlgo kimi --context max --accept-extended
```

`default` selects the reviewed standard/unsuffixed model mode, not the saved profile default; where the provider's standard size is undocumented no forced context is injected. `max` selects the reviewed maximum local configuration, not necessarily an exact advertised server maximum. `1m` selects the reviewed extended mode only. Numeric K/M shorthand for general local budgets is decimal (`512k` = 512000); Kimi Code `256k` is specifically the documented 262144-token tier. Kimi Code `max`/`1m` uses 1048576 for context and compact as specified by its integration guide, requires explicit membership acknowledgment, and does not permit unmatched compact values. Claude Code versions may interpret or clamp these settings; runtime behavior is not verified.

`--compact` is a separate local auto-compaction window, not a provider context or billing limit. Where supported, values from 100000 to 1000000 tokens may be selected within the reviewed budget. `--compact default` restores the selected mode's policy. In other scoped templates with previously configured budgets, a compact-only override can lower (not expand) the available budget; unknown limits do not authorize new extended modes. A numeric mode above the conservative 200000 local threshold on supported extended models uses `[1m]` plus the smaller local window; the suffix may take precedence over the assumed context setting. Check the actual Claude Code version and provider entitlement. Using a shorter window can trigger more compaction, and extended or resumed sessions may consume additional normal-use quota. MDLGo adds no inference requests and does not inspect the session.

The interactive `pick` menu offers a session-only context choice only where a compiled policy is available and compatible with role mappings. Explicit `context set` saves only MDLGo's own profile. `context preview` and completion do not unlock the Vault or make network requests. Native Anthropic uses Claude Code's own controls; Fresh scoped dynamic observations can supply conservative local budgets via discovered mode; reference-only scopes cannot grant execution policy. The executable context policy is separate from signed display-only model metadata. See [Context policy design](docs/CONTEXT-POLICY.md).

<!-- MODEL-CATALOG:BEGIN -->
## Model capabilities by preset

The table is generated from the embedded model catalog and policy. Provider-published K/M units are retained; exact token counts are shown only when documented. Reference values are not revalidated against the exact plan. No account entitlement or inference test. Max output shares the context budget. Model modalities, conditional eligibility and review dates are available in `mdlgo models PRESET`. The configured context/compact columns describe the preset default policy, not every alternate model. Unknown is not zero. A manually installed signed metadata overlay affects display only and is not reflected in these static tables.

| Preset | Model ID | Context | Provider standard | Context modes | Max input | Max output | Configured context | Auto-compact | Evidence | Source | Context policy |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `ark-coding` | `ark-code-latest` | dynamic | — | — | unknown | dynamic | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | — |
| `ark-coding` | `doubao-seed-evolving` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | unknown | 256K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `doubao-seed-2.1-pro` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | unknown | 256K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `doubao-seed-2.1-lite` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | unknown | 256K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `doubao-seed-2.0-mini` | 256K | — | default, max, 128k, 200k, 256k | unknown | 128K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `glm-5.4` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | unknown | 128K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `glm-5.3-flash` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | unknown | 128K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `glm-5.3` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | unknown | 128K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `deepseek-v4.1-flash` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | unknown | 384K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `deepseek-v4.1-flash-economy` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | unknown | 384K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `deepseek-v4-flash` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | unknown | 384K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `deepseek-v4-pro` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | unknown | 384K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `kimi-k3.1-pro` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | unknown | 1024K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `kimi-k2.8-preview` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | unknown | 128K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `official` | No fixed model; depends on selection. | unknown | — | — | unknown | unknown | — | — | — | — | — |
| `anthropic-api` | No fixed model; depends on selection. | unknown | — | — | unknown | unknown | — | — | — | — | — |
| `glm-cn` | `glm-5.3-flash` | 1M (reference) | — | — | unknown | 128K (reference) | 1000000 | 512000 | prior-model-reference | [doc](https://zcode.z.ai/cn/docs/configuration) | — |
| `glm-cn` | `glm-5.4` | 1M (reference) | — | — | unknown | 128K (reference) | 1000000 | 512000 | prior-model-reference | [doc](https://zcode.z.ai/cn/docs/configuration) | — |
| `glm-global` | `glm-5.3-flash` | 1M (reference) | — | — | unknown | 128K (reference) | 1000000 | 1000000 | prior-model-reference | [doc](https://docs.z.ai/devpack/tool/claude) | — |
| `glm-global` | `glm-5.4` | 1M (reference) | — | — | unknown | 128K (reference) | 1000000 | 1000000 | prior-model-reference | [doc](https://docs.z.ai/devpack/tool/claude) | — |
| `minimax-cn` | `MiniMax-M4` | 1M (reference) | — | — | unknown | 256K (reference) | — | 524288 | prior-model-reference | [doc](https://platform.minimax.cn/docs/m-plan/claude-code) | — |
| `minimax-global` | `MiniMax-M4` | 1M (reference) | — | — | unknown | 256K (reference) | — | 524288 | prior-model-reference | [doc](https://platform.minimax.io/docs/m-plan/claude-code) | — |
| `kimi-api` | `kimi-k3.1-pro` | 1M | — | — | unknown | unknown | — | 1000000 | official-doc 2026-12-14 | [doc](https://platform.kimi.ai/) | — |
| `kimi-code` | `k3.1-pro` | 256K / up to 1M | 262144 | default, max, 256k, 1m | unknown | unknown | 262144 | — | official-doc 2026-12-14 | [doc](https://www.kimi.com/code/docs/en/third-party-tools/claude-code.html) | [doc](https://www.kimi.com/code/docs/en/third-party-tools/claude-code.html) |
| `mimo-api` | `mimo-v2.6-pro` | 1M | — | default, max, 128k, 200k, 256k, 512k, 1m | unknown | unknown | — | — | official-model-spec 2026-12-14 | [doc](https://mimo.mi.com/platform/docs/updates/model) | [doc](https://mimo.mi.com/docs/integration/claudecode) |
| `mimo-plan-cn` | `mimo-v2.6-pro` | 1M (model spec) | — | default, max, 128k, 200k, 256k, 512k, 1m | unknown | unknown | — | — | official-plan-guide 2026-12-14 | [doc](https://mimo.mi.com/docs/zh-CN/tokenplan/integration/opencode) | [doc](https://mimo.mi.com/docs/zh-CN/tokenplan/integration/claudecode) |
| `deepseek` | `deepseek-flash` | 1M | — | default, max, 128k, 200k, 256k, 512k, 1m | unknown | 384K | — | 786432 | official-doc 2026-12-14 | [doc](https://api-docs.deepseek.com/zh-cn/quick_start/pricing/) | [doc](https://api-docs.deepseek.com/quick_start/agent_integrations/claude_code/) |
| `deepseek` | `deepseek-v4-pro` | 1M | — | default, max, 128k, 200k, 256k, 512k, 1m | unknown | 384K | — | 786432 | official-doc 2026-12-14 | [doc](https://api-docs.deepseek.com/zh-cn/quick_start/pricing/) | [doc](https://api-docs.deepseek.com/quick_start/agent_integrations/claude_code/) |
| `qwen-api` | No fixed model; depends on selection. | unknown | — | — | unknown | unknown | — | — | — | — | — |
| `qwen-plan` | No fixed model; depends on selection. | unknown | — | — | unknown | unknown | — | — | — | — | — |
| `qwen-global` | No fixed model; depends on selection. | unknown | — | — | unknown | unknown | — | — | — | — | — |
| `qwen-token-sg` | No fixed model; depends on selection. | unknown | — | — | unknown | unknown | — | — | — | — | — |
| `ark-api` | No fixed model; depends on selection. | unknown | — | — | unknown | unknown | — | — | — | — | — |
| `ark-coding-team` | `ark-code-latest` | dynamic | — | — | unknown | dynamic | — | — | configured-default | [doc](https://docs.volcengine.com/docs/ark/coding-plan-enterprise-ai-claude-code?lang=zh) | — |
| `ark-agent` | `ark-code-latest` | dynamic | — | — | unknown | dynamic | — | — | configured-default | [doc](https://docs.volcengine.com/docs/ark/agent-plan-personal-claude-code?lang=zh) | — |
| `ark-agent-team` | `ark-code-latest` | dynamic | — | — | unknown | dynamic | — | — | configured-default | [doc](https://docs.volcengine.com/docs/ark/agent-plan-enterprise-claude-code?lang=zh) | — |
| `openrouter` | No fixed model; depends on selection. | unknown | — | — | unknown | unknown | — | — | — | — | — |
| `custom` | No fixed model; depends on selection. | unknown | — | — | unknown | unknown | — | — | — | — | — |
| `mimo-plan` | `mimo-v2.6-pro` | unknown | — | — | unknown | unknown | — | — | configured-default | [doc](https://mimo.mi.com/docs/en-US/quick-start/faq/api-integration) | — |
| `glm-cn-api` | `glm-5.3-flash` | 1M (reference) | — | — | unknown | 128K (reference) | 1000000 | — | prior-model-reference | [doc](https://zcode.z.ai/cn/docs/configuration) | — |
| `glm-cn-api` | `glm-5.4` | 1M (reference) | — | — | unknown | 128K (reference) | 1000000 | — | prior-model-reference | [doc](https://zcode.z.ai/cn/docs/configuration) | — |
| `glm-global-api` | `glm-5.3-flash` | 1M (reference) | — | — | unknown | 128K (reference) | 1000000 | 1000000 | prior-model-reference | [doc](https://docs.z.ai/devpack/tool/claude) | — |
| `glm-global-api` | `glm-5.4` | 1M (reference) | — | — | unknown | 128K (reference) | 1000000 | 1000000 | prior-model-reference | [doc](https://docs.z.ai/devpack/tool/claude) | — |
| `minimax-cn-api` | `MiniMax-M4` | 1M (reference) | — | — | unknown | 256K (reference) | — | 524288 | prior-model-reference | [doc](https://platform.minimax.cn/docs/m-plan/claude-code) | — |
| `minimax-global-api` | `MiniMax-M4` | 1M (reference) | — | — | unknown | 256K (reference) | — | 524288 | prior-model-reference | [doc](https://platform.minimax.io/docs/m-plan/claude-code) | — |
| `qwen-api-sg` | No fixed model; depends on selection. | unknown | — | — | unknown | unknown | — | — | — | — | — |

<!-- MODEL-CATALOG:END -->

## Model and Claude Code update notices

```sh
mdlgo models check            # configured third-party profiles
mdlgo models check ark
mdlgo models sources          # audit all 39 public sources, no credentials
mdlgo models status
mdlgo models history ark
mdlgo update-check
MDLGO_UPDATE_CHANNEL=stable mdlgo update-check
mdlgo ark flash --no-model-check --no-update-check
```

Launch-time checks are enabled by default, before unlocking credentials. Successful results are cached for 6 hours; failures back off for 15 minutes. The model check covers the selected profile. Public documents and lists may be incomplete or change format. A missing model is not proof of retirement; notifications distinguish list changes, explicit announcements, dates reached and confirmed status. The first successful observation establishes a baseline for most sources. MDLGo never automatically replaces a model. No background checks occur when the CLI is not running. The npm release tag is informational and may differ from other Claude Code installation channels.

For offline launches, set both `MDLGO_NO_MODEL_CHECK=1` and `MDLGO_NO_UPDATE_CHECK=1`. Explicit manual checks still connect. No inference or account requests are made by MDLGo; normal Claude Code usage may incur provider charges or consume subscription allowance.


Independent metadata updates (offline, explicit approval): `mdlgo models catalog export`, `mdlgo models catalog verify FILE SHA256-FINGERPRINT`, `mdlgo models catalog install FILE SHA256-FINGERPRINT`. Obtain the signer fingerprint independently; the tool has no built-in publisher key or remote update service. Installs show the metadata diff and refuse sequence rollback and signer changes in the normal workflow. They never change provider, policy, aliases, lifecycle status, model IDs or credentials. See [signed catalog protocol](docs/SIGNED-CATALOG.md).

Use `mdlgo models catalog history` and `mdlgo models catalog rollback SEQUENCE` to explicitly select an archived signed display version. The highest accepted sequence remains unchanged; ordinary installs must exceed it. Custom model metadata: `mdlgo model add ID MODEL --context N --output N`, `model update`, `model list`, `model del`, `model history`, and `model rollback ID VERSION`. User-declared limits are display-only.

## Security and privacy

- Private files (0600) and directories (0700); secrets separated from settings, with endpoint/plan binding and atomic writes. New vault records use Argon2id and AES-256-GCM. Passphrase loss cannot be recovered. Removing a local key does not revoke it at the provider.
- Only the selected credential is injected into the Claude Code process. Both `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1` and `DISABLE_TELEMETRY=1` are enabled by default, including native authentication. Some functionality and automatic updates may be disabled; manage updates separately.
- MDLGo public HTTP requests are credential-free HTTPS GET requests to exact embedded URLs, without redirects or inherited proxies. This does not constrain Claude Code network traffic.
- No hooks, plugins, MCP servers or session inspection are installed or performed. Only explicit onboarding fix/restore changes the `hasCompletedOnboarding` field. Normal launches use read-only preflight checks and process replacement.
- **Limitations:** Same-UID malicious processes, privileged users, a compromised Claude binary, malicious agent tools or hooks can access runtime credentials. Endpoint binding is not certificate pinning or an egress sandbox. Shared Claude profiles may expose resumed conversation content to a different provider. Environment filtering may break enterprise integrations. Use OS-level isolation where needed.

Settings: `~/.config/mdlgo/`; encrypted credentials: `~/.local/share/mdlgo/vault/`. Do not commit local runtime files. See [SECURITY.md](SECURITY.md) for the full threat model.

## Development and verification

```sh
make test
make vet
make build
make compliance
make sbom
make release-gate RELEASE_DIR=/path/to/binaries
```

Beta.1's binary build commit passed all four CI workflows: Linux AMD64/ARM64, native macOS ARM64, Zsh callback, offline real Claude executable check, dynamic context CLI E2E, signed catalog/installer regression, 39/39 public sources and source/four-binary vulnerability scans. See [acceptance evidence](docs/BETA1-ACCEPTANCE.md) and [release provenance](docs/RELEASE-PROVENANCE.md). Live provider inference, native Intel Mac execution and actual macOS Claude integration remain unverified.

See [validation](docs/VALIDATION.md), [source validation](docs/SOURCE-VALIDATION.md), [crypto provenance](docs/CRYPTO-PROVENANCE.md), [license compliance](docs/LICENSE-COMPLIANCE.md), [SBOMs](sbom/), and the [extended Traditional Chinese guide](docs/USER-GUIDE.zh-TW.md).

## Licensing and status

MDLGo first-party code and documentation in this snapshot are licensed under [Apache License 2.0](LICENSE). See [NOTICE](NOTICE). Third-party components retain their own BSD-3-Clause licenses and applicable patent notices. See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and [licenses/](licenses/). MDLGo is independent and not affiliated with Anthropic or the listed model providers.

See [Contributing](CONTRIBUTING.md) and [Security policy](SECURITY.md). Report security issues privately to the repository owner. Never attach real API keys, passphrases, vault files, session content or private project data.

[Release notes / 發布說明 / 发布说明](docs/RELEASE-NOTES.md)

Dynamic context: `mdlgo context preview PROFILE discovered` previews a fresh scoped recommendation; `mdlgo context set PROFILE discovered` saves only the intent. Every launch revalidates evidence and computes the budget before unlocking credentials. `mdlgo run PROFILE MODEL --context discovered` is session-only. `mdlgo context set PROFILE reset` clears overrides even if evidence is stale. No automatic extended mode; missing or conflicting evidence refuses dynamic configuration.

Kimi API inventory and Messages eligibility are distinct. OpenRouter non-native tool-capable models are candidates, not runtime-certified. Discovery introduces no extra inference or credential use.
