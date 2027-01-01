<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

# Umbramux (`v1.0.0` · `20270101`)

> **핵심 문서**: [English (빠른 설치)](../../README.md) · [**English (전체 기술 가이드)**](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**UI & SSH 쇼케이스**](../SHOWCASE.md)  
> **다국어 요약 커버**: [**简体中文**](README.zh-CN.md) · [**繁體中文**](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · **한국어** · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)  
> *안내: 전체 기술 가이드는 영어와 간체 중국어로만 제공됩니다. 이 페이지는 `README.md` 기반 요약 커버이며, 한국어로 전체 문서를 보려면 브라우저 내장 번역 기능으로 [`docs/GUIDE.md`](../GUIDE.md)를 확인하세요.*

> [!IMPORTANT]
> **설치 전 필독 — 개발 상태 및 공지:** Umbramux는 지속적으로 발전 중입니다. 설치 전에 반드시 [**공식 공지사항 (`notices/announcement.md`)**](../../notices/announcement.md)과 [**현재 개발 상태 (`notices/dev-status.md`)**](../../notices/dev-status.md)에서 최신 소식과 알려진 제한 사항을 확인하세요.

**Umbramux**는 **Go 표준 라이브러리**만으로 구축된(외부 Go 런타임 의존성 0개) 모듈형 호스트 L4 포트 라우터, 멀티코어 프록시 오케스트레이터, 앱 & 런타임 센터 및 모노크롬 Web UI 제어 패널입니다.

<p align="center">
  <a href="../SHOWCASE.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/overview-en-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="../assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI Overview" src="../assets/screenshots/overview-en-dark.jpg" width="100%">
    </picture>
  </a>
</p>

> *글로만 이해하기 어렵다면 실제 완성 화면을 바로 확인해 보세요:* [**전체 Web UI & 9개 카테고리 SSH 콘솔 쇼케이스 (EN)**](../SHOWCASE.md) · [**简体中文图览**](../SHOWCASE.zh-CN.md) · [**繁體中文圖覽**](../SHOWCASE.zh-TW.md)

## 빠른 설치 (Linux VPS)

Ubuntu, Debian, CentOS, Rocky 또는 Alpine Linux의 `root` SSH 세션에서 실행하세요. 설치 스크립트가 Docker Engine + Compose v2 검증, 아키텍처별 아카이브 다운로드(또는 소스 빌드), SHA-256 검증, `umbramux-portd` + `umbramux-core` 시작 및 로그인 카드 출력을 자동으로 처리합니다.

**표준 최신 릴리스 (권장 — 전체 3개 컴포넌트):**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**버전 지정, 에디션 선택 또는 제거:**
```bash
# 특정 릴리스 태그 설치 (예: v1.0.0)
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# 순수 MPL-2.0 설치 (umbramux-ui + umbramux-core만 설치, 선택 GPL-3.0 도구 제외)
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# 설치 및 UI 언어 사전 지정 (예: ko-KR)
UMBRAMUX_LANG=ko-KR bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# 서비스 제거 (/opt/umbramux의 설정, 인증서, 컨테이너 데이터 유지)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

**일상 단축 명령:** `um-ui` (9개 카테고리 대화형 SSH 콘솔) · `umbramux info` (로그인 카드) · `umbramux verify` (SHA-256 검증) · `umbramux rescue` (무의존성 긴급 복구).

## 아키텍처 및 주요 경로

Umbramux는 인증된 Unix Socket IPC 위의 `pkg/contract`로 연결된 3개의 독립 블록으로 나뉩니다:

| 블록 | 저장소 경로 | 라이선스 |
|---|---|---|
| **`umbramux-ui`** | 루트 `/` (`webui/`, `locales/`, `cli/`, `cmd/`) | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/` (`portd`, Docker, TLS, API) | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/` (선택 BBR 튜닝 & 진단) | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/` (공유 SemVer, IPC, i18n 스키마) | **MPL-2.0** |

