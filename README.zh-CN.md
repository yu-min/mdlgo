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
  <a href="https://github.com/yu-min/mdlgo/releases/tag/v0.1.0-beta.1">下载 Beta.1</a> · <a href="#快速开始">快速开始</a> · <a href="docs/RELEASE-PROVENANCE.md">发布来源验证</a>
</p>

MDLGo 是使用 Go 开发的轻量、安全导向 CLI，在启动 Claude Code 前选择 AI 模型供应商与模型，管理套餐、模型配置、加密 API 凭证及公开模型生命周期通知。Claude Code 直接连接所选供应商；MDLGo 不代理推理流量，也不检查会话内容。

> **首个公开 Beta 测试版。** 适用于受控测试，并非生产环境认证。实际账号资格、模型推理及 macOS AMD64 原生运行尚未验证。详见[验收](docs/VALIDATION.md)。

## 主要功能

- 短命令、纯文本编号菜单、Profile 专属别名及 Bash/Zsh 补全（已有原生 macOS Zsh 测试记录）。
- 内置按区域和套餐区分的模板：Anthropic、GLM/Z.ai、MiniMax、Kimi、小米 MiMo、火山方舟、DeepSeek、通义千问、OpenRouter 及自定义端点。模型资格以实际账号和套餐为准。
- 新凭证采用 Argon2id（64 MiB、3 次迭代、4 lanes）与 AES-256-GCM，验证 Profile、供应商、套餐、端点及认证方式绑定；每条凭证独立解锁口令，也支持临时 Key。
- 供应商、模型策略、模型目录与生命周期来源 Registry 分离，公开观测数据不会自动修改凭证、端点、模型或计费套餐。
- 新模型、下线公告、30/14/7/1 天提醒、历史记录及 Claude Code 更新提示；不自动安装或迁移模型。
- 无代理、无常驻进程、无 Hooks 注入、无工具遥测、无额外推理请求、不检查会话。

## 环境与安装

Claude Code 需要单独安装。目标平台为 Linux/macOS AMD64、ARM64；Linux AMD64/ARM64 与 macOS ARM64 已通过原生 CI 验收；macOS AMD64 仅交叉编译。请使用非 root 账号。

### 安装已发布的可执行文件（推荐）

