<div align="center">
  <img src="docs/icon.svg" width="88" height="88" alt="Magpie Perch icon" />

  <h1>Magpie Perch · 棲木</h1>

  <p><b>為 <a href="https://usemagpie.ai">Magpie</a> 打造的原生桌面額度懸浮窗</b></p>
  <p>將每個訂閱、Coding Plan 與餘額 Key 的剩餘額度常駐視線邊緣——不搶焦點、零 WebView，支援自由懸浮窗、貼邊 Notch、Windows 工作列條與週期日曆。跨 Windows、macOS 與 Linux（X11 / XWayland）。</p>

  <p>
    <a href="README.md">简体中文</a> | <b>繁體中文</b> | <a href="README.en.md">English</a> | <a href="README.ja.md">日本語</a> | <a href="README.ko.md">한국어</a>
  </p>

  <p>
    <a href="https://www.npmjs.com/package/magpie-perch"><img src="https://img.shields.io/npm/v/magpie-perch?style=flat-square&label=version&color=blue" alt="npm version" /></a>
    <a href="https://www.npmjs.com/package/magpie-perch"><img src="https://img.shields.io/npm/dm/magpie-perch?style=flat-square&label=downloads%2Fmonth" alt="npm downloads" /></a>
    <img src="https://img.shields.io/badge/Magpie-plugin-8b5cf6?style=flat-square" alt="Magpie plugin" />
    <img src="https://img.shields.io/badge/Platform-Windows%20%7C%20macOS%20%7C%20Linux-0078d7?style=flat-square" alt="Platform" />
    <img src="https://img.shields.io/badge/Go-1.27-00add8?style=flat-square&logo=go&logoColor=white" alt="Go" />
    <img src="https://img.shields.io/badge/UI-MyGo%20(no%20WebView)-34e094?style=flat-square" alt="MyGo" />
    <img src="https://img.shields.io/badge/License-MIT-yellow?style=flat-square" alt="License" />
  </p>

  <p>
    <a href="https://shirolin.github.io/magpie-perch/"><img src="docs/promo/og-image.jpg" width="960" alt="棲木 · Magpie Perch — 靜棲枝頭，毫釐盡攬" /></a>
  </p>
</div>

---

## 效果預覽

| 玻璃卡片（Glass） | 極簡微儀表（Numbers） | 緊湊圓環（Rings） |
| :---: | :---: | :---: |
| ![玻璃卡片](docs/screenshots/glass.png) | ![極簡微儀表](docs/screenshots/numbers.png) | ![緊湊圓環](docs/screenshots/rings.png) |

| 單帳號卡（Tabs） | 週期日曆（Calendar） | Magpie 未執行（Offline） |
| :---: | :---: | :---: |
| ![單帳號卡](docs/screenshots/tabs.png) | ![週期日曆](docs/screenshots/calendar.png) | ![Magpie 未執行](docs/screenshots/offline.png) |

> 截圖取自去識別化樣本 `fixtures/quotas.sample.json`。明暗主題預設跟隨 Magpie 設定，也可在設定頁獨立指定淺色或深色。

## 為什麼使用棲木

- **始終可見，絕不打斷輸入**：原生非啟用視窗，點選、拖曳與開啟右鍵選單都不會搶走目前輸入焦點；不佔工作列圖示，位置自動記憶，多螢幕插拔或解析度變更時自動歸位。
- **三種形態，四種樣式**：可在**自由 HUD**（玻璃卡片 / 緊湊圓環 / 極簡微儀表 / 單帳號卡）、**貼邊 Notch** 與 **Windows 工作列條**間隨時切換，並附獨立的**週期日曆**檢視當月重置節奏。
- **唯讀快取，不驚動服務商**：背景自動輪詢只讀取 Magpie 本機快取（`GET /v1/magpie/quotas?kept=1`）；僅在手動點選「立即重新整理」時，才依服務商觸發 Magpie 的卡片更新 API。
- **如實呈現邊界狀態**：讀取失敗顯示「無法讀取額度 / 未知」，絕不偽造 0%；過期快取標註「舊資料」；`$0.00` 以中性色呈現；`text` / `balance` / `unlimited` / `credits` 視窗皆按原意呈現。

## 功能特色

