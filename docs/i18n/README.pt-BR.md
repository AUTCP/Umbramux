<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

# Umbramux (`v1.0.0` · `20270101`)

> **Documentação principal**: [English (Instalação rápida)](../../README.md) · [**English (Guia completo)**](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**Galeria UI & SSH**](../SHOWCASE.md)  
> **Capas localizadas**: [**简体中文**](README.zh-CN.md) · [**繁體中文**](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · **Português (BR)** · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)  
> *Nota: O guia técnico completo é mantido apenas em inglês e chinês simplificado. Esta página é uma capa simplificada baseada em `README.md`; para ler a documentação completa em português, use a tradução nativa do navegador em [`docs/GUIDE.md`](../GUIDE.md).*

> [!IMPORTANT]
> **Leia antes de instalar — Status de desenvolvimento e avisos:** O Umbramux continua em evolução ativa. Verifique [**Avisos oficiais (`notices/announcement.md`)**](../../notices/announcement.md) e [**Status atual de desenvolvimento (`notices/dev-status.md`)**](../../notices/dev-status.md) antes de implantar para conferir novidades e limitações conhecidas.

**Umbramux** é um roteador modular de portas L4 no host, orquestrador de proxies multinúcleo, central de apps e runtimes e painel Web UI monocromático — construído estritamente sobre a **biblioteca padrão do Go** (zero dependências externas de Go em tempo de execução).

<p align="center">
  <a href="../SHOWCASE.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/overview-en-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="../assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI Overview" src="../assets/screenshots/overview-en-dark.jpg" width="100%">
    </picture>
  </a>
</p>

> *Prefere ver o produto pronto direto?* [**Galeria completa da Web UI e console SSH de 9 categorias (EN)**](../SHOWCASE.md) · [**简体中文图览**](../SHOWCASE.zh-CN.md) · [**繁體中文圖覽**](../SHOWCASE.zh-TW.md)

## Instalação rápida (Linux VPS)

Execute em uma sessão SSH `root` no Ubuntu, Debian, CentOS, Rocky ou Alpine Linux. O instalador valida Docker Engine + Compose v2, baixa os pacotes para a arquitetura (ou compila do código-fonte), verifica SHA-256, inicia `umbramux-portd` + `umbramux-core` e exibe o cartão de login.

**Última versão padrão (Recomendado — todos os 3 componentes):**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Instalar versão específica, edição ou desinstalar:**
```bash
# Instalar uma tag de lançamento específica (ex.: v1.0.0)
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Instalação pura MPL-2.0 (apenas umbramux-ui + umbramux-core, sem o pacote GPL-3.0 opcional)
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Pré-selecionar idioma (ex.: pt-BR)
UMBRAMUX_LANG=pt-BR bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Desinstalar serviços (preserva configurações, certificados e dados em /opt/umbramux)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

**Atalhos diários:** `um-ui` (console SSH interativo) · `umbramux info` (cartão de login) · `umbramux verify` (verificação SHA-256) · `umbramux rescue` (resgate sem dependências).

## Arquitetura e caminhos principais

O Umbramux é dividido em três blocos independentes integrados via `pkg/contract` sobre Unix Socket IPC autenticado:

| Bloco | Caminho no repositório | Licença |
|---|---|---|
| **`umbramux-ui`** | Raiz `/` (`webui/`, `locales/`, `cli/`, `cmd/`) | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/` (`portd`, Docker, TLS, API) | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/` (BBR e diagnósticos opcionais) | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/` (SemVer, IPC e esquema i18n compartilhados) | **MPL-2.0** |

