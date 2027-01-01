# Umbramux (`v0.6.4` · `20261229`)

> **言語ナビゲーション**: [English](../../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · **日本語** · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)
>
> **メンテナンス方針**: 本ガイドは `v0.6.4`（`20261229`）時点で同期されています。最新かつ正式な仕様は英語版 [`README.md`](../../README.md) が唯一の基準であり、各国語ガイドはメジャーリリース時に一括更新されます。

**Umbramux** は、Go 標準ライブラリのみ（外部ランタイム依存ゼロ）で構築されたモジュラー型のホスト常駐 L4 ポートルーター、プロキシオーケストレーター、Web スタックコンポーザー、モノクロ制御パネルプラットフォームです。共通契約層 `pkg/contract` を介して 3 つの独立コンポーネントで構成されます。

---

## 1. 3 ブロック構成アーキテクチャ

| コンポーネント | リポジトリパス | ライセンス | 主な役割 |
|---|---|---|---|
| **`umbramux-ui`** | ルート `/`（`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`） | **MPL-2.0** | モノクロ両テーマ Web UI（外部化 `locales/*.json` 共有言語パック対応）、9 カテゴリ対話型 SSH コンソール（`um-ui`）、ゼロ依存レスキュー、統合 CLI ランチャー（`umbramux`）、ワンラインインストーラー（`install.sh`）。 |
| **`umbramux-core`** | `umbramux-core/` | **MPL-2.0** | ホストネイティブ Go L4 外部ポートルーター `umbramux-portd`（`direct`/`mux`/`raw`、1 対 1 ドメインロック、`*.`/`**.` ワイルドカード対応）および制御デーモン `umbramux-core`：Docker 編成、31 モジュール（Standard 13 / Full 18）、App Store と CasaOS Compose 静的セキュリティスキャナー、Zero-`sshd` 空白 Linux サンドボックスと純 Go PTY コンソール、PassWall スタイルプロキシビルダー、共有 TLS 証明書センター（ACME/SAN/ワイルドカード/IP 証明書）、RFC 6238 TOTP 2FA、Multi-VPS 管理、`core/v1` 宣言的構成エンジンを提供。 |
| **`umbramux-features`** | `umbramux-features/` | **GPL-3.0** | 任意アドオンツールキット（RPRX 6 次元露出リスク評価・強化、TCP BBR チューニング、Config Doctor、VPS ネットワーク診断 `[80]`）。未導入でも `umbramux-core` は 100% 単独稼働します。 |

---

## 2. 5 段階障害隔離・多言語システム

- **18 の標準公開言語**: Web UI と SSH CLI で単一の JSON 言語パックを共有します。バイナリに `en-US` と `zh-TW` を内蔵し、残り 16 言語はオンデマンドで外部 JSON パックを取得可能です。
- **ドリフト防止ガード**: 18 スコープごとの `scope_versions` 管理と FNV-1a `src_hash` 照合により、未翻訳やバージョン乖離、破損キーを検出した場合は該当項目またはスコープ単位で自動的に基準言語へフォールバックし、UI/CLI 障害を防止します。
- **第 2 階層カスタム言語ライブラリ**: `/opt/umbramux/locales/custom/` に A–Z 順で最大 **99** 個のカスタム言語パックを配置可能（`custom.json` 参照テンプレート出力と即時リロードに対応）。
- **オフライン環境対応**: 閉域環境向けには `UMBRAMUX_LOCALE_BUNDLE` 環境変数で全言語パックアーカイブをオフライン導入できます。

---

## 3. ワンライン Linux VPS インストール

Ubuntu / Debian / CentOS / Rocky / Alpine Linux の root SSH セッションで実行します（Docker Engine・Compose v2 の確認、SHA-256 検証、サービス起動を自動化）：

**公開リポジトリから導入:**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**非公開リポジトリから導入（`Contents: Read` 権限付き GitHub PAT）:**
```bash
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN
```

**オフライン言語パック同梱導入（任意環境変数）:**
```bash
export UMBRAMUX_LOCALE_BUNDLE="/path/to/umbramux-locales-all.tar.gz"
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

---

## 4. コア CLI クイックリファレンスと公式ドキュメント

```bash
um-ui                            # 9 カテゴリ対話型 SSH コンソールを起動
umbramux info                    # Web UI ログインカードを表示
umbramux verify                  # manifest.json と 3 ブロックの SHA-256 を検証
umbramux rescue                  # ゼロ依存ファイルパスマップと手動復旧ガイド
umbramux app ls                  # コンテナ・空白 Linux サンドボックス・テンプレート・スキャン管理
umbramux site catalog            # アプリ・ランタイムセンター、スタック構築・カーネル補完
umbramux port matrix             # L4 外部ポートマトリクス (direct/mux/raw) の確認・適用
umbramux node kernels            # PassWall プロキシビルダー・5 種テンプレート・ノード出力
umbramux cert list               # 共有 TLS 証明書センター (ACME / SAN / ワイルドカード)
umbramux config export           # core/v1 宣言的構成のエクスポート・検証・ロールバック
```

- **英語正式ドキュメント**: [`README.md`](../../README.md)
- **リポジトリ・モジュール構成図**: [`REPO_MAP.md`](../../REPO_MAP.md)
- **コア設計ガイド**: [`umbramux-core/README.md`](../../umbramux-core/README.md)
- **本番運用・保守マニュアル**: [`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- **ガバナンス・バージョニング方針**: [`GOVERNANCE.md`](../../GOVERNANCE.md)
- **リリース履歴**: [`CHANGELOG.md`](../../CHANGELOG.md)
