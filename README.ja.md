<div align="center">
  <img src="docs/icon.svg" width="88" height="88" alt="Magpie Perch icon" />

  <h1>Magpie Perch</h1>

  <p><b><a href="https://usemagpie.ai">Magpie</a> 向けネイティブデスクトップクォータ HUD</b></p>
  <p>すべてのサブスクリプション・Coding Plan・残高キーの残量をデスクトップの視界の端に常駐表示。フォーカスを奪わず WebView も不要。フリー HUD、エッジ Notch、Windows タスクバー、リセットカレンダーを Windows / macOS / Linux（X11・XWayland）で利用できます。</p>

  <p>
    <a href="README.md">简体中文</a> | <a href="README.zh-TW.md">繁體中文</a> | <a href="README.en.md">English</a> | <b>日本語</b> | <a href="README.ko.md">한국어</a>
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
    <a href="https://shirolin.github.io/magpie-perch/"><img src="docs/promo/og-image-en.jpg" width="960" alt="Magpie Perch — Perch Quietly. See Every Token." /></a>
  </p>
</div>

---

## プレビュー

| ガラスカード（Glass） | ミニマル数値（Numbers） | コンパクトリング（Rings） |
| :---: | :---: | :---: |
| ![ガラスカード](docs/screenshots/glass.png) | ![ミニマル数値](docs/screenshots/numbers.png) | ![コンパクトリング](docs/screenshots/rings.png) |

| 単一アカウントタブ（Tabs） | リセットカレンダー（Calendar） | オフライン（Offline） |
| :---: | :---: | :---: |
| ![単一アカウントタブ](docs/screenshots/tabs.png) | ![リセットカレンダー](docs/screenshots/calendar.png) | ![オフライン](docs/screenshots/offline.png) |

> スクリーンショットは匿名化済みフィクスチャ `fixtures/quotas.sample.json` で撮影しています。テーマは既定で Magpie に同期し、設定ページでライト／ダークに固定することもできます。

## 特長

- **常時表示、入力を妨げない**：ネイティブ非アクティブウィンドウのため、クリック・ドラッグ・右クリックメニュー操作のいずれもフォーカスを奪いません。タスクバーを占有せず、位置を記憶し、マルチモニター構成の変更時にも画面内へ自動補正します。
- **3つの表示形態、4つのスタイル**：**フリー HUD**（ガラスカード / コンパクトリング / ミニマル数値 / 単一アカウントタブ）、**エッジ Notch**、**Windows タスクバー**を自由に切り替え可能。現在サイクルを一覧できる**リセットカレンダー**も搭載。
- **キャッシュ専用ポーリング**：バックグラウンド更新は Magpie のローカルキャッシュ（`GET /v1/magpie/quotas?kept=1`）のみを参照。手動で「今すぐ更新」を実行したときだけプロバイダー別の更新エンドポイントを呼び出します。
- **正直な状態表示**：取得失敗時は 0% に偽装せず「読み取り不可 / 不明」と表示。古いキャッシュは「古い」バッジ付き、`$0.00` はニュートラル色、`text` / `balance` / `unlimited` / `credits` ウィンドウもそのまま表示します。

## 主な機能

| 機能 | 内容 |
| --- | --- |
| 4つの HUD スタイル | **ガラスカード**：アクリルカード、ペース目盛り付きバー、リセットカウントダウン、クリック展開；**コンパクトリング**：Magpie 風横並びリング、ペース判定、消費カーブ；**ミニマル数値**：超コンパクト1行リスト、極小ラベルと 2px ペース下線；**単一アカウントタブ**：CodexBar 風上部タブで1アカウントをゆったり表示。 |
| エッジ Notch | HUD を画面端へドラッグ（またはトレイメニューから切替）すると細いリングカプセルに収まります。ホバーで詳細カードを展開、クリックでそのプロバイダーのみ更新。`Alt`+ドラッグまたはグリップ操作で4辺へ自由に移動でき、辺・モニターごとに位置を記憶します。 |
| タスクバーモード（Windows） | Windows タスクバーの空きスペースにネイティブリングバーを配置。有効時はフリー HUD とエッジ Notch を非表示にし、ホバーで詳細確認、クリックで更新できます。 |
| リセットカレンダー | トレイまたは右クリックメニューから月間グリッドを開き、各サブスクリプションの現在サイクル期間、リセット時刻、ペース色、枯渇予測を確認できます（履歴は保存しません）。 |
| リアルタイム透明アクリル | Windows 11 ではウィンドウ全体の `Opacity` を `1.0` に保ち、背景ティントのみ 30%–100% で調整するため、Acrylic ぼかしが劣化しません。 |
| トレイ＆ネイティブメニュー | トレイホバーで最も残量が厳しいウィンドウを表示（例：`Perch · ChatGPT 5h 残 12% (↻ 2h15m)`）。右クリックメニューから今すぐ更新、カレンダー、表示位置・スタイル・配色・不透明度、アカウント表示順、位置ロック、設定、再起動、終了を操作できます。 |
| サンドボックス設定ページ | Magpie サイドバーの **Magpie Perch · クォータ HUD** からアクセス。**一般 / 外観 / アカウント / 詳細設定**の4セクション、検索バー、既定値表示と1クリックリセットを備え、変更は自動保存・即時反映されます。 |
| Magpie 設定と完全同期 | Magpie の `settings.json` から言語（英語 / 簡体字 / 繁体字 / 日本語 / 韓国語）、テーマ、アクセントカラー、フォント、残量優先（`quotaLeft`）、更新間隔（`trayUsageEvery`）、通知（`usageAlert`）、トレイ表示順（`panelUsageHidden` / `usageOrder`）を自動同期します。 |
| クリーンな終了制御 | プラグイン無効化・アンインストール・Magpie 終了時に `stdin EOF` を検知して数十ミリ秒で安全終了し、孤立プロセスを残しません。 |