**VPS 설치 경로**: `/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

## 업스트림 의존성 및 커널 소스

Umbramux 자체는 **외부 Go 의존성 0개**(`go.mod`는 Go 표준 라이브러리만 사용)로 컴파일되며 **Docker Engine + Compose v2**, **Linux systemd/OpenRC**, **ACME TLS**를 통해 오픈소스 컨테이너를 오케스트레이션합니다.

**프록시 커널 — Standard 에디션 (주요 5개 코어):**
- **Xray-core** (`ghcr.io/xtls/xray-core`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- **Sing-box** (`ghcr.io/sagernet/sing-box`) — [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- **Hysteria 2** (`tobyxdd/hysteria`) — [github.com/apernet/hysteria](https://github.com/apernet/hysteria)
- **NaiveProxy** (`tinyserve/naiveproxy`) — [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)
- **WireGuard** (`lscr.io/linuxserver/wireguard`) — [wireguard.com](https://www.wireguard.com/)

**프록시 및 레거시 커널 — Full 에디션 추가:**
- **Mihomo / Clash Meta** (`metacubex/mihomo`) — [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- **TUIC v5** (`itsusinn/tuic-server`) — [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic)
- **Shadowsocks-Rust** (`ghcr.io/shadowsocks/ssserver-rust`) — [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust)
- **OpenVPN Server** (`hwdsl2/openvpn-server`) — [openvpn.net](https://openvpn.net/)
- **V2Ray-core v4 / v5** (`v2fly/v2fly-core`) — [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core)
- **Xray-core 레거시 트랙** (`ghcr.io/xtls/xray-core:26.3.27`, `teddysun/xray:1.8.24`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)

**웹, 런타임, 데이터베이스 및 내장 앱 스토어:**
- **Standard**: [Nginx](https://nginx.org/), [Caddy](https://caddyserver.com/), [Python](https://www.python.org/), [Go](https://go.dev/), [Node.js](https://nodejs.org/), [GNU Bash](https://www.gnu.org/software/bash/), [Redis](https://redis.io/), 내장 템플릿 [OpenSpeedTest](https://openspeedtest.com), [FileBrowser](https://filebrowser.org), [Uptime Kuma](https://uptime.kuma.pet), [vlmcsd](https://github.com/Wind4/vlmcsd), [Halo CMS](https://www.halo.run).
- **Full 추가**: [HAProxy](https://www.haproxy.org/), [Apache HTTP Server](https://httpd.apache.org/), [GCC / C++](https://gcc.gnu.org/), [PHP](https://www.php.net/), [Rust](https://www.rust-lang.org/), [MySQL](https://www.mysql.com/), [MariaDB](https://mariadb.org/), [PostgreSQL](https://www.postgresql.org/), [WordPress](https://wordpress.org/), [Alpine Linux](https://www.alpinelinux.org/).

## 후원 및 오픈소스 약속

**Project AU**의 모든 프로젝트는 유료 티어나 기능 제한 없이 **영구 무료 오픈소스**로 유지됩니다.

솔직히 독립 개발자로서 테스트 서버와 AI 토큰 비용 등 현실적인 리소스가 필요하지만, 현재 단계에서는 후원 채널 운영이 번거롭기 때문에 **저장소가 최소 1,000 Stars에 도달하기 전까지는 어떠한 후원 채널도 열지 않습니다**.

Umbramux가 유용했다면 위 업스트림 오픈소스 프로젝트에 직접 후원하시거나, 본인만의 AI 구독에 투자해 주세요.

## 라이선스

- **`umbramux-ui` (루트), `umbramux-core/`, `pkg/contract/`**: [**MPL-2.0**](../../LICENSE) (MPL-2.0 §3.3에 따라 GPL-3.0 결합 작품과 호환).
- **`umbramux-features/` 및 `umbramux-aio`**: [**GPL-3.0**](../../umbramux-features/LICENSE). `umbramux-features`가 없어도 `umbramux-core`는 100% 독립 실행됩니다.

## 심화 문서 및 기술 레퍼런스

[English Full Guide](../GUIDE.md) · [简体中文完整技术指南](../GUIDE.zh-CN.md) · [UI & SSH Showcase](../SHOWCASE.md) · [Origin Story](../ORIGIN_STORY.md) · [Dev Logs](../dev-logs/README.md) · [Core Package Map](../../umbramux-core/README.md) · [Production Operations](../../umbramux-core/OPERATIONS.md) · [Ports & TLS](../../umbramux-core/docs/ports-and-tls.md) · [Security & IPC](../../umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [Repository Map](../../REPO_MAP.md) · [Governance](../../GOVERNANCE.md) · [Changelog](../../CHANGELOG.md)
