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
  <a href="https://github.com/yu-min/mdlgo/releases/tag/v0.1.0-beta.1">下載 Beta.1</a> · <a href="#快速開始">快速開始</a> · <a href="docs/RELEASE-PROVENANCE.md">發布來源驗證</a>
</p>

MDLGo 是以 Go 開發的輕量、安全導向 CLI，負責在啟動 Claude Code 前選擇 AI 模型供應商與模型，管理套餐、模型設定、加密 API 憑證及公開模型生命週期通知。Claude Code 直接連線所選供應商；MDLGo 不代理推理流量，也不檢查會話內容。

> **第一個公開 Beta 測試版。** 適用於受控測試，並非正式環境認證。實際帳號資格、模型推論及 macOS AMD64 原生執行尚未驗證。詳見[驗收](docs/VALIDATION.md)。

## 主要功能

- 短指令、純文字編號選單、Profile 專屬別名及 Bash/Zsh 補全（已有原生 macOS Zsh 測試紀錄）。
- 內建區域及套餐獨立模板：Anthropic、GLM/Z.ai、MiniMax、Kimi、Xiaomi MiMo、火山方舟、DeepSeek、Qwen、OpenRouter 及自訂端點。模型資格須以實際帳號與套餐為準。
- 新憑證採 Argon2id（64 MiB、3 次迭代、4 lanes）與 AES-256-GCM，驗證 Profile、供應商、套餐、端點及認證方式綁定；每筆憑證獨立解鎖密碼，亦支援臨時 Key。
- 供應商、模型策略、模型目錄與生命週期來源 Registry 分離，公開觀測資料不自動修改憑證、端點、模型或計費套餐。
- 新模型、下線公告、30/14/7/1 天提醒、歷史紀錄與 Claude Code 更新提示；不自動安裝或遷移模型。
- 不代理、不常駐、不注入 Hooks、不蒐集工具遙測、不額外發出推理請求、不檢查會話。

## 環境與安裝

Claude Code 需另行安裝。目標平台為 Linux/macOS AMD64、ARM64；Linux AMD64/ARM64 及 macOS ARM64 已有原生 CI 紀錄；macOS AMD64 僅交叉編譯。請使用非 root 帳號。

### 安裝已發布的執行檔（建議）