## インストール

### npm からインストール（推奨）

```powershell
magpie plugin add magpie-perch
```

パッケージページ：[npmjs.com/package/magpie-perch](https://www.npmjs.com/package/magpie-perch)。Magpie 内の **Plugins → Discover** からも検索できます。

### GitHub からインストール

```powershell
magpie plugin add github:Shirolin/magpie-perch
```

### ローカルフォルダからインストール（開発・試用）

```powershell
git clone https://github.com/Shirolin/magpie-perch.git
magpie plugin add ./magpie-perch
```

アップデート：`magpie plugin update`。

## 基本操作

| 操作 | 動作 |
| --- | --- |
| 左ドラッグ | ウィンドウを移動し位置を記憶（ロック中は無効）。画面端に落とすとエッジ Notch へドック |
| ガラス／リングカードをクリック | 各ウィンドウの詳細とペース内訳を展開／折りたたみ |
| Notch／タスクバーのリングにホバー | アカウント詳細カードを展開。クリックでそのプロバイダーのみ更新 |
| `Alt`+ドラッグ／グリップをドラッグ | 画面4辺に沿って Notch を移動し、辺と位置を記憶 |
| ウィンドウまたはカードを右クリック | ネイティブメニューを表示（カード上では詳細展開・非表示・上下移動も可能） |
| トレイアイコンにホバー | 最も残量が厳しいクォータウィンドウをツールチップ表示 |

## データとプライバシー

- **実行時はループバック通信のみ**：クォータ取得と更新は `127.0.0.1` の Magpie ローカルゲートウェイとのみ通信し、テレメトリや外部送信はありません。Windows は npm パッケージに実行ファイルを同梱（外部通信ゼロ）。macOS / Linux で該当バイナリがローカルにない場合のみ、本リポジトリの GitHub Releases から取得し `SHA256SUMS` で検証します。
- **Magpie 設定は読み取り専用**：`~/.config/magpie/settings.json` と `gateway.json` の必要項目のみを参照し、書き換えません。
- **認証情報ゼロ**：メールアドレス、API キー、ログイントークンは一切読み取り・保存しません。
- **インストールスクリプトなし**：`package.json` に `postinstall` などのスクリプトは含まれません。

## ビルドとテスト

要件：`Go >= 1.27`（Windows は純 Go ビルドで CGO / MSVC 不要）、`Bun >= 1.2`。

```powershell
bun run build:helper
bun run typecheck
bun run test
.\bin\magpie-perch-win32-x64.exe --fixture .\fixtures\quotas.sample.json --style glass
```

詳細な設定項目一覧・アーキテクチャ・技術選定の比較は [English](README.en.md) または [简体中文](README.md) README をご覧ください。

## スポンサー＆サポート

Magpie Perch が日々のクォータ確認に役立ったなら、継続的なメンテナンスをご支援いただけると嬉しいです：

- ❤️ **Afdian（愛発電）**：[https://ifdian.net/a/shirolin](https://ifdian.net/a/shirolin)
- ☕ **Ko-fi**：[https://ko-fi.com/shirolin](https://ko-fi.com/shirolin)

## コントリビュート

Issue や PR を歓迎します。開始前に [CONTRIBUTING.md](CONTRIBUTING.md) と [行動規範](CODE_OF_CONDUCT.md) をご確認ください。セキュリティ上の問題は [SECURITY.md](SECURITY.md) に従い非公開で報告してください。

## ライセンス

[MIT](LICENSE) © Magpie Perch Contributors
