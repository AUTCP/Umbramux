<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

# Umbramux (`v1.0.0` · `20270101`)

> **Основные документы**: [English (Быстрая установка)](../../README.md) · [**English (Полное руководство)**](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**Галерея UI и SSH**](../SHOWCASE.md)  
> **Локализованные обложки**: [**简体中文**](README.zh-CN.md) · [**繁體中文**](README.zh-TW.md) · **Русский** · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)  
> *Примечание: Полное техническое руководство поддерживается только на английском и упрощённом китайском языках. Эта страница является краткой обложкой на основе `README.md`; для чтения полной документации на русском языке воспользуйтесь встроенным переводчиком браузера на странице [`docs/GUIDE.md`](../GUIDE.md).*

> [!IMPORTANT]
> **Прочтите перед установкой — статус разработки и объявления:** Umbramux активно развивается. Перед установкой обязательно проверьте [**Официальные объявления (`notices/announcement.md`)**](../../notices/announcement.md) и [**Текущий статус разработки (`notices/dev-status.md`)**](../../notices/dev-status.md), чтобы ознакомиться с актуальными изменениями и известными ограничениями.

**Umbramux** — это модульный хостовый L4-маршрутизатор портов, мультиядерный оркестратор прокси, центр приложений и сред выполнения, а также монохромная веб-панель управления, созданные строго на **стандартной библиотеке Go** (ноль сторонних Go-зависимостей в рантайме).

<p align="center">
  <a href="../SHOWCASE.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/overview-en-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="../assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI Overview" src="../assets/screenshots/overview-en-dark.jpg" width="100%">
    </picture>
  </a>
</p>

> *Сложно представить по тексту? Посмотрите готовый интерфейс напрямую:* [**Полная галерея Web UI и 9-раздельной SSH-консоли (EN)**](../SHOWCASE.md) · [**简体中文图览**](../SHOWCASE.zh-CN.md) · [**繁體中文圖覽**](../SHOWCASE.zh-TW.md)

## Быстрая установка (Linux VPS)

Выполните в SSH-сессии `root` на Ubuntu, Debian, CentOS, Rocky или Alpine Linux. Установщик проверяет Docker Engine + Compose v2, загружает архивы под вашу архитектуру (или собирает из исходников), сверяет SHA-256, запускает `umbramux-portd` + `umbramux-core` и выводит карточку входа.

**Стандартная установка последнего релиза (рекомендуется — все 3 компонента):**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Установка конкретной версии, состава компонентов или удаление:**
```bash
# Установить конкретный тег релиза (например, v1.0.0)
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Чистая установка MPL-2.0 (только umbramux-ui + umbramux-core, без опционального GPL-3.0 пакета)
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Предвыбор языка установщика и интерфейса (например, ru-RU)
UMBRAMUX_LANG=ru-RU bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Удаление сервисов (сохраняет конфиги, сертификаты и данные контейнеров в /opt/umbramux)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

**Повседневные команды:** `um-ui` (интерактивная SSH-консоль из 9 категорий) · `umbramux info` (карточка входа) · `umbramux verify` (проверка SHA-256) · `umbramux rescue` (аварийное восстановление без зависимостей).

## Архитектура и ключевые пути

Umbramux разделён на три независимых блока, взаимодействующих через `pkg/contract` по аутентифицированному Unix Socket IPC:

| Блок | Путь в репозитории | Лицензия |
|---|---|---|
| **`umbramux-ui`** | Корень `/` (`webui/`, `locales/`, `cli/`, `cmd/`) | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/` (`portd`, Docker, TLS, API) | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/` (опциональный BBR и диагностика) | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/` (общий SemVer, IPC, схема i18n) | **MPL-2.0** |