**Layout na VPS**: `/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

## Dependências upstream e fontes dos núcleos

O Umbramux compila com **zero dependências externas de Go** e orquestra contêineres open source via **Docker Engine + Compose v2**, **Linux systemd/OpenRC** e **ACME TLS**.

**Núcleos proxy — Edição Standard (5 núcleos principais):**
- **Xray-core** (`ghcr.io/xtls/xray-core`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- **Sing-box** (`ghcr.io/sagernet/sing-box`) — [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- **Hysteria 2** (`tobyxdd/hysteria`) — [github.com/apernet/hysteria](https://github.com/apernet/hysteria)
- **NaiveProxy** (`tinyserve/naiveproxy`) — [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)
- **WireGuard** (`lscr.io/linuxserver/wireguard`) — [wireguard.com](https://www.wireguard.com/)

**Núcleos proxy e legados — Edição Full:**
- **Mihomo / Clash Meta** (`metacubex/mihomo`) — [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- **TUIC v5** (`itsusinn/tuic-server`) — [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic)
- **Shadowsocks-Rust** (`ghcr.io/shadowsocks/ssserver-rust`) — [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust)
- **OpenVPN Server** (`hwdsl2/openvpn-server`) — [openvpn.net](https://openvpn.net/)
- **V2Ray-core v4 / v5** (`v2fly/v2fly-core`) — [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core)
- **Ramos legados Xray-core** (`ghcr.io/xtls/xray-core:26.3.27`, `teddysun/xray:1.8.24`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)

**Web, runtimes, bancos de dados e App Store integrado:**
- **Standard**: [Nginx](https://nginx.org/), [Caddy](https://caddyserver.com/), [Python](https://www.python.org/), [Go](https://go.dev/), [Node.js](https://nodejs.org/), [GNU Bash](https://www.gnu.org/software/bash/), [Redis](https://redis.io/), além dos modelos [OpenSpeedTest](https://openspeedtest.com), [FileBrowser](https://filebrowser.org), [Uptime Kuma](https://uptime.kuma.pet), [vlmcsd](https://github.com/Wind4/vlmcsd) e [Halo CMS](https://www.halo.run).
- **Full**: [HAProxy](https://www.haproxy.org/), [Apache HTTP Server](https://httpd.apache.org/), [GCC / C++](https://gcc.gnu.org/), [PHP](https://www.php.net/), [Rust](https://www.rust-lang.org/), [MySQL](https://www.mysql.com/), [MariaDB](https://mariadb.org/), [PostgreSQL](https://www.postgresql.org/), [WordPress](https://wordpress.org/) e [Alpine Linux](https://www.alpinelinux.org/).

## Doações e compromisso Open Source

Todos os projetos do **Project AU** permanecerão **gratuitos e de código aberto**, sem planos pagos ou paywalls.

Para ser transparente, manter servidores de teste e custos de tokens de IA envolve gastos reais para um desenvolvedor independente. Ainda assim, gerenciar doações agora dá mais trabalho do que retorno, então **não abriremos canais de doação até que este repositório atinja pelo menos 1.000 estrelas**.

Se o Umbramux for útil para você, considere apoiar diretamente os projetos open source upstream listados acima — ou assine uma boa ferramenta de IA para você.

## Licença

- **`umbramux-ui` (raiz), `umbramux-core/`, `pkg/contract/`**: [**MPL-2.0**](../../LICENSE) (compatível com GPL-3.0 Larger Works conforme MPL-2.0 §3.3).
- **`umbramux-features/` e `umbramux-aio`**: [**GPL-3.0**](../../umbramux-features/LICENSE). Sem `umbramux-features`, o `umbramux-core` opera de forma 100% independente.

## Documentação aprofundada e referências

[English Full Guide](../GUIDE.md) · [简体中文完整技术指南](../GUIDE.zh-CN.md) · [UI & SSH Showcase](../SHOWCASE.md) · [Origin Story](../ORIGIN_STORY.md) · [Dev Logs](../dev-logs/README.md) · [Core Package Map](../../umbramux-core/README.md) · [Production Operations](../../umbramux-core/OPERATIONS.md) · [Ports & TLS](../../umbramux-core/docs/ports-and-tls.md) · [Security & IPC](../../umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [Repository Map](../../REPO_MAP.md) · [Governance](../../GOVERNANCE.md) · [Changelog](../../CHANGELOG.md)
