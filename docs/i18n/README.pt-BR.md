# Umbramux (`v0.6.4` · `20261229`)

> **Idiomas**: [English](../../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · **Português (BR)** · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)
>
> **Aviso de manutenção**: este guia está sincronizado com a versão `v0.6.4` (`20261229`). A documentação oficial de referência é o [`README.md`](../../README.md) em inglês; as traduções são atualizadas em lançamentos principais.

**Umbramux** é uma plataforma modular construída estritamente sobre a biblioteca padrão do Go (zero dependências externas em tempo de execução) que reúne roteador L4 nativo de portas, orquestrador de proxies, compositor de stacks web e um painel de controle monocromático.

---

## 1. Arquitetura em Três Blocos

| Componente | Caminho no repositório | Licença | Responsabilidades principais |
|---|---|---|---|
| **`umbramux-ui`** | Raiz `/` (`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`) | **MPL-2.0** | Painel Web UI monocromático de tema duplo, pacotes externos `locales/*.json` com isolamento de falhas em 5 níveis, console SSH interativo em 9 categorias (`um-ui`), CLI unificada (`umbramux`), recuperação sem dependências e instalador (`install.sh`). |
| **`umbramux-core`** | `umbramux-core/` | **MPL-2.0** | Roteador externo L4 nativo em Go `umbramux-portd` (`direct`/`mux`/`raw`, travas de domínio 1-para-1, salto NAT) e daemon `umbramux-core`: 31 módulos (Standard 13 / Full 18), Loja de Apps e scanner estático de segurança CasaOS, sandboxes Linux sem `sshd` com console PTY em Go puro, construtor PassWall (VLESS REALITY/Vision, Hysteria 2, WireGuard), central TLS/ACME compartilhada, 2FA TOTP, Multi-VPS e especificação declarativa `core/v1`. |
| **`umbramux-features`** | `umbramux-features/` | **GPL-3.0** | Kit complementar opcional: pontuação de exposição RPRX em 6 dimensões e endurecimento, ajuste TCP BBR, Config Doctor e diagnóstico VPS `[80]`. O `umbramux-core` opera 100% de forma independente sem ele. |

---

## 2. Sistema Multilíngue com Isolamento de Falhas em 5 Níveis

- **18 idiomas padrão públicos**: `en-US` e `zh-TW` já vêm embutidos; os demais 16 idiomas são baixados sob demanda em pacotes JSON externos, preservando binários enxutos.
- **Proteção contra deriva**: 18 escopos `scope_versions` e validação FNV-1a `src_hash` garantem isolamento em 5 níveis — qualquer texto desatualizado ou corrompido recorre com segurança ao `en-US` sem afetar outras telas.
- **Biblioteca de idiomas personalizados (Nível 2)**: suporte para até 99 pacotes locais A–Z (incluindo `custom.json`) com recarga instantânea.
- **Instalação offline**: servidores isolados podem carregar todos os pacotes localmente via `UMBRAMUX_LOCALE_BUNDLE`.

---

## 3. Instalação em Uma Linha (Linux VPS)

**Repositório público:**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Repositório privado (com GitHub PAT `Contents: Read`):**
```bash
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN
```

**Instalação offline de pacotes de idioma:**
```bash
export UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

---

## 4. Referência Rápida da CLI e Documentação Oficial (EN)

```bash
um-ui                        # Abrir o console SSH interativo de 9 categorias
umbramux info                # Exibir cartão de login da Web UI (URL / usuário / 2FA)
umbramux version             # Mostrar manifesto unificado v0.6.4 (20261229)
umbramux verify              # Validar manifest.json e hashes SHA-256 dos 3 blocos
umbramux port matrix         # Exibir matriz de portas externas (direct/mux/raw)
umbramux node build --kernel xray --protocol vless-reality --port 443 --start
umbramux cert list           # Listar certificados TLS/ACME compartilhados
umbramux config export       # Exportar especificação declarativa core/v1
umbramux rescue              # Mapa de caminhos em disco e recuperação sem dependências
```

- Documentação principal (EN): [`README.md`](../../README.md)
- Mapa do repositório e módulos: [`REPO_MAP.md`](../../REPO_MAP.md)
- Guia do núcleo `umbramux-core`: [`umbramux-core/README.md`](../../umbramux-core/README.md)
- Manual de operações em produção: [`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- Governança e versionamento: [`GOVERNANCE.md`](../../GOVERNANCE.md)
- Histórico de versões: [`CHANGELOG.md`](../../CHANGELOG.md)
