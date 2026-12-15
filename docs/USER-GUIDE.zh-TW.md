# MDLGo — Model Go

**0.1.0-beta.1 | CLI-only | Zero-proxy | Go**

此為已發布的公開 Beta 測試版，不是已完成獨立安全審計或正式商用驗收的產品。Linux AMD64/ARM64 及 macOS ARM64 已通過原生 CI；macOS AMD64 僅交叉編譯。Claude Code 必須另行安裝。本工具無常駐服務、無網路監聽埠、無遙測、不自動安裝更新，所有預設模板內建。啟動前預設檢查 Claude Code 公開 npm 發布資訊（可關閉）；MDLGo 不發出任何模型推理或帳號 API 請求；Claude Code 直接連線到所選供應商。

## 安裝（Linux／macOS）

從[正式發布頁](https://github.com/yu-min/mdlgo/releases/tag/v0.1.0-beta.1)下載執行檔套件及 SHA-256 校驗檔，依照[三語 README 安裝指引](../README.zh-TW.md)先驗證外層套件，確認成功後解壓，於套件目錄執行：

```bash
sh install.sh --print-target  # 僅顯示偵測結果（選用）
sh install.sh
export PATH="$HOME/.local/bin:$PATH"
mdlgo version
mdlgo providers
mdlgo init
```

安裝器使用 `uname -s` / `uname -m` 選擇 Linux 或 macOS 的 AMD64／ARM64 執行檔，並驗證套件內 SHA-256 後安裝至 `~/.local/bin/mdlgo`。不使用 sudo、不連網、不自動執行下載的程式。若目標已存在或 PATH 已有同名 `mdlgo`，拒絕安裝；先確認舊檔案屬於自己，再自行備份移開。SHA-256 只驗證與同套件 manifest 一致，不能證明發布者身分。

### 資料目錄

只使用 `~/.config/mdlgo` 及 `~/.local/share/mdlgo/vault`。此版本只使用 MDLGo 自身命名空間；既有 MDLGo Profile 與加密憑證可沿用，不搜尋或變更其他產品資料。

## 快速使用

```sh
mdlgo add glm
mdlgo add minimax
mdlgo add kimi
mdlgo add mimo
mdlgo add ark-coding
mdlgo add ark-agent
mdlgo add mimo-plan-cn
mdlgo add qwen-plan --model YOUR_ENTITLED_MODEL
mdlgo onboarding status
mdlgo onboarding fix              # 只有未完成初始化且同意修改時執行
mdlgo use kimi
mdlgo run
mdlgo run glm
mdlgo run ark-agent --model glm-5.4
mdlgo run official
```

### 快捷啟動與模型選單

```sh
mdlgo add ark                 # 個人 Coding Plan；不會自動改用其他套餐
mdlgo ark flash                # deepseek-v4.1-flash[1m]
mdlgo ark glm                  # glm-5.4[1m]
mdlgo ark kimi                 # kimi-k3.1-pro[1m]
mdlgo ark auto                 # ark-code-latest
mdlgo models ark              # 完整模型及短別名
mdlgo pick                    # 純文字編號選單；0/q 取消
mdlgo kimi                    # 指定已配置的 profile
mdlgo model set ark flash      # 儲存模型偏好，不重新輸入 Key
mdlgo use ark                  # 儲存預設 profile
mdlgo run                     # 啟動預設 profile
```

`ark` 優先匹配已儲存的同名 profile，否則只匹配已配置的個人 `ark-coding`，不會回退到其他套餐。模型別名限定在個人 Coding Plan；其他 profile 使用實際模型 ID 或已儲存的預設模型。選單只列已設定的 profile（含原生官方入口），不需要 TUI；個人 Coding Plan 提供模型選單，其他 profile 使用儲存的模型。一次性選擇不修改預設設定。仍可使用完整 `run ID --model MODEL` 指令。

所有啟動（含官方登入）預設注入 `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1` 及 `DISABLE_TELEMETRY=1`，並清理繼承環境。既有設定中這兩項的明確值 1 可通過預檢，其他環境設定仍須審查。可能停用自動更新、Remote Control 等功能；須另外進行安全更新。這不是網路隔離。

`add` 會顯示端點、套餐及模型，要求輸入 `yes` 才能儲存；隱藏式輸入 API Key、每筆憑證的 12 bytes 以上解鎖密碼（建議長而獨特的 passphrase），並再次確認密碼。每次 `run` 只解鎖所選憑證，不會將解鎖密碼傳給 Claude Code。可為多個憑證選擇相同密碼，但沒有全域 master-key 或解鎖快取。密碼遺失不可恢復；請重新取得供應商 API Key。`key rotate` 需驗證舊密碼，重新輸入新 API Key 及 passphrase。`key remove` 只刪除本地密文，**不會撤銷服務端金鑰**。

`mdlgo add glm`、`minimax`、`kimi`、`mimo` 分別使用中國 GLM Coding Plan、MiniMax 中國 M Plan、Kimi Code、MiMo 按量 API；設定檔使用輸入的短 ID。若要指定國際站、訂閱套餐或自訂帳號，使用明確 preset ID：

```sh
mdlgo add glm-global --id my-zai
mdlgo add minimax-global
mdlgo add mimo-plan --endpoint 'https://YOUR-PLAN-ENDPOINT/anthropic'
mdlgo add custom --id company --endpoint https://gateway.example.com/anthropic --auth bearer --model model-name
mdlgo add custom --id temporary --endpoint https://gateway.example.com/anthropic --model model-name --ephemeral
mdlgo run temporary --ephemeral
```

最後一種不持久化 API Key，但仍儲存不含秘密的 Profile。`--ephemeral` 每次執行需再次確認端點並輸入 API Key。Profile 的端點及認證類型在新增後不透過 CLI 修改；如需變更，建立新 Profile 並重新綁定金鑰。已知 preset 的固定端點與認證類型不可覆寫。模型可獨立修改：

```sh
mdlgo providers ark-agent
mdlgo list
mdlgo show kimi
mdlgo model set kimi k3.1-pro
mdlgo model map kimi haiku k3.1-pro
mdlgo current
mdlgo doctor
mdlgo run kimi -- -p 'Explain this project'
mdlgo onboarding restore  # 關閉 Claude 後，恢復 MDLGo 修改前的欄位值
```

`model set` 會重置原模板的額外角色、context、compact、effort 設定，以避免跨模型誤用；如果要保留模型專用設定，使用原 preset 新增新 Profile，或 `add --context N --compact N --effort LEVEL`。`run --model` 使用單次覆寫，其他模型角色亦使用該值，不套用舊模型的 context / effort。`model map` 可設定 opus、sonnet、haiku、fable、subagent。`run` 僅轉發少量參數（-p、--print、--continue、--resume ID、--verbose）；不能任意注入設定檔、插件或關閉權限控制。訂閱套餐請遵守服務條款；工具不發出推理請求，也不會自動回退至按量計費。

## 內建 Registry

`presets/providers.json` 僅保存接入身分、套餐、端點及認證方式。`model-policy.json` 保存角色與上下文預設；`model-catalog.json` 保存模型能力及別名；`lifecycle-sources.json` 保存固定公開監控來源。四份資料獨立，由 Go embed 編譯進執行檔；動態觀測快取與認證資料分離，不自動改寫模板。每個模板附來源 URL，模型及套餐仍需以帳號管理頁面為準。未充分確認的模型/端點要求使用者明確輸入，不猜測。GLM / MiniMax 有獨立 API 與套餐 profile，部分共用端點；本工具無法辨識供應商實際金鑰的計費資格，不保證共用端點下的費用歸屬。`ark-code-latest` 是供應商動態別名，評測需使用固定 ID。MiMo 中國 Token Plan 提供固定模板，其他地區請從訂閱頁複製實際 Anthropic 相容端點。

## 安全性摘要

- 設定與憑證分離；AES-256-GCM、每筆 16-byte salt、每次 12-byte 隨機 nonce；AAD 綁定 profile/provider/plan/endpoint/auth。
- 新憑證採 **Argon2id（64 MiB、3 次迭代、4 lanes）**；使用上游 Go x/crypto 的標準實作及 AES-256-GCM。既有 MDLGo PBKDF2 記錄可讀取並提示使用 `mdlgo key upgrade ID` 明確升級，不自動遷移。詳見 `docs/CRYPTO-PROVENANCE.md`。
- 設定與密文 0600；私有目錄 0700；拒絕 root、可寫入的不安全祖先目錄、symlink/hardlink 私有檔案；Atomic Write、fsync、MDLGo 檔案鎖。
- 以 allowlist 建立子程序環境，清除其他供應商金鑰、OAuth 環境變數、Proxy、CA、Node 注入變數。僅注入所選金鑰及模型映射；`syscall.Exec` 啟動 Claude Code。
- 公開資訊 HTTP client 僅允許內建的精確 HTTPS URL、無憑證 GET、不帶 body、不沿用環境代理、不跟隨 redirect。這不限制 Claude Code 自身網路客戶端。
- Onboarding 只修改 `hasCompletedOnboarding`，只保存原欄位值而非整份可能含秘密的備份。未完成狀態不自動修改；使用者須明確 fix。Restore 不修改 workspace trust、MCP、OAuth 或權限。
- Zero-proxy 不代表 Agent 無法取得當前 API Key。Claude Code 可取得環境中的當前金鑰；同 UID 程序、root、惡意 Agent、Hooks/MCP 仍在風險範圍。不要將此版本當作完整的秘密隔離邊界。

## 原始碼編譯

```sh
go version
go test ./...
go vet ./...
CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o mdlgo .
```

建置環境為已審核的 Go 1.27.5，內含標準上游 x/crypto v0.61.0 及 x/sys v0.51.0，可使用 vendor 離線建置。請保持預設 vendor 建置，不在未審核前使用 `-mod=mod`。Go 本身及 Claude Code 的安全更新仍需獨立管理。完整威脅模型及未完成工作見 `SECURITY.md` 與 `docs/VALIDATION.md`。

## Alpha.3：官方配置核對

- `mdlgo models ark-coding` 列出火山方舟個人 Coding Plan 模型、上下文、輸出、模態和狀態。`mdlgo run ark-coding --model 'deepseek-v4.1-flash[1m]'` 或 `mdlgo model set ark-coding 'deepseek-v4.1-flash[1m]'` 會自動設定 `CLAUDE_CODE_AUTO_COMPACT_WINDOW=1000000`，對未確認的 1M 模型、動態別名及 embedding 主模型拒絕。未帶 [1m] 不自動開啟長上下文。能力資料不代表帳號權益或 Claude Code 實際可使用的模態。
- `mdlgo add mimo-plan-cn --model 'mimo-v2.6-pro[1m]'` 為中國 Token Plan 長上下文設定；個人/團隊 Key 分別為 tp-/ttp-，格式檢查不能驗證權益。`mdlgo add mimo` 仍指按量 API，不是 Token Plan。
- 新建 `glm-global` profile 內含 `API_TIMEOUT_MS=3000000`、`DISABLE_TELEMETRY=1`、`CLAUDE_CODE_SIMPLE_SYSTEM_PROMPT=0`；原有 profile 不自動覆蓋，可用新 ID 建立新版模板。Haiku 預設沿用官方整合文件的 Flash 映射。
- MiniMax 維持 M4[1m]、524288 compact、max effort。
- 來源： https://docs.volcengine.com/docs/ark/coding-plan-personal-ai-claude-code?lang=zh ; https://docs.volcengine.com/docs/ark/coding-plan-personal-plan-overview?lang=zh ; https://mimo.mi.com/docs/zh-CN/tokenplan/integration/claudecode ; https://docs.z.ai/devpack/tool/claude ; https://platform.minimax.cn/docs/m-plan/claude-code 。2026-12-13 核對。

## Alpha.5：模型清理與 Claude Code 更新提醒

火山 Coding Plan 已於 2026-11-25 14:00 UTC+8 下線 `kimi-k3`；`doubao-embedding-vision` 並非生成式對話模型。兩者移出目錄及快捷選單，也拒絕以完整 ID（含 `[1m]`）作為主模型或任何角色。Kimi 原廠 API 的內建預設更新為 `kimi-k3.1-pro[1m]`；Haiku 使用同一模型，避免引用較舊模型。帳號實際可用模型仍需驗證。若已儲存的 profile 包含移除模型，可用 `mdlgo model set ID NEW_MODEL` 重設主模型與角色；不會自動改動憑證或替換模型。來源：https://docs.volcengine.com/docs/ark/coding-plan-personal-model-deprecation?lang=zh 、https://www.kimi.ai/resources/model-api 。

每次實際啟動 Claude Code（快捷指令、run、pick 及官方模式）時，在 Vault 解鎖前檢查版本。僅儲存預設的 `use` / `model set` 不連網。預設讀取官方 npm 套件 `@anthropic-ai/claude-code` 的 `latest` tag；可指定 `stable`。這是 npm 發布資訊，不保證原生安裝或 OS 套件管理器已提供同一版本。執行 `claude --version` 時以清理後、無模型 API Key 的環境執行，使用 home 而非目前專案目錄。

```sh
mdlgo update-check                          # 強制重新取得版本，顯示比對結果
MDLGO_UPDATE_CHANNEL=stable mdlgo update-check
MDLGO_UPDATE_CHANNEL=stable mdlgo ark flash
mdlgo ark flash --no-update-check            # 單次不檢查
MDLGO_NO_UPDATE_CHECK=1 mdlgo ark flash       # 適合離線部署，也可在 shell 設定中 export
```

成功查詢快取 6 小時，失敗退避 15 分鐘；每個 channel 分開快取。HTTPS 公開 GET 僅送出固定套件／channel、固定 User-Agent 和標準協議資訊，不傳送目前版本、API Key、OAuth Token、Prompt、模型或專案資訊；不讀取 npm 認證設定、不沿用 HTTP Proxy、不跟隨 redirect，限制回應 256 KiB。網路逾時 2 秒，版本子程序另有 2 秒逾時；檢查失敗只提示，不阻止模型啟動。`update-check` 是明確手動查詢，不受自動檢查停用環境變數限制。所有提示送到 stderr，以避免干擾 stdout。僅比較正式三段式版本，無法辨識的版本不猜測。絕不自動安裝或降級。原生安裝可按官方文件執行 `claude update`；npm、Homebrew、apt/dnf/apk 依原安裝方式手動更新。官方文件：https://code.claude.com/docs/en/setup#update-claude-code 。


## 模型生命週期通知

每次實際啟動 Claude Code 前（解鎖 Vault 之前），檢查**當前選定 Profile** 的官方公開來源，成功快取 6 小時，失敗退避 15 分鐘。每個來源獨立快取。手動檢查可略過快取；不需要 API Key 或登入。未使用工具時不會背景執行或推送。請自行使用排程器（如 cron）執行手動檢查；輸出可交給既有告警系統。工具不自行註冊排程。

```sh
mdlgo ark flash                        # 自動檢查所選套餐
mdlgo models check                     # 強制查詢所有已配置的第三方 profiles
mdlgo models check ark                 # 只查指定 profile
mdlgo models check official            # 查 Anthropic 官方模型狀態（API 公告，不代表訂閱權益）
mdlgo models status                    # 離線查看最近成功時間、失敗狀態和配置模型提醒
mdlgo models history ark               # 離線查看最近 100 筆/來源的事件（UTC）
mdlgo ark flash --no-model-check        # 單次停用生命週期檢查
export MDLGO_NO_MODEL_CHECK=1            # 停用啟動時的生命週期檢查（手動 check 仍可執行）
```

兩個自動檢查獨立；完全離線時同時設定 `MDLGO_NO_UPDATE_CHECK=1` 與 `MDLGO_NO_MODEL_CHECK=1`。只查清單、設定模型、切換預設 profile 不主動連網。

| 事件 | 意義 |
|---|---|
| newly-listed | 官方清單新增項目；不保證帳號權益或 Claude Code 相容性 |
| missing-once | 首次未列出；不是下線證據 |
| no-longer-listed | 兩次以上成功檢查且相隔至少 6 小時仍未列出；需查官方公告 |
| listed-again | 恢復列出 |
| retirement-announced | 來源提供明確日期 |
| retirement-date-reached | 已跨過公告日期；不以此宣稱已實際停服 |
| status-deprecated / status-retired / status-legacy | 來源明示的模型狀態 |
| document-changed | 公開文件內容變更，需人工核對，不猜測模型狀態 |

### 來源與覆蓋

- 火山方舟個人/企業 Coding Plan、個人/企業 Agent Plan：各自獨立的套餐概覽模型表；個人 Coding Plan、個人/企業 Agent Plan 的官方下線公告另行解析（不混用套餐）。
- Kimi Code：官方模型配置表及更新記錄。官方於本次審查已公告 `k3`、`k3-256k` 將於 2026-12-18 20:00 UTC+8 下線，建議切換 `k3.1-pro`；不等同於 Moonshot API 或火山的模型 ID。
- Anthropic：官方 API 模型狀態表，Active 的「不早於」日期不當作下線日期。OpenRouter：公開模型 API，篩出可輸出文字的模型，並讀取有提供的 expiration_date。
- GLM 中國/國際 Coding Plan 解析套餐模型名單；GLM API 解析推薦模型（非完整清單）。MiniMax API 解析語言模型表，M Plan 解析官方配置範例（非完整清單）。MiMo API 解析模型能力及下線表，中國 Token Plan 解析套餐 FAQ。DeepSeek 增加公開定價頁現役模型表解析（正向證據）；阿里雲與部分其他來源仍以文件變更為主；不聲稱能識別所有個別模型上/下線。未確認端點或自訂 profile 沒有自動來源。未提供 live model list 的套餐不能以其他套餐模型清單代替。

首次成功檢查建立基線；火山個人 Coding Plan 與 Kimi Code 有內建基線，首查可辨識差異。其他來源首次不把全量歷史模型當作新上線，若有已知未來退役日期可通知。模型列表的大幅縮減（超過一半）會拒絕推斷並保留舊觀察。公告表格需有明確模型/下線/替代欄位及日期；跨列合併等未辨識欄位可能漏報。若網站只提供 JavaScript 渲染或要求登入/重新導向，可能無法解析；提示來源失敗而非宣布模型下線。文件變更通知也可能是非模型更新。歷史只保留最新 100 筆/來源。模型資料只作通知，不改寫 preset、alias、profile、端點、認證、計費或 Vault。手動選擇前仍需核對套餐、模型支援及真實 API。

網路請求固定內建官方來源、HTTPS、每個來源 2 秒 timeout、4 MiB 回應上限，不帶憑證、Prompt、項目資訊、模型選擇或 Cookie，不跟隨 redirect，不沿用代理環境。來源可看到普通網路元資料及查詢頁面。純 Go、無常駐服務或推送通道。Beta.1 公開來源驗收 39/39 通過；另有合成 fixture 及本地 TLS server 回歸測試。來源內容仍可能改變。

## 來源驗收、配置檢查、分級提醒與 Vault 升級

```sh
mdlgo models sources                       # 無需 profile、憑證；驗收所有 34 個內建來源
mdlgo models sources glm-global            # 只驗收指定 preset 的來源
mdlgo models verify ark flash               # 離線核對主模型及所有角色的官方/快取能力證據
mdlgo key upgrade ark                      # 有舊版 MDLGo PBKDF2 記錄才需要
```

`models sources` 只讀、無憑證、不寫入快取；最多 6 個並行請求、每次 2 秒。回傳非零代表至少一個來源無法取得或解析，不代表供應商服務下線。`models verify` 完全離線，只讀本地配置與公開資料快取，無帳號可用性判定、不解鎖 Vault。已知下線或上下文不足時返回警告及非零，不阻止一般啟動。產品不提供主動 API 推理、串流或工具呼叫探測，不注入 Hooks、不讀取對話歷史、不監控 API 回應。

30/14/7/1 天提醒根據 UTC 絕對時間計算，每個來源、模型、公告日期及階段去重，離線使用已有快取時亦能提示。若跨過數個門檻，只提示當前最高緊急程度；不重複補發過期階段。公告日期到了仍不宣稱停服。已超過 30 天的歷史公告不主動補發日期已到通知，但配置模型警告仍可顯示。無背景通知，CLI 不執行時不檢查。

GLM 中國 Coding Plan 新建 profile 的 compact=512000，依該站模型切換指南；Z.ai 國際模板不改動，既有 profile 不自動覆蓋。

Vault v2：原有記錄只在明確 `key upgrade`、原 passphrase 驗證成功後，以原子寫入更換密文；不會複製明文、不變更端點或模型，沒有解密成功則不改寫。若原記錄 v2 則提示已升級。備份舊密文及設定請妥善保管；已複製的 PBKDF2 密文不會因此變安全。v2 的參數固定且解密前驗證，避免惡意參數造成無界記憶體配置。原有 Go 記憶體及 Agent 執行期限制仍適用。

驗收限制：公開來源驗收曾達 39/39，僅代表當時公開資料可取得及解析。離線真實 Claude 執行檔檢查不代表真實帳號推論或完整相容性；未使用商業 API Key。詳見 `docs/SOURCE-VALIDATION.md` 與 `docs/VALIDATION.md`。

## Alpha.8：最小侵入與發布合規

正常啟動只讀取必要的配置衝突資訊及 Onboarding 狀態，不寫 Claude 設定、不安裝 Hooks、不讀取歷史。明確執行 onboarding fix/restore 仍是唯一設定修改操作。版本檢查仍會呼叫原生 `claude --version`，不讀取模型結果。

`python3 tools/compliance.py check` 核對四平台依賴、固定 vendor SHA-256 及完整授權；`python3 tools/compliance.py sbom` 產生四份 SPDX 2.3 JSON。Python 只用於開發/發布，不是 CLI 依賴。`python3 tools/compliance.py gate --dir PATH_TO_BINARIES` 為正式發布門禁：低於已審核 Go 版本基線、無掃描器、掃描失敗或未核准依賴均拒絕。正式發布前必須重審最新版 Go 與相依套件、簽章及法律合規。此版是開發預覽，不是通過門禁的正式發布。

## Alpha.9：更短、更容易使用的 CLI

### 引導式新增供應商

`mdlgo add` 不帶參數會開啟純文字編號選單，選擇精確的 provider/region/plan preset，再選擇 Profile ID、模型（可用內建 alias）、加密 Vault 或臨時憑證模式。自訂 preset 另詢問 HTTPS endpoint 與 auth type。最終沿用原本的端點信任確認與隱藏式密碼輸入；不會呼叫模型 API。輸入 `0`/`q` 取消第一層選單，其他欄位可輸入 `/cancel`。Native official 不需要新增。使用 ephemeral 模式後，啟動時需明確加 `--ephemeral`，或執行 `key set` 儲存憑證。

### 自訂模型別名（per-profile）

```sh
mdlgo alias set ark daily 'deepseek-v4.1-flash[1m]'
mdlgo ark daily
mdlgo alias list ark
mdlgo alias remove ark daily
mdlgo model set ark flash
```

別名只儲存在指定 Profile，不能覆蓋內建別名或已知模型名稱、不能指向其他自訂別名、不能用於已拒絕的模型 ID。未知手動模型 ID 不是相容性承諾，使用前請核對套餐。Alias 設定不需要憑證解鎖、不修改 Vault 或 endpoint；既有 Argon2id 憑證可繼續使用。`pick` 自動顯示 Profile 的自訂別名。切換回相同模型時保留現有角色及 Context 設定；切換不同模型沿用既有模型配置規則，使用 `models verify` 進行本地核對。

### Shell Tab Completion（明確啟用）

Bash：
```bash
source <(mdlgo completion bash)
```

Zsh（先完成 compinit）：
```zsh
autoload -Uz compinit
compinit
source <(mdlgo completion zsh)
```

補全指令、已配置 Profile、模型及 alias（依當前指令、Profile 和本地 Catalog）。只使用內建資料及唯讀 Profile 資料，無網路、無憑證讀取、無目錄建立、無鎖。程式不會自行修改 `.bashrc` 或 `.zshrc`；需要永久啟用可自行將上述指令加入啟動檔。完整模型 ID 含特殊字元時建議使用 alias；Bash callback 及原生 macOS Zsh callback 均已通過驗收。

Beta.1 使用已審核的 Go 1.27.5、標準 x/crypto v0.61.0 及 x/sys v0.51.0。四組 CI 及 39/39 公開來源驗收已通過，正式發布仍定位為 Pre-release。不要把公開來源解析、離線 CLI 測試與真實供應商帳號推論混為一談。詳見 [發布來源驗證](RELEASE-PROVENANCE.md)。

## Alpha.10 模型規格
`mdlgo models PRESET`、`mdlgo pick`、`mdlgo show PROFILE`、`mdlgo providers PRESET`、`mdlgo models verify PROFILE [MODEL]` 顯示內建／已確認的規格資料；未知值不視為零，不代表帳號權益。獨立簽章規格僅能手動、離線更新既有模型的顯示資料，詳見 SIGNED-CATALOG.md。

## 上下文模式

`mdlgo ark flash --context 512k --compact 256k` 僅影響本次啟動；`mdlgo context preview ark 512k` 離線預覽；`mdlgo context set ark 256k` 永久儲存本工具的 Profile。`mdlgo context set ark default` 恢復標準／無後綴模式，未公布標準窗口時不強制注入。Kimi Code 的 1M 需符合會員資格並用 `--accept-extended`。細節見 README.zh-TW.md 與 CONTEXT-POLICY.md。