從正式 Release 下載[四平台套件](https://github.com/yu-min/mdlgo/releases/download/v0.1.0-beta.1/mdlgo-0.1.0-beta.1-candidate.tar.gz)與 [SHA-256 校驗檔](https://github.com/yu-min/mdlgo/releases/download/v0.1.0-beta.1/mdlgo-0.1.0-beta.1-candidate.tar.gz.sha256)，先在兩個檔案所在目錄驗證外層套件：

```sh
# 在兩個下載檔案所在目錄執行
if command -v sha256sum >/dev/null 2>&1; then
  sha256sum -c mdlgo-0.1.0-beta.1-candidate.tar.gz.sha256
else
  shasum -a 256 -c mdlgo-0.1.0-beta.1-candidate.tar.gz.sha256
fi
```

僅在校驗成功後解壓及安裝。安裝器會驗證平台執行檔的雜湊，拒絕 root 或既有同名指令，安裝至 `~/.local/bin`：

```sh
tar -xzf mdlgo-0.1.0-beta.1-candidate.tar.gz
cd mdlgo-beta1-bundle
sh install.sh
export PATH="$HOME/.local/bin:$PATH"
mdlgo version
```

預期版本為 `0.1.0-beta.1`。SHA-256 驗證完整性，不代表發布者簽章；詳見[發布來源驗證](docs/RELEASE-PROVENANCE.md)。校驗失敗時請勿安裝。

### 從原始碼建置（選用）

從原始碼建置時，請使用已審核的 Go 1.27.5 工具鏈。標準上游 vendor 支援離線建置；使用前仍須審查相依套件與工具鏈相容性。

```sh
go version
go test -mod=vendor ./...
go vet -mod=vendor ./...
CGO_ENABLED=0 go build -mod=vendor -trimpath -ldflags='-s -w' -o mdlgo .
mkdir -p "$HOME/.local/bin"
command -v mdlgo || true
# 僅在目標及 PATH 無同名指令時安裝
if [ ! -e "$HOME/.local/bin/mdlgo" ] && [ ! -L "$HOME/.local/bin/mdlgo" ] && ! command -v mdlgo >/dev/null 2>&1; then
  install -m 755 ./mdlgo "$HOME/.local/bin/mdlgo"
fi
export PATH="$HOME/.local/bin:$PATH"
mdlgo version
```

正式執行檔套件通過上述外層校驗後，請在解壓目錄內執行 `sh install.sh`。安裝器自動辨識作業系統及 CPU（`sh install.sh --print-target` 可顯示目標）、驗證 SHA-256，拒絕 root 及同名指令，並安裝至 `~/.local/bin`。SHA-256 不是發布者簽章；原始碼中的 `install.sh` 不能單獨取代完整執行檔套件。

安全升級使用經可信管道驗證的新套件執行 `sh install.sh --upgrade CURRENT_SHA256`。回滾須從先前已驗證的套件執行 `sh install.sh --rollback CURRENT_SHA256`，其清單須符合備份執行檔。`sh install.sh --uninstall CURRENT_SHA256` 僅移除執行檔，保留配置、Vault 及備份。操作具有互斥鎖，但不保證抵禦同一使用者權限下的惡意檔案競態。

## 快速開始

```sh
mdlgo init
mdlgo providers
mdlgo add                     # 引導選擇供應商／區域／套餐
mdlgo add ark                 # 僅火山個人 Coding Plan
mdlgo add kimi                # Kimi Code
mdlgo onboarding status
mdlgo onboarding fix          # 僅在需要時明確授權修改單一欄位
mdlgo ark flash               # deepseek-v4.1-flash[1m]
mdlgo ark glm                 # glm-5.4[1m]
mdlgo kimi
mdlgo pick                    # 編號選單
mdlgo run official            # Anthropic 原生認證
```

新增時先確認精確端點及套餐，再以隱藏式輸入設定 API Key 與解鎖密碼。不要把憑證放在命令、Issue 或 Repository。`mimo` 是按量 API，中國 Token Plan 請用 `mimo-plan-cn`；`glm` 是中國 Coding Plan，`glm-global` 是 Z.ai，`minimax` 是中國訂閱模板。`ark-agent` 與 `ark`/`ark-coding` 不同。實際計費資格以供應商控制台為準；部分 API 與訂閱共用端點，工具無法判定 Key 的實際權益。

## 日常操作

| 指令 | 用途 |
|---|---|
| `mdlgo list` / `mdlgo show ark` | 查看 Profile 與非秘密設定 |
| `mdlgo models ark` | 查看模型目錄及別名 |
| `mdlgo alias set ark daily flash` | 建立 Profile 專屬模型別名 |
| `mdlgo ark daily` | 使用別名啟動 |
| `mdlgo alias list ark` / `mdlgo alias del ark daily` | 管理別名 |
| `mdlgo del ark` / `mdlgo key del ark` | 刪除設定及本機憑證／僅刪除憑證（仍相容 `remove`） |
| `mdlgo model set ark flash` / `mdlgo use ark` / `mdlgo run` | 儲存及啟動預設配置 |
| `mdlgo model map ark haiku 'glm-5.3-flash[1m]'` | 設定指定模型角色 |
| `mdlgo models verify ark flash` | 離線配置檢查，不是帳號或推理測試 |
| `mdlgo doctor` | 本地診斷 |
| `mdlgo key rotate ark` / `mdlgo key upgrade ark` | 輪替憑證或明確升級既有 MDLGo PBKDF2 記錄 |
| `mdlgo onboarding restore` | 關閉 Claude Code 後復原 Onboarding 原欄位 |

Bash：`source <(mdlgo completion bash)`

Zsh：先執行 `autoload -Uz compinit; compinit`，再執行 `source <(mdlgo completion zsh)`。

補全為選用、唯讀功能，不修改 Shell 啟動檔。`mdlgo add` 可選憑證模式；臨時憑證 Profile 需以 `mdlgo run ID --ephemeral` 啟動，不持久化 API Key。

## 上下文窗口切換

不指定 `--context` 即沿用已儲存的配置。啟動時指定 Context／Compact 只影響本次 Session；如需預覽或永久儲存，請使用：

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

`default` 選擇已審查的標準／無後綴模式，並非已儲存的 Profile 預設；若供應商未公布標準窗口，不強制注入數值。`max` 選擇已審查的最大本地配置，不等於精確的服務端上限。`1m` 僅適用於已有長上下文策略的模型。通用自訂預算採十進位 K/M（`512k` = 512000）；Kimi Code 的 `256k` 特指官方 262144 Token 套餐配置。Kimi Code 的 `max`／`1m` 依官方接入文件將 Context／Compact 同時設為 1048576，須明確確認會員資格，且不允許兩個數值不匹配。Claude Code 版本可能採用不同解讀或限制，尚未實機驗證。

`--compact` 是獨立的本地自動壓縮窗口，不是服務端上下文或計費限制。支援時，可在已審查的預算內選擇 100000 至 1000000 Token；`--compact default` 恢復所選模式的政策。其他模板已有本地預算時，只允許保守降低壓縮窗口，不根據未知或參考規格擴展長上下文。已支援長上下文的模型選擇超過 200000 的自訂預算時，會加入 `[1m]` 並設定較小的本地窗口；後綴可能優先於本地 Context 設定。請依實際 Claude Code 版本及套餐確認。較小窗口可能更頻繁壓縮，長上下文或延續會話可能增加正常使用額度；MDLGo 不新增推理請求、不檢查會話。

`pick` 只在存在內建政策且角色映射相容時提供本次 Session 的上下文選單。`context set` 僅儲存 MDLGo 自己的 Profile；`context preview` 與補全不解鎖 Vault 或連網。Anthropic 原生模式維持 Claude Code 自身控制；動態、未知或僅有參考值的模型不推導切換策略。可執行 Context Policy 與簽章顯示規格完全分離。詳見[上下文政策設計](docs/CONTEXT-POLICY.md)。

<!-- MODEL-CATALOG:BEGIN -->
## 各供應商與模型規格

下表由內建模型目錄及模型政策自動產生，K/M 沿用供應商公告單位；只有官方明示時才記錄精確 Token 數。參考值尚未重新核對指定套餐，不代表帳號權益或推理驗證。最大輸出與輸入共用上下文預算。`mdlgo models PRESET` 可查看輸入模態、套餐限制及核對日期。配置 Context／自動壓縮為模板預設政策，非每個替代模型的實際配置。未知不代表零。手動安裝的簽章規格僅影響 CLI 顯示，不反映在靜態文件。

| 模板 | 模型 ID | 上下文 | 供應商標準窗口 | 上下文模式 | 最大輸入 | 最大輸出 | 配置 Context | 自動壓縮 | 證據 | 來源 | 切換政策 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `ark-coding` | `ark-code-latest` | 動態 | — | — | 未知 | 動態 | — | — | bundled-spec 2026-12-14 | [doc](https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh) | — |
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
| `official` | 未指定固定模型，依選擇而定。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `anthropic-api` | 未指定固定模型，依選擇而定。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `glm-cn` | `glm-5.3-flash` | 1M （參考） | — | — | 未知 | 128K （參考） | 1000000 | 512000 | prior-model-reference | [doc](https://zcode.z.ai/cn/docs/configuration) | — |
| `glm-cn` | `glm-5.4` | 1M （參考） | — | — | 未知 | 128K （參考） | 1000000 | 512000 | prior-model-reference | [doc](https://zcode.z.ai/cn/docs/configuration) | — |
| `glm-global` | `glm-5.3-flash` | 1M （參考） | — | — | 未知 | 128K （參考） | 1000000 | 1000000 | prior-model-reference | [doc](https://docs.z.ai/devpack/tool/claude) | — |
| `glm-global` | `glm-5.4` | 1M （參考） | — | — | 未知 | 128K （參考） | 1000000 | 1000000 | prior-model-reference | [doc](https://docs.z.ai/devpack/tool/claude) | — |
| `minimax-cn` | `MiniMax-M4` | 1M （參考） | — | — | 未知 | 256K （參考） | — | 524288 | prior-model-reference | [doc](https://platform.minimax.cn/docs/m-plan/claude-code) | — |
| `minimax-global` | `MiniMax-M4` | 1M （參考） | — | — | 未知 | 256K （參考） | — | 524288 | prior-model-reference | [doc](https://platform.minimax.io/docs/m-plan/claude-code) | — |
| `kimi-api` | `kimi-k3.1-pro` | 1M | — | — | 未知 | 未知 | — | 1000000 | official-doc 2026-12-14 | [doc](https://platform.kimi.ai/) | — |
| `kimi-code` | `k3.1-pro` | 256K／最高 1M | 262144 | default, max, 256k, 1m | 未知 | 未知 | 262144 | — | official-doc 2026-12-14 | [doc](https://www.kimi.com/code/docs/en/third-party-tools/claude-code.html) | [doc](https://www.kimi.com/code/docs/en/third-party-tools/claude-code.html) |
| `mimo-api` | `mimo-v2.6-pro` | 1M | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 未知 | — | — | official-model-spec 2026-12-14 | [doc](https://mimo.mi.com/platform/docs/updates/model) | [doc](https://mimo.mi.com/docs/integration/claudecode) |
| `mimo-plan-cn` | `mimo-v2.6-pro` | 1M （模型規格） | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 未知 | — | — | official-plan-guide 2026-12-14 | [doc](https://mimo.mi.com/docs/zh-CN/tokenplan/integration/opencode) | [doc](https://mimo.mi.com/docs/zh-CN/tokenplan/integration/claudecode) |
| `deepseek` | `deepseek-flash` | 1M | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 384K | — | 786432 | official-doc 2026-12-14 | [doc](https://api-docs.deepseek.com/zh-cn/quick_start/pricing/) | [doc](https://api-docs.deepseek.com/quick_start/agent_integrations/claude_code/) |
| `deepseek` | `deepseek-v4-pro` | 1M | — | default, max, 128k, 200k, 256k, 512k, 1m | 未知 | 384K | — | 786432 | official-doc 2026-12-14 | [doc](https://api-docs.deepseek.com/zh-cn/quick_start/pricing/) | [doc](https://api-docs.deepseek.com/quick_start/agent_integrations/claude_code/) |
| `qwen-api` | 未指定固定模型，依選擇而定。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `qwen-plan` | 未指定固定模型，依選擇而定。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `qwen-global` | 未指定固定模型，依選擇而定。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `qwen-token-sg` | 未指定固定模型，依選擇而定。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `ark-api` | 未指定固定模型，依選擇而定。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `ark-coding-team` | `ark-code-latest` | 動態 | — | — | 未知 | 動態 | — | — | configured-default | [doc](https://docs.volcengine.com/docs/ark/coding-plan-enterprise-ai-claude-code?lang=zh) | — |
| `ark-agent` | `ark-code-latest` | 動態 | — | — | 未知 | 動態 | — | — | configured-default | [doc](https://docs.volcengine.com/docs/ark/agent-plan-personal-claude-code?lang=zh) | — |
| `ark-agent-team` | `ark-code-latest` | 動態 | — | — | 未知 | 動態 | — | — | configured-default | [doc](https://docs.volcengine.com/docs/ark/agent-plan-enterprise-claude-code?lang=zh) | — |
| `openrouter` | 未指定固定模型，依選擇而定。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `custom` | 未指定固定模型，依選擇而定。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |
| `mimo-plan` | `mimo-v2.6-pro` | 未知 | — | — | 未知 | 未知 | — | — | configured-default | [doc](https://mimo.mi.com/docs/en-US/quick-start/faq/api-integration) | — |
| `glm-cn-api` | `glm-5.3-flash` | 1M （參考） | — | — | 未知 | 128K （參考） | 1000000 | — | prior-model-reference | [doc](https://zcode.z.ai/cn/docs/configuration) | — |
| `glm-cn-api` | `glm-5.4` | 1M （參考） | — | — | 未知 | 128K （參考） | 1000000 | — | prior-model-reference | [doc](https://zcode.z.ai/cn/docs/configuration) | — |
| `glm-global-api` | `glm-5.3-flash` | 1M （參考） | — | — | 未知 | 128K （參考） | 1000000 | 1000000 | prior-model-reference | [doc](https://docs.z.ai/devpack/tool/claude) | — |
| `glm-global-api` | `glm-5.4` | 1M （參考） | — | — | 未知 | 128K （參考） | 1000000 | 1000000 | prior-model-reference | [doc](https://docs.z.ai/devpack/tool/claude) | — |
| `minimax-cn-api` | `MiniMax-M4` | 1M （參考） | — | — | 未知 | 256K （參考） | — | 524288 | prior-model-reference | [doc](https://platform.minimax.cn/docs/m-plan/claude-code) | — |
| `minimax-global-api` | `MiniMax-M4` | 1M （參考） | — | — | 未知 | 256K （參考） | — | 524288 | prior-model-reference | [doc](https://platform.minimax.io/docs/m-plan/claude-code) | — |
| `qwen-api-sg` | 未指定固定模型，依選擇而定。 | 未知 | — | — | 未知 | 未知 | — | — | — | — | — |

<!-- MODEL-CATALOG:END -->

## 模型與 Claude Code 更新通知

```sh
mdlgo models check            # 已配置第三方 Profile
mdlgo models check ark
mdlgo models sources          # 驗收全部 39 個公開來源，不需憑證
mdlgo models status
mdlgo models history ark
mdlgo update-check
MDLGO_UPDATE_CHANNEL=stable mdlgo update-check
mdlgo ark flash --no-model-check --no-update-check
```

啟動前預設檢查，並在解鎖憑證前完成。成功結果快取 6 小時，失敗退避 15 分鐘。模型檢查針對所選 Profile。公開文件可能不完整或改版；模型未出現在清單並不等於正式下線。通知區分清單變更、明確公告、已達日期及確認狀態。大部分來源第一次成功查詢建立基線。工具不自動替換模型、不在未執行時背景檢查。npm 發布版本僅供參考，可能與其他 Claude Code 安裝渠道不同。

離線啟動可同時設定 `MDLGO_NO_MODEL_CHECK=1` 與 `MDLGO_NO_UPDATE_CHECK=1`；明確手動查詢仍會連網。MDLGo 不發送推理或帳號請求；正常 Claude Code 使用仍可能產生費用或消耗套餐額度。


獨立模型規格更新（離線、明確核准）：`mdlgo models catalog export`、`mdlgo models catalog verify FILE SHA256-FINGERPRINT`、`mdlgo models catalog install FILE SHA256-FINGERPRINT`。簽署者指紋須由獨立可信管道取得；本工具不預置發布者公鑰或遠端更新服務。安裝顯示規格差異並拒絕正常流程中的版本回滾與簽署者變更，不改動供應商、政策、別名、生命週期狀態、模型 ID 或憑證。詳見 [簽章目錄協定](docs/SIGNED-CATALOG.md)。

使用 `mdlgo models catalog history` 及 `mdlgo models catalog rollback SEQUENCE` 明確切換歷史簽署顯示版本；最高接受序號不降低。自訂模型資訊使用 `mdlgo model add ID MODEL --context N --output N`、`model update`、`model list`、`model del`、`model history`、`model rollback ID VERSION`；使用者聲明的能力僅供顯示。

## 安全與隱私

- 私有檔案 0600、目錄 0700；設定與憑證分離、端點及套餐綁定、原子寫入。新 Vault 採 Argon2id/AES-256-GCM。密碼遺失無法復原；本地刪除不等於供應商撤銷。
- 僅將當次憑證注入 Claude Code 程序。`CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1` 與 `DISABLE_TELEMETRY=1` 預設啟用，包含官方帳號模式。可能停用部分功能及自動更新，需另行管理更新。
- MDLGo 自身 HTTP 僅允許無憑證 HTTPS GET 到內建精確網址，不跟隨 Redirect、不繼承 Proxy。此限制不約束 Claude Code 網路流量。
- 不安裝 Hooks、Plugin、MCP Server，不檢查會話。僅明確執行 Onboarding fix/restore 才修改 `hasCompletedOnboarding` 欄位；一般啟動只做唯讀預檢並移交程序控制權。
- **限制：** 同 UID 惡意程序、特權使用者、遭入侵的 Claude Code、惡意 Agent 工具或 Hooks 仍可能取得執行期憑證。端點綁定不是憑證 pinning 或 Egress Sandbox。共用 Claude Profile 的歷史會話可能在恢復時傳至不同供應商。環境變數過濾可能影響企業整合；有需要時採用 OS 層級隔離。

設定：`~/.config/mdlgo/`；加密憑證：`~/.local/share/mdlgo/vault/`。不要提交本地執行資料。完整威脅模型見 [SECURITY.md](SECURITY.md)。

## 開發與驗收

```sh
make test
make vet
make build
make compliance
make sbom
make release-gate RELEASE_DIR=/path/to/binaries
```

Beta.1 的二進位建置 Commit 已通過四組 CI：Linux AMD64/ARM64、macOS ARM64 原生執行、Zsh 補全、離線真實 Claude 執行檔檢查、動態 Context CLI E2E、簽章目錄與安裝器回歸、39/39 公開來源及原始碼與四個執行檔的已知漏洞掃描。詳見[驗收證據](docs/BETA1-ACCEPTANCE.md)及[發布來源驗證](docs/RELEASE-PROVENANCE.md)。真實供應商推論、Intel Mac 原生執行及 macOS 真實 Claude 整合尚未驗證。

參閱 [驗收報告](docs/VALIDATION.md)、[來源驗收](docs/SOURCE-VALIDATION.md)、[密碼學來源](docs/CRYPTO-PROVENANCE.md)、[授權合規](docs/LICENSE-COMPLIANCE.md)、[SBOM](sbom/) 及 [完整繁中操作手冊](docs/USER-GUIDE.zh-TW.md)。

## 授權及產品狀態

本快照的 MDLGo 自研程式碼及文件採用 [Apache License 2.0](LICENSE) 授權，詳見 [NOTICE](NOTICE)。第三方元件保留各自 BSD-3-Clause 授權及適用專利聲明，參見 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) 與 [licenses/](licenses/)。MDLGo 為獨立專案，與 Anthropic 或所列模型供應商無隸屬關係。

歡迎參閱[貢獻指南](CONTRIBUTING.md)及[安全政策](SECURITY.md)。安全問題請私下聯繫 Repository 擁有者，切勿附上真實 API Key、解鎖密碼、Vault 檔案、會話內容或私有專案資料。

[Release notes / 發布說明 / 发布说明](docs/RELEASE-NOTES.md)

動態 Context：`mdlgo context preview PROFILE discovered` 預覽有效官方資訊推導的建議；`mdlgo context set PROFILE discovered` 僅保存配置意圖。每次啟動均於解鎖憑證前重新驗證資訊及計算預算。`mdlgo run PROFILE MODEL --context discovered` 僅適用單次工作階段。`mdlgo context set PROFILE reset` 可在資訊過期時清除覆寫設定。缺少資訊或資訊矛盾時拒絕動態配置，不自動啟用 Extended Mode。

Kimi API 目錄與 Messages 資格分離；OpenRouter 非原生且支援工具的模型僅列為候選，未經實際執行驗證。模型發現不增加額外推論或憑證使用。