从正式 Release 下载[四平台安装包](https://github.com/yu-min/mdlgo/releases/download/v0.1.0-beta.1/mdlgo-0.1.0-beta.1-candidate.tar.gz)和 [SHA-256 校验文件](https://github.com/yu-min/mdlgo/releases/download/v0.1.0-beta.1/mdlgo-0.1.0-beta.1-candidate.tar.gz.sha256)，先在两个文件所在目录验证外层安装包：

```sh
# 在两个下载文件所在目录执行
if command -v sha256sum >/dev/null 2>&1; then
  sha256sum -c mdlgo-0.1.0-beta.1-candidate.tar.gz.sha256
else
  shasum -a 256 -c mdlgo-0.1.0-beta.1-candidate.tar.gz.sha256
fi
```

仅在校验成功后解压和安装。安装器验证平台可执行文件哈希，拒绝 root 或已有同名命令，安装到 `~/.local/bin`：

```sh
tar -xzf mdlgo-0.1.0-beta.1-candidate.tar.gz
cd mdlgo-beta1-bundle
sh install.sh
export PATH="$HOME/.local/bin:$PATH"
mdlgo version
```

预期版本为 `0.1.0-beta.1`。SHA-256 验证完整性，不代表发布者签名；详见[发布来源验证](docs/RELEASE-PROVENANCE.md)。校验失败时请勿安装。

### 从源代码构建（可选）

从源代码构建时，请使用已审核的 Go 1.27.5 工具链。标准上游 vendor 支持离线构建；使用前仍需审查依赖和工具链兼容性。

```sh
go version
go test -mod=vendor ./...
go vet -mod=vendor ./...
CGO_ENABLED=0 go build -mod=vendor -trimpath -ldflags='-s -w' -o mdlgo .
mkdir -p "$HOME/.local/bin"
command -v mdlgo || true
# 仅在目标路径及 PATH 中没有同名命令时安装
if [ ! -e "$HOME/.local/bin/mdlgo" ] && [ ! -L "$HOME/.local/bin/mdlgo" ] && ! command -v mdlgo >/dev/null 2>&1; then
  install -m 755 ./mdlgo "$HOME/.local/bin/mdlgo"
fi
export PATH="$HOME/.local/bin:$PATH"
mdlgo version
```

正式可执行文件包通过上述外层校验后，请在解压目录内运行 `sh install.sh`。安装器自动识别操作系统和 CPU（`sh install.sh --print-target` 可显示目标）、验证 SHA-256，拒绝 root 及同名命令，并安装到 `~/.local/bin`。SHA-256 不是发布者签名；源码中的 `install.sh` 不能单独替代完整二进制包。

安全升级使用经可信渠道验证的新包执行 `sh install.sh --upgrade CURRENT_SHA256`。回滚须从先前已验证的包执行 `sh install.sh --rollback CURRENT_SHA256`，其清单须匹配备份文件。`sh install.sh --uninstall CURRENT_SHA256` 仅移除可执行文件，保留配置、Vault 和备份。操作具有互斥锁，但不保证抵御同一用户权限下的恶意文件竞态。

## 快速开始

```sh
mdlgo init
mdlgo providers
mdlgo add                     # 引导选择供应商／区域／套餐
mdlgo add ark                 # 仅火山个人 Coding Plan
mdlgo add kimi                # Kimi Code
mdlgo onboarding status
mdlgo onboarding fix          # 仅在需要时明确授权修改单个字段
mdlgo ark flash               # deepseek-v4.1-flash[1m]
mdlgo ark glm                 # glm-5.4[1m]
mdlgo kimi
mdlgo pick                    # 编号菜单
mdlgo run official            # Anthropic 原生认证
```

新增时先确认准确的端点及套餐，再通过隐藏输入设置 API Key 和解锁口令。不要将凭证放入命令、Issue 或 Repository。`mimo` 是按量 API，中国 Token Plan 请使用 `mimo-plan-cn`；`glm` 是中国 Coding Plan，`glm-global` 是 Z.ai，`minimax` 是中国订阅模板。`ark-agent` 与 `ark`/`ark-coding` 不同。实际计费资格以供应商控制台为准；部分 API 与订阅共用端点，工具无法判断 Key 的实际权益。

## 日常操作

| 命令 | 用途 |
|---|---|
| `mdlgo list` / `mdlgo show ark` | 查看 Profile 和非秘密配置 |
| `mdlgo models ark` | 查看模型目录及别名 |
| `mdlgo alias set ark daily flash` | 创建 Profile 专属模型别名 |
| `mdlgo ark daily` | 使用别名启动 |
| `mdlgo alias list ark` / `mdlgo alias del ark daily` | 管理别名 |
| `mdlgo del ark` / `mdlgo key del ark` | 删除配置及本地凭证／仅删除凭证（仍兼容 `remove`） |
| `mdlgo model set ark flash` / `mdlgo use ark` / `mdlgo run` | 保存及启动默认配置 |
| `mdlgo model map ark haiku 'glm-5.3-flash[1m]'` | 设置指定模型角色 |
| `mdlgo models verify ark flash` | 离线配置检查，不是账号或推理测试 |
| `mdlgo doctor` | 本地诊断 |
| `mdlgo key rotate ark` / `mdlgo key upgrade ark` | 轮换凭证或明确升级已有 MDLGo PBKDF2 记录 |
| `mdlgo onboarding restore` | 关闭 Claude Code 后恢复 Onboarding 原字段 |

Bash：`source <(mdlgo completion bash)`

Zsh：先运行 `autoload -Uz compinit; compinit`，再运行 `source <(mdlgo completion zsh)`。

补全为可选、只读功能，不修改 Shell 启动文件。`mdlgo add` 可选择凭证模式；临时凭证 Profile 需要通过 `mdlgo run ID --ephemeral` 启动，不持久化 API Key。

## 上下文窗口切换

不指定 `--context` 即沿用已保存的配置。启动时指定 Context／Compact 仅影响本次 Session；如需预览或永久保存，请使用：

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

`default` 选择已审查的标准／无后缀模式，并非已保存的 Profile 默认配置；若供应商未公布标准窗口，不强制注入数值。`max` 选择已审查的最大本地配置，不等同于精确的服务端上限。`1m` 仅适用于已有长上下文策略的模型。通用自定义预算采用十进制 K/M（`512k` = 512000）；Kimi Code 的 `256k` 特指官方 262144 Token 套餐配置。Kimi Code 的 `max`／`1m` 按官方接入文档将 Context／Compact 同时设为 1048576，须明确确认会员资格，且不允许两个数值不匹配。Claude Code 版本可能采用不同解释或限制，尚未实机验证。

`--compact` 是独立的本地自动压缩窗口，不是服务端上下文或计费限制。支持时，可在已审查的预算内选择 100000 至 1000000 Token；`--compact default` 恢复所选模式的策略。其他模板已有本地预算时，只允许保守降低压缩窗口，不根据未知或参考规格扩展长上下文。已支持长上下文的模型选择超过 200000 的自定义预算时，会加入 `[1m]` 并设置较小的本地窗口；后缀可能优先于本地 Context 设置。请按实际 Claude Code 版本及套餐确认。较小窗口可能更频繁压缩，长上下文或继续会话可能增加正常使用额度；MDLGo 不新增推理请求、不检查会话。

`pick` 仅在存在内置策略且角色映射兼容时提供本次 Session 的上下文菜单。`context set` 仅保存 MDLGo 自己的 Profile；`context preview` 与补全不解锁 Vault 或联网。Anthropic 原生模式保留 Claude Code 自身控制；动态、未知或仅有参考值的模型不推导切换策略。可执行 Context Policy 与签名展示规格完全分离。详见[上下文策略设计](docs/CONTEXT-POLICY.md)。

<!-- MODEL-CATALOG:BEGIN -->
## 各供应商与模型规格

下表由内置模型目录及模型策略自动生成，K/M 沿用供应商公告单位；仅在官方明确提供时记录精确 Token 数。参考值尚未重新核对指定套餐，不代表账号权益或推理验证。最大输出与输入共用上下文预算。`mdlgo models PRESET` 可查看输入模态、套餐限制及核对日期。配置 Context／自动压缩为模板默认策略，并非每个替代模型的实际配置。未知不代表零。手动安装的签名规格仅影响 CLI 显示，不反映在静态文档中。

| 模板 | 模型 ID | 上下文 | 供应商标准窗口 | 上下文模式 | 最大输入 | 最大输出 | 配置 Context | 自动压缩 | 证据 | 来源 | 切换策略 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `ark-coding` | `ark-code-latest` | 动态 | — | — | 未知 | 动态 | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | — |
| `ark-coding` | `doubao-seed-evolving` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 256K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `doubao-seed-2.1-pro` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 256K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `doubao-seed-2.1-lite` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 256K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `doubao-seed-2.0-mini` | 256K | — | default, max, 128k, 200k, 256k | 未知 | 128K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `glm-5.4` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 128K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `glm-5.3-flash` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 128K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `glm-5.3` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 128K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `deepseek-v4.1-flash` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 384K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `deepseek-v4.1-flash-economy` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 384K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `deepseek-v4-flash` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 384K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `deepseek-v4-pro` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 384K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `kimi-k3.1-pro` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 1024K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `ark-coding` | `kimi-k2.8-preview` | 1024K | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 128K | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh) |
| `official` | 未指定固定模型，取决于所选模型。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `anthropic-api` | 未指定固定模型，取决于所选模型。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `glm-cn` | `glm-5.3-flash` | 1M （参考） | — | — | 未知 | 128K （参考） | 1000000 | 512000 | prior-model-reference | [doc](https://zcode.z.ai/cn/docs/configuration) | — |
| `glm-cn` | `glm-5.4` | 1M （参考） | — | — | 未知 | 128K （参考） | 1000000 | 512000 | prior-model-reference | [doc](https://zcode.z.ai/cn/docs/configuration) | — |
| `glm-global` | `glm-5.3-flash` | 1M （参考） | — | — | 未知 | 128K （参考） | 1000000 | 1000000 | prior-model-reference | [doc](https://docs.z.ai/devpack/tool/claude) | — |
| `glm-global` | `glm-5.4` | 1M （参考） | — | — | 未知 | 128K （参考） | 1000000 | 1000000 | prior-model-reference | [doc](https://docs.z.ai/devpack/tool/claude) | — |
| `minimax-cn` | `MiniMax-M4` | 1M （参考） | — | — | 未知 | 256K （参考） | — | 524288 | prior-model-reference | [doc](https://platform.minimax.cn/docs/m-plan/claude-code) | — |
| `minimax-global` | `MiniMax-M4` | 1M （参考） | — | — | 未知 | 256K （参考） | — | 524288 | prior-model-reference | [doc](https://platform.minimax.io/docs/m-plan/claude-code) | — |
| `kimi-api` | `kimi-k3.1-pro` | 1M | — | — | 未知 | 未知 | — | 1000000 | official-doc 2026-12-14 | [doc](https://platform.kimi.ai/) | — |
| `kimi-code` | `k3.1-pro` | 256K／最高 1M | 262144 | default, max, 256k, 1m | 未知 | 未知 | 262144 | — | official-doc 2026-12-14 | [doc](https://www.kimi.com/code/docs/en/third-party-tools/claude-code.html) | [doc](https://www.kimi.com/code/docs/en/third-party-tools/claude-code.html) |
| `mimo-api` | `mimo-v2.6-pro` | 1M | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 未知 | — | — | official-model-spec 2026-12-14 | [doc](https://mimo.mi.com/platform/docs/updates/model) | [doc](https://mimo.mi.com/docs/integration/claudecode) |
| `mimo-plan-cn` | `mimo-v2.6-pro` | 1M （模型规格） | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 未知 | — | — | official-plan-guide 2026-12-14 | [doc](https://mimo.mi.com/docs/zh-CN/tokenplan/integration/opencode) | [doc](https://mimo.mi.com/docs/zh-CN/tokenplan/integration/claudecode) |
| `deepseek` | `deepseek-flash` | 1M | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 384K | — | 786432 | official-doc 2026-12-14 | [doc](https://api-docs.deepseek.com/zh-cn/quick_start/pricing/) | [doc](https://api-docs.deepseek.com/quick_start/agent_integrations/claude_code/) |
| `deepseek` | `deepseek-v4-pro` | 1M | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 384K | — | 786432 | official-doc 2026-12-14 | [doc](https://api-docs.deepseek.com/zh-cn/quick_start/pricing/) | [doc](https://api-docs.deepseek.com/quick_start/agent_integrations/claude_code/) |
| `qwen-api` | 未指定固定模型，取决于所选模型。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `qwen-plan` | 未指定固定模型，取决于所选模型。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `qwen-global` | 未指定固定模型，取决于所选模型。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `qwen-token-sg` | 未指定固定模型，取决于所选模型。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `ark-api` | 未指定固定模型，取决于所选模型。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `ark-coding-team` | `ark-code-latest` | 动态 | — | — | 未知 | 动态 | — | — | configured-default | [doc](https://docs.volcengine.com/docs/ark/coding-plan-enterprise-ai-claude-code?lang=zh) | — |
| `ark-agent` | `ark-code-latest` | 动态 | — | — | 未知 | 动态 | — | — | configured-default | [doc](https://docs.volcengine.com/docs/ark/agent-plan-personal-claude-code?lang=zh) | — |
| `ark-agent-team` | `ark-code-latest` | 动态 | — | — | 未知 | 动态 | — | — | configured-default | [doc](https://docs.volcengine.com/docs/ark/agent-plan-enterprise-claude-code?lang=zh) | — |
| `openrouter` | 未指定固定模型，取决于所选模型。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `custom` | 未指定固定模型，取决于所选模型。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `mimo-plan` | `mimo-v2.6-pro` | 未知 | — | — | 未知 | 未知 | — | — | configured-default | [doc](https://mimo.mi.com/docs/en-US/quick-start/faq/api-integration) | — |
| `glm-cn-api` | `glm-5.3-flash` | 1M （参考） | — | — | 未知 | 128K （参考） | 1000000 | — | prior-model-reference | [doc](https://zcode.z.ai/cn/docs/configuration) | — |
| `glm-cn-api` | `glm-5.4` | 1M （参考） | — | — | 未知 | 128K （参考） | 1000000 | — | prior-model-reference | [doc](https://zcode.z.ai/cn/docs/configuration) | — |
| `glm-global-api` | `glm-5.3-flash` | 1M （参考） | — | — | 未知 | 128K （参考） | 1000000 | 1000000 | prior-model-reference | [doc](https://docs.z.ai/devpack/tool/claude) | — |
| `glm-global-api` | `glm-5.4` | 1M （参考） | — | — | 未知 | 128K （参考） | 1000000 | 1000000 | prior-model-reference | [doc](https://docs.z.ai/devpack/tool/claude) | — |
| `minimax-cn-api` | `MiniMax-M4` | 1M （参考） | — | — | 未知 | 256K （参考） | — | 524288 | prior-model-reference | [doc](https://platform.minimax.cn/docs/m-plan/claude-code) | — |
| `minimax-global-api` | `MiniMax-M4` | 1M （参考） | — | — | 未知 | 256K （参考） | — | 524288 | prior-model-reference | [doc](https://platform.minimax.io/docs/m-plan/claude-code) | — |
| `qwen-api-sg` | 未指定固定模型，取决于所选模型。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |

<!-- MODEL-CATALOG:END -->

## 模型与 Claude Code 更新通知

```sh
mdlgo models check            # 已配置的第三方 Profile
mdlgo models check ark
mdlgo models sources          # 验收全部 39 个公开来源，无需凭证
mdlgo models status
mdlgo models history ark
mdlgo update-check
MDLGO_UPDATE_CHANNEL=stable mdlgo update-check
mdlgo ark flash --no-model-check --no-update-check
```

启动前默认检查，并在解锁凭证之前完成。成功结果缓存 6 小时，失败退避 15 分钟。模型检查针对所选 Profile。公开文档可能不完整或改版；模型未出现在清单中并不等于正式下线。通知区分清单变更、明确公告、已到日期及确认状态。大部分来源首次成功查询建立基线。工具不会自动替换模型，未运行时不进行后台检查。npm 发布版本仅供参考，可能与其他 Claude Code 安装渠道不同。

离线启动可同时设置 `MDLGO_NO_MODEL_CHECK=1` 与 `MDLGO_NO_UPDATE_CHECK=1`；明确手动查询仍会联网。MDLGo 不发送推理或账号请求；正常 Claude Code 使用仍可能产生费用或消耗套餐额度。


独立模型规格更新（离线、明确批准）：`mdlgo models catalog export`、`mdlgo models catalog verify FILE SHA256-FINGERPRINT`、`mdlgo models catalog install FILE SHA256-FINGERPRINT`。签名者指纹须通过独立可信渠道取得；本工具不预置发布者公钥或远程更新服务。安装展示规格差异并拒绝正常流程中的版本回滚及签名者变更，不修改供应商、策略、别名、生命周期状态、模型 ID 或凭证。详见 [签名目录协议](docs/SIGNED-CATALOG.md)。

使用 `mdlgo models catalog history` 和 `mdlgo models catalog rollback SEQUENCE` 明确切换历史签名显示版本；最高接受序号不降低。自定义模型信息使用 `mdlgo model add ID MODEL --context N --output N`、`model update`、`model list`、`model del`、`model history`、`model rollback ID VERSION`；用户声明的能力仅供展示。

## 安全与隐私

- 私有文件 0600、目录 0700；配置与凭证分离、端点及套餐绑定、原子写入。新 Vault 采用 Argon2id/AES-256-GCM。口令丢失无法恢复；本地删除不等于供应商撤销。
- 仅将当前凭证注入 Claude Code 进程。`CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1` 与 `DISABLE_TELEMETRY=1` 默认启用，包括官方账号模式。可能停用部分功能和自动更新，需单独管理更新。
- MDLGo 自身 HTTP 仅允许无凭证 HTTPS GET 到内置的准确 URL，不跟随 Redirect、不继承 Proxy。此限制不约束 Claude Code 网络流量。
- 不安装 Hooks、Plugin、MCP Server，不检查会话。仅明确运行 Onboarding fix/restore 才修改 `hasCompletedOnboarding` 字段；正常启动只执行只读预检并移交进程控制权。
- **限制：** 同 UID 恶意进程、特权用户、被入侵的 Claude Code、恶意 Agent 工具或 Hooks 仍可能获取运行期凭证。端点绑定不是证书 pinning 或 Egress Sandbox。共享 Claude Profile 的历史会话可能在恢复时传至不同供应商。环境变量过滤可能影响企业集成；需要时采用 OS 级隔离。

配置：`~/.config/mdlgo/`；加密凭证：`~/.local/share/mdlgo/vault/`。不要提交本地运行数据。完整威胁模型见 [SECURITY.md](SECURITY.md)。

## 开发与验收

```sh
make test
make vet
make build
make compliance
make sbom
make release-gate RELEASE_DIR=/path/to/binaries
```

Beta.1 的二进制构建 Commit 已通过四组 CI：Linux AMD64/ARM64、macOS ARM64 原生运行、Zsh 补全、离线真实 Claude 可执行文件检查、动态 Context CLI E2E、签名目录与安装器回归、39/39 公开来源及源代码与四个二进制文件的已知漏洞扫描。详见[验收证据](docs/BETA1-ACCEPTANCE.md)和[发布来源验证](docs/RELEASE-PROVENANCE.md)。真实供应商推理、Intel Mac 原生运行及 macOS 真实 Claude 集成尚未验证。

参阅 [验收报告](docs/VALIDATION.md)、[来源验收](docs/SOURCE-VALIDATION.md)、[密码学来源](docs/CRYPTO-PROVENANCE.md)、[授权合规](docs/LICENSE-COMPLIANCE.md)、[SBOM](sbom/) 及 [繁体中文详细操作手册](docs/USER-GUIDE.zh-TW.md)。

## 授权与产品状态

本快照的 MDLGo 自研代码及文档采用 [Apache License 2.0](LICENSE) 授权，详见 [NOTICE](NOTICE)。第三方组件保留各自 BSD-3-Clause 许可证及适用专利声明，参见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) 与 [licenses/](licenses/)。MDLGo 为独立项目，与 Anthropic 或所列模型供应商无隶属关系。

欢迎参阅[贡献指南](CONTRIBUTING.md)及[安全政策](SECURITY.md)。安全问题请私下联系 Repository 所有者，切勿附上真实 API Key、解锁口令、Vault 文件、会话内容或私有项目数据。

[Release notes / 發布說明 / 发布说明](docs/RELEASE-NOTES.md)

动态 Context：`mdlgo context preview PROFILE discovered` 预览有效官方信息推导的建议；`mdlgo context set PROFILE discovered` 仅保存配置意图。每次启动均在解锁凭证前重新验证信息并计算预算。`mdlgo run PROFILE MODEL --context discovered` 仅适用单次会话。`mdlgo context set PROFILE reset` 可在信息过期时清除覆盖配置。缺少信息或信息冲突时拒绝动态配置，不自动启用 Extended Mode。

Kimi API 目录与 Messages 资格分离；OpenRouter 非原生且支持工具的模型仅列为候选，未经实际运行验证。模型发现不增加额外推理或凭证使用。
