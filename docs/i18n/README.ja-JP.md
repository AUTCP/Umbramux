<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

# Umbramux (`v1.0.0` · `20270101`)

> **主要ドキュメント**: [English（クイック導入）](../../README.md) · [**English（完全技術ガイド）**](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**UI & SSH ショーケース**](../SHOWCASE.md)  
> **各言語カバー**: [**简体中文**](README.zh-CN.md) · [**繁體中文**](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · **日本語** · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)  
> *注記：完全技術ガイドは英語と簡体字中国語のみで提供しています。本ページは `README.md` に基づく簡易カバー版です。日本語で完全版を読む場合は、ブラウザ内蔵のページ翻訳機能で [`docs/GUIDE.md`](../GUIDE.md) をご覧ください。*

> [!IMPORTANT]
> **導入前の必読事項 — 開発状況とお知らせ:** Umbramux は継続的に改善が進められています。導入前に必ず [**公式お知らせ（`notices/announcement.md`）**](../../notices/announcement.md) と [**現在の開発状況（`notices/dev-status.md`）**](../../notices/dev-status.md) を確認し、最新の変更点や既知の制限事項をご確認ください。

**Umbramux** は、**Go 標準ライブラリのみ**（外部 Go ランタイム依存ゼロ）で構築されたモジュラー型ホスト L4 ポートルーター、マルチコアプロキシオーケストレーター、アプリ＆ランタイムセンター、モノクロ Web UI コントロールパネルです。

<p align="center">
  <a href="../SHOWCASE.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/overview-en-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="../assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI Overview" src="../assets/screenshots/overview-en-dark.jpg" width="100%">
    </picture>
  </a>
</p>

> *文章だけでイメージしづらい場合は、実際の完成画面をご覧ください：* [**Web UI & 9カテゴリ SSH コンソール ショーケース（EN）**](../SHOWCASE.md) · [**简体中文图览**](../SHOWCASE.zh-CN.md) · [**繁體中文圖覽**](../SHOWCASE.zh-TW.md)

## クイックインストール（Linux VPS）

Ubuntu、Debian、CentOS、Rocky、または Alpine Linux の `root` SSH セッションで実行してください。Docker Engine + Compose v2 の検証、アーキテクチャ別アーカイブの取得（またはソースビルド）、SHA-256 検証、`umbramux-portd` + `umbramux-core` の起動、ログインカードの表示まで自動化します。

**標準最新リリース（推奨 — 全 3 コンポーネント導入）：**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**バージョン指定・エディション選択・アンインストール：**
```bash
# 指定リリースタグを導入（例：v1.0.0）
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# 純 MPL-2.0 導入（umbramux-ui + umbramux-core のみ、任意 GPL-3.0 ツール群を除外）
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# インストーラーおよび UI 言語を事前指定（例：ja-JP）
UMBRAMUX_LANG=ja-JP bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# サービスをアンインストール（/opt/umbramux の設定・証明書・コンテナデータは保持）
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

**日常ショートカット：** `um-ui`（9 カテゴリ対話型 SSH コンソール） · `umbramux info`（ログインカード表示） · `umbramux verify`（SHA-256 検証） · `umbramux rescue`（ゼロ依存障害復旧）。

## アーキテクチャと主要パス

Umbramux は認証付き Unix Socket IPC 上の `pkg/contract` で結ばれた 3 つの独立ブロックで構成されます：

| ブロック | リポジトリパス | ライセンス |
|---|---|---|
| **`umbramux-ui`** | ルート `/`（`webui/`, `locales/`, `cli/`, `cmd/`） | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/`（`portd`, Docker, TLS, API） | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/`（任意 BBR 最適化＆診断） | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/`（共通 SemVer, IPC, i18n スキーマ） | **MPL-2.0** |