**Структура установки на VPS**: `/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

## Внешние зависимости и источники ядер

Сам Umbramux компилируется с **нулевыми внешними Go-зависимостями** (`go.mod` использует только стандартную библиотеку Go) и оркестрирует контейнеры с открытым исходным кодом через **Docker Engine + Compose v2**, **Linux systemd/OpenRC** и **ACME TLS**.

**Прокси-ядра — Стандартная редакция (5 основных ядер):**
- **Xray-core** (`ghcr.io/xtls/xray-core`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- **Sing-box** (`ghcr.io/sagernet/sing-box`) — [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- **Hysteria 2** (`tobyxdd/hysteria`) — [github.com/apernet/hysteria](https://github.com/apernet/hysteria)
- **NaiveProxy** (`tinyserve/naiveproxy`) — [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)
- **WireGuard** (`lscr.io/linuxserver/wireguard`) — [wireguard.com](https://www.wireguard.com/)

**Прокси и совместимые ядра — Расширения полной редакции:**
- **Mihomo / Clash Meta** (`metacubex/mihomo`) — [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- **TUIC v5** (`itsusinn/tuic-server`) — [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic)
- **Shadowsocks-Rust** (`ghcr.io/shadowsocks/ssserver-rust`) — [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust)
- **OpenVPN Server** (`hwdsl2/openvpn-server`) — [openvpn.net](https://openvpn.net/)
- **V2Ray-core v4 / v5** (`v2fly/v2fly-core`) — [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core)
- **Устаревшие ветки Xray-core** (`ghcr.io/xtls/xray-core:26.3.27`, `teddysun/xray:1.8.24`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)

**Веб, среды выполнения, БД и встроенный магазин приложений:**
- **Standard**: [Nginx](https://nginx.org/), [Caddy](https://caddyserver.com/), [Python](https://www.python.org/), [Go](https://go.dev/), [Node.js](https://nodejs.org/), [GNU Bash](https://www.gnu.org/software/bash/), [Redis](https://redis.io/), а также шаблоны [OpenSpeedTest](https://openspeedtest.com), [FileBrowser](https://filebrowser.org), [Uptime Kuma](https://uptime.kuma.pet), [vlmcsd](https://github.com/Wind4/vlmcsd) и [Halo CMS](https://www.halo.run).
- **Full**: [HAProxy](https://www.haproxy.org/), [Apache HTTP Server](https://httpd.apache.org/), [GCC / C++](https://gcc.gnu.org/), [PHP](https://www.php.net/), [Rust](https://www.rust-lang.org/), [MySQL](https://www.mysql.com/), [MariaDB](https://mariadb.org/), [PostgreSQL](https://www.postgresql.org/), [WordPress](https://wordpress.org/) и [Alpine Linux](https://www.alpinelinux.org/).

## Пожертвования и приверженность Open Source

Каждый проект **Project AU** останется **бесплатным и с открытым исходным кодом** — без платных тарифов и закрытых функций.

Говоря откровенно, независимая разработка требует реальных ресурсов (тестовые серверы, расходы на AI-токены). Тем не менее организация приёма пожертвований сейчас создаёт больше хлопот, чем пользы, поэтому **мы не будем открывать каналы для донатов, пока репозиторий не наберёт как минимум 1 000 звёзд**.

Если Umbramux оказался полезен, поддержите авторов перечисленных выше open-source ядер и зависимостей — или просто купите себе хорошую AI-подписку.

## Лицензия

- **`umbramux-ui` (корень), `umbramux-core/`, `pkg/contract/`**: лицензия [**MPL-2.0**](../../LICENSE) (совместима с GPL-3.0 Larger Works согласно MPL-2.0 §3.3).
- **`umbramux-features/` и `umbramux-aio`**: лицензия [**GPL-3.0**](../../umbramux-features/LICENSE). При отсутствии `umbramux-features` модуль `umbramux-core` работает на 100% автономно.

## Подробная документация и справочники

[English Full Guide](../GUIDE.md) · [简体中文完整技术指南](../GUIDE.zh-CN.md) · [UI & SSH Showcase](../SHOWCASE.md) · [Origin Story](../ORIGIN_STORY.md) · [Dev Logs](../dev-logs/README.md) · [Core Package Map](../../umbramux-core/README.md) · [Production Operations](../../umbramux-core/OPERATIONS.md) · [Ports & TLS](../../umbramux-core/docs/ports-and-tls.md) · [Security & IPC](../../umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [Repository Map](../../REPO_MAP.md) · [Governance](../../GOVERNANCE.md) · [Changelog](../../CHANGELOG.md)
