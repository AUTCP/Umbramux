# Umbramux (`v0.6.4` · `20261229`)

> **Языки**: [English](../../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · **Русский** · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)
>
> **Примечание о сопровождении**: этот обзор синхронизирован с версией `v0.6.4` (`20261229`). Единственным авторитетным источником документации остаётся англоязычный [`README.md`](../../README.md); переводы обновляются при крупных релизах.

**Umbramux** — модульная платформа на чистой стандартной библиотеке Go (ноль сторонних runtime-зависимостей), объединяющая хостовый L4-маршрутизатор портов, оркестратор прокси-ядер, конструктор веб-стеков и монохромную веб-панель управления.

---

## 1. Трёхблочная архитектура

| Компонент | Путь в репозитории | Лицензия | Основные возможности и зона ответственности |
|---|---|---|---|
| **`umbramux-ui`** | Корень `/` (`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`) | **MPL-2.0** | Монохромная двухтемная веб-панель, внешние пакеты `locales/*.json` с 5-уровневой изоляцией сбоев, интерактивная 9-раздельная SSH-консоль (`um-ui`), единый CLI (`umbramux`), автономное восстановление и установщик (`install.sh`). |
| **`umbramux-core`** | `umbramux-core/` | **MPL-2.0** | Хостовый Go L4-маршрутизатор `umbramux-portd` (`direct`/`mux`/`raw`, 1-к-1 блокировка доменов, NAT-прыжки) и демон `umbramux-core`: 31 модуль (Standard 13 / Full 18), магазин приложений и статический сканер безопасности CasaOS Compose, песочницы Linux без `sshd` и чистый Go PTY-терминал, конструктор прокси в стиле PassWall (VLESS REALITY/Vision, Hysteria 2, WireGuard), общий центр TLS/ACME, TOTP 2FA, Multi-VPS и декларативная спецификация `core/v1`. |
| **`umbramux-features`** | `umbramux-features/` | **GPL-3.0** | Опциональный пакет инструментов: 6-мерная оценка рисков RPRX и усиление, тюнинг TCP BBR, Config Doctor и центр диагностики VPS `[80]`. `umbramux-core` на 100% автономен и работает без этого блока. |

---

## 2. 5-уровневая отказоустойчивая система локализации

- **18 стандартных публичных языков**: встроенные `en-US` и `zh-TW` работают сразу из коробки, а остальные 16 языков подгружаются по требованию из внешних JSON-пакетов без раздувания бинарного файла.
- **Защита от рассинхронизации**: 18 независимых областей `scope_versions` и контроль контрольных сумм FNV-1a `src_hash` обеспечивают 5-уровневую изоляцию сбоев — устаревшая или повреждённая строка безопасно откатывается к `en-US` без поломки остальных разделов.
- **Библиотека пользовательских языков (Уровень 2)**: до 99 локальных пакетов (`A–Z`, включая `custom.json`) с горячей перезагрузкой из панели.
- **Автономная установка**: для изолированных серверов без доступа к GitHub поддерживается офлайн-архив `UMBRAMUX_LOCALE_BUNDLE`.

---

## 3. Установка в одну строку (Linux VPS)

**Публичный репозиторий:**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Приватный репозиторий (с GitHub PAT `Contents: Read`):**
```bash
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN
```

**Офлайн-установка языковых пакетов (air-gapped VPS):**
```bash
export UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

---

## 4. Краткий справочник CLI и официальная документация (EN)

```bash
um-ui                        # Открыть интерактивную 9-раздельную SSH-консоль
umbramux info                # Показать карточку входа Web UI (URL / пользователь / 2FA)
umbramux version             # Показать единый манифест v0.6.4 (20261229)
umbramux verify              # Проверить manifest.json и SHA-256 всех 3 блоков
umbramux port matrix         # Матрица внешних портов (direct/mux/raw)
umbramux node build --kernel xray --protocol vless-reality --port 443 --start
umbramux cert list           # Общий центр сертификатов TLS/ACME
umbramux config export       # Экспортировать декларативную спецификацию core/v1
umbramux rescue              # Карта путей на диске и восстановление без зависимостей
```

- Главная документация (EN): [`README.md`](../../README.md)
- Карта репозитория и модулей: [`REPO_MAP.md`](../../REPO_MAP.md)
- Руководство по ядру `umbramux-core`: [`umbramux-core/README.md`](../../umbramux-core/README.md)
- Руководство по эксплуатации: [`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- Управление и версионирование: [`GOVERNANCE.md`](../../GOVERNANCE.md)
- История изменений: [`CHANGELOG.md`](../../CHANGELOG.md)