| 能力 | 說明 |
| --- | --- |
| 四種 HUD 樣式 | **玻璃卡片**：毛玻璃卡片、步調進度條、重置倒數計時與點選展開詳情；**緊湊圓環**：Magpie 風格橫向圓環卡，內建步調結論與消耗曲線；**極簡微儀表**：超緊湊單行清單，自帶微週期標與 2px 步調底線；**單帳號卡**：類似 CodexBar 的頂部帳號 Tab，一次專注看一張舒展卡片。 |
| 貼邊 Notch | 將懸浮窗拖曳至螢幕邊緣（或在系統匣選單切換）即收合為貼邊圓環膠囊：每帳號一圈額度，游標移至展開詳情卡、點選單刷該服務商；`Alt`+拖曳膠囊或拖曳遠端圓點可在四邊間自由換邊，並依邊與螢幕分別記憶位置。 |
| 工作列模式（Windows） | 將原生額度圓環條停靠在 Windows 工作列按鈕左側或右側的空檔中；啟用期間自動隱藏自由 HUD 與貼邊 Notch，游標移至看詳情、點選重新整理。 |
| 週期日曆 | 從系統匣或右鍵選單開啟月曆，集中檢視各訂閱目前週期的涵蓋日期、重置時刻、步調配色與簡單預測（預計耗盡日 / 預計重置時剩餘）；僅依目前狀態計算，不儲存歷史資料。 |
| 即時毛玻璃透明 | Windows 11 保持視窗級 `Opacity = 1.0`，僅由背景著色層響應 30%–100% 不透明度，避免系統將 Acrylic 降級為一般半透明。 |
| 系統匣與原生選單 | 游標移至系統匣圖示動態提示目前最緊張的額度視窗（如 `棲木 · ChatGPT 5h 剩 12% (↻ 2h15m)`）；系統匣與視窗右鍵選單皆支援立即重新整理、週期日曆、切換顯示位置與樣式、透明度預設、帳號快捷顯示/排序、鎖定位置、開啟設定頁、重新啟動與結束。 |
| 沙盒設定頁 | 內嵌於 Magpie 側邊欄的「棲木 · 額度懸浮窗」：分**一般 / 外觀 / 帳號 / 進階**四組，頂部支援搜尋；每項標明預設值並可一鍵重設，破壞性操作置底並二次確認，修改自動儲存、即時生效。 |
| 服務商圖示與配色 | 自動沿用並快取 Magpie 各服務商官方圖示（`providers:list`），支援圖示 / 字母 / 圓點 / 關閉四種模式；進度條支援統一青色或服務商品牌色。 |
| 深度跟隨 Magpie 偏好 | 自動讀取 Magpie `settings.json`：介面語言（英 / 簡 / 繁 / 日 / 韓）、明暗主題、強調色、字體、百分比口徑（`quotaLeft`）、輪詢間隔（`trayUsageEvery`）、額度提醒（`usageAlert`）與系統匣帳號顯示排序（`panelUsageHidden` / `usageOrder`）均可無縫跟隨或按需覆蓋。 |
| 離線重連與多螢幕安全 | Magpie 未執行時顯示離線卡片並溫和退避重連，恢復後自動回到資料畫面；螢幕插拔、解析度或 DPI 變更時自動夾回工作區。 |
| 乾淨的生命週期 | 外掛停用、移除或 Magpie 結束時，helper 監聽 `stdin EOF` 並在數十毫秒內優雅結束，不留孤立程序；依狀態目錄命名互斥鎖防多開。 |

## 安裝方式

### 從 npm 安裝（推薦）

```powershell
magpie plugin add magpie-perch
```

套件頁面：[npmjs.com/package/magpie-perch](https://www.npmjs.com/package/magpie-perch)。也可在 Magpie 的 **Plugins → Discover** 中搜尋安裝。

### 從 GitHub 安裝

```powershell
magpie plugin add github:Shirolin/magpie-perch
```

### 從本機目錄安裝（開發 / 試用）

```powershell
git clone https://github.com/Shirolin/magpie-perch.git
magpie plugin add ./magpie-perch
```

更新外掛：`magpie plugin update`。

## 日常互動

| 操作 | 效果 |
| --- | --- |
| 左鍵拖曳懸浮窗 | 移動視窗並記住位置（鎖定位置後停用）；拖到工作區邊緣自動吸附為貼邊 Notch |
| 點選玻璃/圓環卡片 | 展開或收合該帳號的視窗詳情與步調明細 |
| 游標移至 Notch / 工作列圓環 | 展開該帳號的詳情卡；點選圓環僅重新整理該服務商 |
| `Alt`+拖曳膠囊 / 拖曳圓點 | 沿螢幕四邊移動 Notch，放開後記住目前邊與位置 |
| 右鍵視窗空白或卡片 | 開啟原生右鍵選單；在卡片上右鍵還可直接展開/收合詳情、隱藏該帳號或上移/下移 |
| 游標移至系統匣圖示 | 顯示目前最緊張的額度視窗（如 `棲木 · ChatGPT 5h 剩 12% (↻ 2h15m)`） |

## 資料來源與隱私安全

- **執行期僅走本機迴路**：額度輪詢與更新只存取 `127.0.0.1` 上的 Magpie 本機閘道，無遙測、無資料上傳。Windows 預編譯二進位隨 npm 套件分發，全程零外網請求；macOS / Linux 首次啟動若本機缺少對應平台 helper，僅從本倉庫的 GitHub Releases 下載並驗證 `SHA256SUMS`。
- **唯讀 Magpie 設定**：僅讀取 `~/.config/magpie/settings.json` 與 `gateway.json` 所需欄位，從不改寫。
- **零憑證留存**：不讀取、不儲存任何 Email、API Key 或登入權杖；`accounts-index.json` 僅包含去識別化顯示摘要。
- **零安裝腳本**：`package.json` 不含 `postinstall` 等生命週期腳本。

## 建置與測試

環境需求：`Go >= 1.27`（Windows 純 Go 建置無需 CGO / MSVC）、`Bun >= 1.2`。

```powershell
bun run build:helper
bun run typecheck
bun run test
.\bin\magpie-perch-win32-x64.exe --fixture .\fixtures\quotas.sample.json --style glass
```

完整設定選項、架構與技術選型說明請參閱 [简体中文](README.md) 或 [English](README.en.md) README。

## 贊助與支持

如果棲木讓日常查看額度更順手，歡迎支持開發者的持續維護：

- ❤️ **愛發電 (Afdian)**：[https://ifdian.net/a/shirolin](https://ifdian.net/a/shirolin)
- ☕ **Ko-fi**：[https://ko-fi.com/shirolin](https://ko-fi.com/shirolin)

## 參與貢獻

歡迎提交 issue 與 PR。開始前請閱讀 [CONTRIBUTING.md](CONTRIBUTING.md) 與[行為準則](CODE_OF_CONDUCT.md)；安全問題請依 [SECURITY.md](SECURITY.md) 私下回報。

## 授權條款

[MIT](LICENSE) © Magpie Perch Contributors