**VPS インストール構成**：`/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

## 上流依存ソフトウェアとカーネルソース

Umbramux 本体は**外部 Go 依存ゼロ**（`go.mod` は Go 標準ライブラリのみ）でコンパイルされ、**Docker Engine + Compose v2**、**Linux systemd/OpenRC**、**ACME TLS** を通じて上流オープンソースコンテナを統合管理します。

**プロキシカーネル — Standard 版（主要 5 コア）：**
- **Xray-core**（`ghcr.io/xtls/xray-core`）— [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- **Sing-box**（`ghcr.io/sagernet/sing-box`）— [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- **Hysteria 2**（`tobyxdd/hysteria`）— [github.com/apernet/hysteria](https://github.com/apernet/hysteria)
- **NaiveProxy**（`tinyserve/naiveproxy`）— [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)
- **WireGuard**（`lscr.io/linuxserver/wireguard`）— [wireguard.com](https://www.wireguard.com/)

**プロキシ＆互換カーネル — Full 版追加：**
- **Mihomo / Clash Meta**（`metacubex/mihomo`）— [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- **TUIC v5**（`itsusinn/tuic-server`）— [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic)
- **Shadowsocks-Rust**（`ghcr.io/shadowsocks/ssserver-rust`）— [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust)
- **OpenVPN Server**（`hwdsl2/openvpn-server`）— [openvpn.net](https://openvpn.net/)
- **V2Ray-core v4 / v5**（`v2fly/v2fly-core`）— [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core)
- **Xray-core レガシー系統**（`ghcr.io/xtls/xray-core:26.3.27`, `teddysun/xray:1.8.24`）— [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)

**Web・ランタイム・データベース・内蔵アプリストア：**
- **Standard**：[Nginx](https://nginx.org/), [Caddy](https://caddyserver.com/), [Python](https://www.python.org/), [Go](https://go.dev/), [Node.js](https://nodejs.org/), [GNU Bash](https://www.gnu.org/software/bash/), [Redis](https://redis.io/)、および内蔵テンプレート [OpenSpeedTest](https://openspeedtest.com), [FileBrowser](https://filebrowser.org), [Uptime Kuma](https://uptime.kuma.pet), [vlmcsd](https://github.com/Wind4/vlmcsd), [Halo CMS](https://www.halo.run)。
- **Full 追加**：[HAProxy](https://www.haproxy.org/), [Apache HTTP Server](https://httpd.apache.org/), [GCC / C++](https://gcc.gnu.org/), [PHP](https://www.php.net/), [Rust](https://www.rust-lang.org/), [MySQL](https://www.mysql.com/), [MariaDB](https://mariadb.org/), [PostgreSQL](https://www.postgresql.org/), [WordPress](https://wordpress.org/), [Alpine Linux](https://www.alpinelinux.org/)。

## 寄付（Donation）とオープンソース方針

**Project AU** 配下のすべてのプロジェクトは**完全無料・オープンソース**であり、有料版や課金ロックは設けません。

率直に言えば、個人開発者としてテスト環境や AI トークン費用には実費がかかります。それでも現段階で寄付窓口を運用する手間の方が大きいため、**リポジトリが 1,000 Stars に達するまで寄付チャネルは開設しません**。

Umbramux が役に立った場合は、ぜひ上記の各上流オープンソースプロジェクトへ直接寄付いただくか、ご自身の AI サブスクリプションにご活用ください。

## ライセンス

- **`umbramux-ui`（ルート）、`umbramux-core/`、`pkg/contract/`**：[**MPL-2.0**](../../LICENSE)（MPL-2.0 §3.3 に基づき GPL-3.0 との結合利用に対応）。
- **`umbramux-features/` および `umbramux-aio`**：[**GPL-3.0**](../../umbramux-features/LICENSE)。`umbramux-features` 未導入でも `umbramux-core` は 100% 単独で動作します。

## 詳細ドキュメント＆リファレンス

[English Full Guide](../GUIDE.md) · [简体中文完整技术指南](../GUIDE.zh-CN.md) · [UI & SSH Showcase](../SHOWCASE.md) · [Origin Story](../ORIGIN_STORY.md) · [Dev Logs](../dev-logs/README.md) · [Core Package Map](../../umbramux-core/README.md) · [Production Operations](../../umbramux-core/OPERATIONS.md) · [Ports & TLS](../../umbramux-core/docs/ports-and-tls.md) · [Security & IPC](../../umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [Repository Map](../../REPO_MAP.md) · [Governance](../../GOVERNANCE.md) · [Changelog](../../CHANGELOG.md)
