#!/usr/bin/env bash
set -euo pipefail

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[0;33m'
CYAN='\033[0;36m'
PLAIN='\033[0m'

UMBRAMUX_REPO="${UMBRAMUX_REPO:-AUTCP/Umbramux}"
UMBRAMUX_VERSION="${UMBRAMUX_VERSION:-latest}"
GITHUB_TOKEN="${GITHUB_TOKEN:-}"
DATA_DIR="${UMBRAMUX_DATA_DIR:-/opt/umbramux}"
LAUNCHER_BIN="${DATA_DIR}/bin/umbramux"
MAIN_BIN="/usr/local/bin/umbramux"
UI_BIN="/usr/local/bin/um-ui"
PROFILE_HINT="/etc/profile.d/umbramux-hint.sh"
CORE_SERVICE_FILE="/etc/systemd/system/umbramux-core.service"
PORTD_SERVICE_FILE="/etc/systemd/system/umbramux-portd.service"
AIO_SERVICE_FILE="/etc/systemd/system/umbramux-aio.service"
INSTALL_LANG="${UMBRAMUX_LANG:-}"
INSTALL_FEATURES="${UMBRAMUX_INSTALL_FEATURES:-1}"
INSTALL_ROLE="${UMBRAMUX_ROLE:-}"
INSTALL_MASTER_ENDPOINT="${UMBRAMUX_MASTER_ENDPOINT:-}"
INSTALL_SPEC_FILE="${UMBRAMUX_SPEC_FILE:-}"
UMBRAMUX_LOCALE_BUNDLE="${UMBRAMUX_LOCALE_BUNDLE:-}"
IS_FRESH_INSTALL=0

msg() {
    local en="$1"
    local zh="$2"
    if [[ "${INSTALL_LANG}" == "zh-TW" ]] || [[ "${INSTALL_LANG}" == "zh-CN" ]]; then
        printf "%s" "${zh}"
    else
        printf "%s" "${en}"
    fi
}

log_info() { echo -e "${GREEN}[INFO]${PLAIN} $*"; }
log_warn() { echo -e "${YELLOW}[WARN]${PLAIN} $*"; }
log_err()  { echo -e "${RED}[ERR ]${PLAIN} $*" >&2; }

has_tty() {
    [[ -z "${UMBRAMUX_NONINTERACTIVE:-}" ]] && [[ -c /dev/tty ]] && ( : </dev/tty ) 2>/dev/null
}

tty_read() {
    local __var="$1"
    local __prompt="$2"
    local __val=""
    printf "%s" "${__prompt}" >/dev/tty
    IFS= read -r __val </dev/tty || true
    printf -v "${__var}" "%s" "${__val}"
}

detect_install_state() {
    if [[ ! -f "${LAUNCHER_BIN}" ]] && [[ ! -f "${MAIN_BIN}" ]] && [[ ! -f "${DATA_DIR}/config.json" ]]; then
        IS_FRESH_INSTALL=1
    else
        IS_FRESH_INSTALL=0
    fi
    if [[ -z "${INSTALL_LANG}" ]] && [[ -f "${DATA_DIR}/config.json" ]]; then
        if grep -qE '"(cli_language|language)"[[:space:]]*:[[:space:]]*"zh-TW"' "${DATA_DIR}/config.json" 2>/dev/null; then
            INSTALL_LANG="zh-TW"
        else
            INSTALL_LANG="en"
        fi
    fi
}

prompt_fresh_install_preflight() {
    if [[ "${IS_FRESH_INSTALL}" -ne 1 ]]; then
        local old_ver="unknown"
        if [[ -x "${MAIN_BIN}" ]]; then
            old_ver="$("${MAIN_BIN}" version 2>/dev/null | head -n1 || echo "unknown")"
        fi
        log_info "$(msg "Existing installation detected (${old_ver}); upgrading modular 3-component packages with SHA-256 manifest verification." \
                        "偵測到已安裝環境 (${old_ver})，將升級三大獨立組件程序包並自動校驗 SHA-256 清單。")"
        return
    fi

    if ! has_tty; then
        [[ -z "${INSTALL_LANG}" ]] && INSTALL_LANG="en"
        return
    fi

    if [[ -z "${INSTALL_LANG}" ]]; then
        while true; do
            echo -e "\n${CYAN}============================================================${PLAIN}" >/dev/tty
            echo -e "${GREEN}  Umbramux Modular Installer - Fresh Install / 模块化安装程序${PLAIN}" >/dev/tty
            echo -e "${CYAN}============================================================${PLAIN}" >/dev/tty
            echo -e "  [Locale Tags & 5-Level Guard / 多语言标签与防护机制说明]" >/dev/tty
            echo -e "  * Root Language         : Native English master source (en-US). / 原生英语根主档。" >/dev/tty
            echo -e "  * Plugin Follow · Latest: Built-in Track 1 (zh-CN / zh-TW), synced incrementally every release. / 内置跟随语系，每次小版本增量同步。" >/dev/tty
            echo -e "  * Stagnate · compatible : External Track 2 pack frozen between major syncs, safely guarded. / 外置冻结语系，大版本重构时同步，平由防护机制兼容运行。" >/dev/tty
            echo -e "  * 5-Level Safety Guard  : File -> Surface -> 18 Scopes -> Per-Key -> FNV-1a src_hash drift check; zh-TW -> zh-CN -> en-US (ms-MY -> id-ID -> en-US). / 5 级防崩溃退格与原文哈希校验，缺包或漂移自动回退不白屏。" >/dev/tty
            echo -e "${CYAN}------------------------------------------------------------${PLAIN}" >/dev/tty
            echo -e "   1. English (United States) (Renew : v1.0.0 · Root Language)" >/dev/tty
            echo -e "   2. 简体中文（中国） (Renew : v1.0.0 · Plugin Follow · Latest)" >/dev/tty
            echo -e "   3. 繁體中文（台灣） (Renew : v1.0.0 · Plugin Follow · Latest)" >/dev/tty
            echo -e "   4. Русский (Россия) (Renew : v0.9.6 · Stagnate · compatible)" >/dev/tty
            echo -e "   5. فارسی (ایران) [RTL] (Renew : v0.9.6 · Stagnate · compatible)" >/dev/tty
            echo -e "   6. العربية (السعودية) [RTL] (Renew : v0.9.6 · Stagnate · compatible)" >/dev/tty
            echo -e "   7. Türkçe (Türkiye) (Renew : v0.9.6 · Stagnate · compatible)" >/dev/tty
            echo -e "   8. 日本語（日本） (Renew : v0.9.6 · Stagnate · compatible)" >/dev/tty
            echo -e "   9. 한국어（대한민국） (Renew : v0.9.6 · Stagnate · compatible)" >/dev/tty
            echo -e "  10. Tiếng Việt (Việt Nam) (Renew : v0.9.6 · Stagnate · compatible)" >/dev/tty
            echo -e "  11. ภาษาไทย (ประเทศไทย) (Renew : v0.9.6 · Stagnate · compatible)" >/dev/tty
            echo -e "  12. Bahasa Indonesia (Indonesia) (Renew : v0.9.6 · Stagnate · compatible)" >/dev/tty
            echo -e "  13. Bahasa Melayu (Malaysia) (Renew : v0.9.6 · Stagnate · compatible)" >/dev/tty
            echo -e "  14. हिन्दी (भारत) (Renew : v0.9.6 · Stagnate · compatible)" >/dev/tty
            echo -e "  15. Español (Latinoamérica) (Renew : v0.9.6 · Stagnate · compatible)" >/dev/tty
            echo -e "  16. Português (Brasil) (Renew : v0.9.6 · Stagnate · compatible)" >/dev/tty
            echo -e "  17. Deutsch (Deutschland) (Renew : v0.9.6 · Stagnate · compatible)" >/dev/tty
            echo -e "  18. Français (France) (Renew : v0.9.6 · Stagnate · compatible)" >/dev/tty
            echo -e "  19. עברית מקראית (Biblical Hebrew) [RTL] (Renew : v0.9.6 · Stagnate · compatible)" >/dev/tty
            echo -e "  20. Custom Language Library (custom.json / custom/*.json)" >/dev/tty
            echo -e "   0. Exit / Cancel Installation (退出 / 取消安装)" >/dev/tty
            local lang_choice=""
            tty_read lang_choice "Select Language / 请选择界面语言 [1-19 / 20 / 0 Exit, default 1]: "
            case "${lang_choice}" in
                0|00|q|Q)
                    log_info "Installation cancelled. / 已取消安装。"
                    exit 0
                    ;;
                19|עברית|עִברִית|עִבְרִית|Hebrew|hebrew|HEBREW|hbo|HBO|he|he-il|he-IL|ancient-hebrew|biblical-hebrew)
                    echo -e "  שלום, זרע אברהם" >/dev/tty
                    echo -e "${GREEN}[INFO]${PLAIN} Selected Biblical Hebrew (hbo) [RTL] (Bundled · 5-level fallback)." >/dev/tty
                    INSTALL_LANG="hbo"
                    break
                    ;;
                20|c|C|custom|CUSTOM)
                    echo -e "\n${CYAN}--- Custom Language Library (Level 2) / 自定义语言库（二级菜单） ---${PLAIN}" >/dev/tty
                    if [[ -d "${DATA_DIR}/locales/custom" ]] && ls "${DATA_DIR}/locales/custom/"*.json >/dev/null 2>&1; then
                        echo -e "Detected custom pack(s) in ${DATA_DIR}/locales/custom/ (已检测到自定义语言包):" >/dev/tty
                        ls -1 "${DATA_DIR}/locales/custom/"*.json | sort -f | head -n 98 >/dev/tty
                        echo -e "Continue installation in English and select your custom pack inside 'um-ui' -> [13] -> [20] (or Web UI Settings)." >/dev/tty
                        echo -e "提示：可先以默认语言完成安装，再通过 'um-ui' -> [13] -> [20] 或 Web UI 设置启用自定义语言包。" >/dev/tty
                    else
                        echo -e "${YELLOW}[INFO]${PLAIN} No user custom locale files exist yet. / 尚未检测到用户自定义语言文件。" >/dev/tty
                        echo -e "  1) After install, a reference en-US template is created at: ${DATA_DIR}/locales/custom.json (安装后自动生成英文参考模板)" >/dev/tty
                        echo -e "  2) Drop up to 98 .json packs (A-Z sorted) into: ${DATA_DIR}/locales/custom/ (可放入最多 98 份自定义 JSON 语言包)" >/dev/tty
                        echo -e "  3) Manage, switch, or reset to en-US anytime via 'um-ui' -> [13] -> [20] or Web UI Settings. (可随时切换或重置为英文)" >/dev/tty
                    fi
                    continue
                    ;;
                1|01|en|en-US|en-us|"")
                    INSTALL_LANG="en"
                    break
                    ;;
                2|02|zh-CN|zh-cn)
                    echo -e "${GREEN}[INFO]${PLAIN} Selected zh-CN (Built-in Track 1 · Plugin Follow · Latest; falls back to en-US). / 已选择简体中文（内置跟随语系 · 最新同步，缺漏自动回退 en-US）。" >/dev/tty
                    INSTALL_LANG="zh-CN"
                    break
                    ;;
                3|03|zh-TW|zh-tw|zh|tw)
                    INSTALL_LANG="zh-TW"
                    break
                    ;;
                4|04|ru|ru-RU)   INSTALL_LANG="ru-RU"; break ;;
                5|05|fa|fa-IR)   INSTALL_LANG="fa-IR"; break ;;
                6|06|ar|ar-SA)   INSTALL_LANG="ar-SA"; break ;;
                7|07|tr|tr-TR)   INSTALL_LANG="tr-TR"; break ;;
                8|08|ja|ja-JP)   INSTALL_LANG="ja-JP"; break ;;
                9|09|ko|ko-KR)   INSTALL_LANG="ko-KR"; break ;;
                10|vi|vi-VN)     INSTALL_LANG="vi-VN"; break ;;
                11|th|th-TH)     INSTALL_LANG="th-TH"; break ;;
                12|id|id-ID)     INSTALL_LANG="id-ID"; break ;;
                13|ms|ms-MY)     INSTALL_LANG="ms-MY"; break ;;
                14|hi|hi-IN)     INSTALL_LANG="hi-IN"; break ;;
                15|es|es-419)    INSTALL_LANG="es-419"; break ;;
                16|pt|pt-BR)     INSTALL_LANG="pt-BR"; break ;;
                17|de|de-DE)     INSTALL_LANG="de-DE"; break ;;
                18|fr|fr-FR)     INSTALL_LANG="fr-FR"; break ;;
                *)
                    echo -e "${YELLOW}[WARN]${PLAIN} Invalid option. Please enter 1-18, 19, 20, or 0 to exit. / 无效选项，请输入 1-18、19、20 或 0 退出。" >/dev/tty
                    ;;
            esac
        done
    else
        case "${INSTALL_LANG}" in
            zh|zh-TW|zh-tw|tw) INSTALL_LANG="zh-TW" ;;
            zh-CN|zh-cn) INSTALL_LANG="zh-CN" ;;
            aether|Aether|AETHER|x-aether) INSTALL_LANG="en" ;;
            *) ;;
        esac
    fi

    local confirm=""
    tty_read confirm "$(msg "Umbramux is not installed yet. Install modular packages (umbramux-ui / umbramux-core / umbramux-features) now? [Y/n]: " \
                            "尚未安裝 Umbramux，是否立即安裝三大獨立組件程序包 (umbramux-ui / umbramux-core / umbramux-features)？[Y/n]: ")"
    if [[ "${confirm}" =~ ^[Nn]$ ]]; then
        log_info "$(msg "Installation cancelled." "已取消安裝。")"
        exit 0
    fi

    if [[ -z "${UMBRAMUX_INSTALL_FEATURES:-}" ]]; then
        local feat_ans=""
        tty_read feat_ans "$(msg "Also install optional umbramux-features pack (Exposure Risk Scorer / TCP BBR / VPS Diagnostics)? [Y/n]: " \
                                 "是否同時安裝選配附帶包 umbramux-features (暴露風險評分 / TCP BBR / VPS 體檢)？[Y/n]: ")"
        if [[ "${feat_ans}" =~ ^[Nn]$ ]]; then
            INSTALL_FEATURES=0
        else
            INSTALL_FEATURES=1
        fi
    fi
}

require_root() {
    if [[ "${EUID:-$(id -u)}" -ne 0 ]]; then
        log_err "Please run this script as root (sudo bash install.sh)"
        exit 1
    fi
}

detect_arch() {
    case "$(uname -m)" in
        x86_64|amd64)   echo "amd64" ;;
        aarch64|arm64)  echo "arm64" ;;
        armv7l|armv7)   echo "armv7" ;;
        *)
            log_err "Unsupported CPU architecture: $(uname -m)"
            exit 1
            ;;
    esac
}

install_base_deps() {
    if command -v apt-get >/dev/null 2>&1; then
        apt-get update -y >/dev/null
        apt-get install -y curl tar ca-certificates >/dev/null
    elif command -v dnf >/dev/null 2>&1; then
        dnf install -y curl tar ca-certificates >/dev/null
    elif command -v yum >/dev/null 2>&1; then
        yum install -y curl tar ca-certificates >/dev/null
    elif command -v apk >/dev/null 2>&1; then
        apk add --no-cache curl tar ca-certificates bash >/dev/null
    fi
}

ensure_docker() {
    local ver="${1:-}"
    if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
        log_info "Docker Engine and Docker Compose v2 detected."
        return
    fi
    log_warn "Umbramux ${ver} runs in Pure Docker orchestration mode; installing Docker Engine and Compose..."
    curl -fsSL https://get.docker.com | sh
    if command -v systemctl >/dev/null 2>&1; then
        systemctl enable --now docker || true
    fi
}

gh_api_get() {
    local url="$1"
    if [[ -n "${GITHUB_TOKEN}" ]]; then
        curl -fsSL -H "Authorization: Bearer ${GITHUB_TOKEN}" -H "Accept: application/vnd.github+json" "${url}" 2>/dev/null
    else
        curl -fsSL -H "Accept: application/vnd.github+json" "${url}" 2>/dev/null
    fi
}

gh_download_file() {
    local url="$1"
    local out="$2"
    local accept="${3:-}"
    local -a headers=()
    if [[ -n "${GITHUB_TOKEN}" ]]; then
        headers+=(-H "Authorization: Bearer ${GITHUB_TOKEN}")
    fi
    if [[ -n "${accept}" ]]; then
        headers+=(-H "Accept: ${accept}")
    fi
    curl -fsSL --retry 2 ${headers[@]+"${headers[@]}"} -o "${out}" "${url}" 2>/dev/null
}

resolve_version() {
    if [[ "${UMBRAMUX_VERSION}" != "latest" ]]; then
        echo "${UMBRAMUX_VERSION}"
        return
    fi
    local tag
    tag="$(gh_api_get "https://api.github.com/repos/${UMBRAMUX_REPO}/releases/latest" \
        | grep -oE '"tag_name":[[:space:]]*"[^"]+"' | head -n1 | cut -d'"' -f4 || true)"
    if [[ -z "${tag}" ]]; then
        echo "v1.0.0"
    else
        echo "${tag}"
    fi
}

download_release_asset() {
    local rel_json="$1"
    local ver="$2"
    local asset_name="$3"
    local out_file="$4"

    if [[ -n "${GITHUB_TOKEN}" ]] && [[ -n "${rel_json}" ]]; then
        local asset_id=""
        local escaped_name="${asset_name//./\\.}"
        asset_id="$(printf "%s" "${rel_json}" | tr '\r\n' '  ' | tr '{' '\n' \
            | grep -E "\"name\"[[:space:]]*:[[:space:]]*\"${escaped_name}\"" \
            | grep -oE 'releases/assets/[0-9]+' | head -n1 | grep -oE '[0-9]+' || true)"
        if [[ -n "${asset_id}" ]]; then
            local api_asset_url="https://api.github.com/repos/${UMBRAMUX_REPO}/releases/assets/${asset_id}"
            if gh_download_file "${api_asset_url}" "${out_file}" "application/octet-stream"; then
                return 0
            fi
        fi
    fi

    local url="https://github.com/${UMBRAMUX_REPO}/releases/download/${ver}/${asset_name}"
    if gh_download_file "${url}" "${out_file}"; then
        return 0
    fi
    return 1
}

build_components_from_source() {
    local src_dir="$1"
    local arch="$2"
    local stage_dir="$3"

    local goarch="${arch}"
    local goarm=""
    if [[ "${arch}" == "armv7" ]]; then
        goarch="arm"
        goarm="7"
    fi

    mkdir -p "${stage_dir}/launcher" "${stage_dir}/umbramux-ui/assets" "${stage_dir}/umbramux-core" "${stage_dir}/umbramux-features"

    local mod_path
    mod_path="$(sed -n 's/^module[[:space:]]\+//p' "${src_dir}/go.mod" | head -n1)"
    local ldflags="-s -w"
    if [[ -n "${UMBRAMUX_REPO}" ]] && [[ -n "${mod_path}" ]]; then
        ldflags="${ldflags} -X ${mod_path}/umbramux-core/config.DefaultRepoSlug=${UMBRAMUX_REPO}"
    fi

    local build_cmd="go build -trimpath -buildvcs=false -ldflags='${ldflags}' -o /out/launcher/umbramux ./cmd/umbramux && \
go build -trimpath -buildvcs=false -ldflags='${ldflags}' -o /out/umbramux-ui/um-ui ./cmd/um-ui && \
go build -trimpath -buildvcs=false -ldflags='${ldflags}' -o /out/umbramux-core/umbramux-core ./umbramux-core/cmd/umbramux-core && \
go build -trimpath -buildvcs=false -ldflags='${ldflags}' -o /out/umbramux-core/umbramux-portd ./umbramux-core/cmd/umbramux-portd"
    if [[ "${INSTALL_FEATURES}" == "1" ]]; then
        build_cmd="${build_cmd} && go build -trimpath -buildvcs=false -ldflags='${ldflags}' -o /out/umbramux-features/umbramux-features ./umbramux-features/cmd/umbramux-features"
    fi

    if command -v docker >/dev/null 2>&1; then
        log_info "Compiling modular 3-component binaries (linux/${arch}) via Docker (golang:1.22-alpine)..."
        docker run --rm \
            -v "${src_dir}:/src:ro" \
            -v "${stage_dir}:/out" \
            -w /src \
            -e CGO_ENABLED=0 \
            -e GOOS=linux \
            -e GOARCH="${goarch}" \
            -e GOARM="${goarm}" \
            golang:1.22-alpine \
            sh -c "${build_cmd}"
        cp -R "${src_dir}/webui/assets/." "${stage_dir}/umbramux-ui/assets/"
        if [[ -d "${src_dir}/locales" ]]; then
            mkdir -p "${stage_dir}/umbramux-ui/assets/locales" "${stage_dir}/umbramux-ui/locales"
            for bcode in en-US zh-CN zh-TW; do
                if [[ -f "${src_dir}/locales/${bcode}.json" ]]; then
                    cp "${src_dir}/locales/${bcode}.json" "${stage_dir}/umbramux-ui/assets/locales/"
                fi
            done
            for lf in "${src_dir}/locales/"*.json; do
                [[ -f "${lf}" ]] || continue
                local lbase
                lbase="$(basename "${lf}")"
                if [[ "${lbase}" == "en-US.json" ]] || [[ "${lbase}" == "zh-CN.json" ]] || [[ "${lbase}" == "zh-TW.json" ]]; then
                    continue
                fi
                cp "${lf}" "${stage_dir}/umbramux-ui/locales/${lbase}"
            done
        fi
        if [[ -d "${src_dir}/templates/standard" ]]; then
            mkdir -p "${stage_dir}/umbramux-core/templates/standard"
            cp -R "${src_dir}/templates/standard/." "${stage_dir}/umbramux-core/templates/standard/"
        fi
        return 0
    fi

    if command -v go >/dev/null 2>&1; then
        log_info "Compiling modular 3-component binaries (linux/${arch}) with local Go toolchain..."
        (
            cd "${src_dir}"
            CGO_ENABLED=0 GOOS=linux GOARCH="${goarch}" GOARM="${goarm}" go build -trimpath -buildvcs=false -ldflags="${ldflags}" -o "${stage_dir}/launcher/umbramux" ./cmd/umbramux
            CGO_ENABLED=0 GOOS=linux GOARCH="${goarch}" GOARM="${goarm}" go build -trimpath -buildvcs=false -ldflags="${ldflags}" -o "${stage_dir}/umbramux-ui/um-ui" ./cmd/um-ui
            CGO_ENABLED=0 GOOS=linux GOARCH="${goarch}" GOARM="${goarm}" go build -trimpath -buildvcs=false -ldflags="${ldflags}" -o "${stage_dir}/umbramux-core/umbramux-core" ./umbramux-core/cmd/umbramux-core
            CGO_ENABLED=0 GOOS=linux GOARCH="${goarch}" GOARM="${goarm}" go build -trimpath -buildvcs=false -ldflags="${ldflags}" -o "${stage_dir}/umbramux-core/umbramux-portd" ./umbramux-core/cmd/umbramux-portd
            if [[ "${INSTALL_FEATURES}" == "1" ]]; then
                CGO_ENABLED=0 GOOS=linux GOARCH="${goarch}" GOARM="${goarm}" go build -trimpath -buildvcs=false -ldflags="${ldflags}" -o "${stage_dir}/umbramux-features/umbramux-features" ./umbramux-features/cmd/umbramux-features
            fi
        )
        cp -R "${src_dir}/webui/assets/." "${stage_dir}/umbramux-ui/assets/"
        if [[ -d "${src_dir}/locales" ]]; then
            mkdir -p "${stage_dir}/umbramux-ui/assets/locales" "${stage_dir}/umbramux-ui/locales"
            for bcode in en-US zh-CN zh-TW; do
                if [[ -f "${src_dir}/locales/${bcode}.json" ]]; then
                    cp "${src_dir}/locales/${bcode}.json" "${stage_dir}/umbramux-ui/assets/locales/"
                fi
            done
            for lf in "${src_dir}/locales/"*.json; do
                [[ -f "${lf}" ]] || continue
                local lbase
                lbase="$(basename "${lf}")"
                if [[ "${lbase}" == "en-US.json" ]] || [[ "${lbase}" == "zh-CN.json" ]] || [[ "${lbase}" == "zh-TW.json" ]]; then
                    continue
                fi
                cp "${lf}" "${stage_dir}/umbramux-ui/locales/${lbase}"
            done
        fi
        if [[ -d "${src_dir}/templates/standard" ]]; then
            mkdir -p "${stage_dir}/umbramux-core/templates/standard"
            cp -R "${src_dir}/templates/standard/." "${stage_dir}/umbramux-core/templates/standard/"
        fi
        return 0
    fi

    return 1
}

ensure_custom_locale_slot() {
    mkdir -p "${DATA_DIR}/locales/custom"
    local custom_file="${DATA_DIR}/locales/custom.json"
    if [[ ! -f "${custom_file}" ]]; then
        cat > "${custom_file}" <<'EOF'
{
  "_umbramux_custom_locale": false,
  "meta": {
    "code": "custom",
    "name": "Custom Template (en-US Reference)",
    "dir": "ltr",
    "fallback": "en-US",
    "pack_version": "1.0.0"
  },
  "scope_versions": {
    "cli_core": 1,
    "cli_1x": 1,
    "cli_2x": 1,
    "cli_3x": 1,
    "cli_4x": 1,
    "cli_5x": 1,
    "cli_6x": 1,
    "cli_7x": 1,
    "cli_8x": 1,
    "cli_9x": 1,
    "ui_chrome": 1,
    "tab_overview": 1,
    "tab_proxy": 1,
    "tab_apps": 1,
    "tab_ports": 1,
    "tab_docker": 1,
    "tab_settings": 1,
    "console": 1
  },
  "cli": {
    "sec_1x": "-- [1x] System Overview, Config Doctor & Setup Wizard --------",
    "m_10": "10. System Status Overview & Host Legacy Path Scan",
    "m_13": "13. Switch Interface Language (en-US / zh-TW / Custom Pack)",
    "m_00": "00. Exit Console (Enter 00 / 0 / q)",
    "prompt_choice": "Enter option [10-91 / c,p,e / 00]: "
  },
  "ui": {
    "brand.sub": "Modular Proxy, Port & Container Control Deck",
    "nav.overview": "Overview",
    "nav.proxy": "Proxy Manager",
    "nav.sites": "App & Runtime Center",
    "nav.ports": "Ports & TLS",
    "nav.docker": "Docker & Sandbox",
    "nav.settings": "Settings & Diagnostics",
    "topbar.refresh": "Refresh",
    "topbar.sign_out": "Sign Out"
  },
  "phrases": {
    "Overview": "Overview",
    "Proxy Manager": "Proxy Manager",
    "App & Runtime Center": "App & Runtime Center",
    "Ports & TLS": "Ports & TLS",
    "Docker & Sandbox": "Docker & Sandbox"
  },
  "messages": {}
}
EOF
        chmod 0644 "${custom_file}" || true
    fi
}

install_bundled_locales() {
    local bundled_dir="${DATA_DIR}/components/umbramux-ui/locales"
    if [[ ! -d "${bundled_dir}" ]]; then
        return 0
    fi
    mkdir -p "${DATA_DIR}/locales" "${DATA_DIR}/locales/custom"
    local installed=0
    local lf="" base="" fsize=0
    for lf in "${bundled_dir}/"*.json; do
        [[ -f "${lf}" ]] || continue
        base="$(basename "${lf}")"
        if [[ "${base}" == "custom.json" ]] || [[ "${base}" == "en-US.json" ]] || [[ "${base}" == "zh-CN.json" ]] || [[ "${base}" == "zh-TW.json" ]]; then
            continue
        fi
        [[ "${base}" =~ ^[A-Za-z0-9_-]+\.json$ ]] || continue
        fsize="$(wc -c < "${lf}" 2>/dev/null || echo 0)"
        if (( fsize > 0 && fsize <= 2097152 )) && grep -q '"meta"' "${lf}" 2>/dev/null; then
            cp -f "${lf}" "${DATA_DIR}/locales/${base}"
            chmod 0644 "${DATA_DIR}/locales/${base}" || true
            installed=$((installed + 1))
        fi
    done
    if (( installed > 0 )); then
        log_info "Installed ${installed} bundled offline locale pack(s) to ${DATA_DIR}/locales/ (custom packs preserved)."
    fi
}

activate_staged_packages() {
    local stage_dir="$1"
    mkdir -p "${DATA_DIR}/bin" "${DATA_DIR}/components" "${DATA_DIR}/run"
    ensure_custom_locale_slot
    install -m 0755 "${stage_dir}/launcher/umbramux" "${LAUNCHER_BIN}.new"
    mv -f "${LAUNCHER_BIN}.new" "${LAUNCHER_BIN}"

    log_info "Installing independent component packages to ${DATA_DIR}/components/ with SHA-256 manifest..."
    "${LAUNCHER_BIN}" --data-dir "${DATA_DIR}" install-pkg umbramux-ui "${stage_dir}/umbramux-ui" >/dev/null
    install_bundled_locales
    "${LAUNCHER_BIN}" --data-dir "${DATA_DIR}" install-pkg umbramux-core "${stage_dir}/umbramux-core" >/dev/null
    if [[ -d "${DATA_DIR}/components/umbramux-core/templates/standard" ]]; then
        mkdir -p "${DATA_DIR}/templates/standard"
        cp -R "${DATA_DIR}/components/umbramux-core/templates/standard/." "${DATA_DIR}/templates/standard/"
    fi
    if [[ "${INSTALL_FEATURES}" == "1" ]] && [[ -d "${stage_dir}/umbramux-features" ]] && [[ -f "${stage_dir}/umbramux-features/umbramux-features" ]]; then
        "${LAUNCHER_BIN}" --data-dir "${DATA_DIR}" install-pkg umbramux-features "${stage_dir}/umbramux-features" >/dev/null
    elif [[ "${INSTALL_FEATURES}" == "0" ]] && [[ -d "${DATA_DIR}/components/umbramux-features" ]]; then
        "${LAUNCHER_BIN}" --data-dir "${DATA_DIR}" uninstall-pkg umbramux-features >/dev/null || true
    fi

    if "${LAUNCHER_BIN}" --data-dir "${DATA_DIR}" verify >/dev/null; then
        log_info "Component packages and manifest.json SHA-256 verification passed."
    else
        log_err "Component integrity verification failed:"
        "${LAUNCHER_BIN}" --data-dir "${DATA_DIR}" verify || true
        exit 1
    fi
}

fetch_external_locale_pack() {
    local rel_json="$1"
    local ver="$2"
    local tmpdir="$3"
    mkdir -p "${DATA_DIR}/locales"

    if [[ -n "${UMBRAMUX_LOCALE_BUNDLE}" ]]; then
        if [[ -f "${UMBRAMUX_LOCALE_BUNDLE}" ]]; then
            local bdir="${tmpdir}/locale-bundle"
            mkdir -p "${bdir}"
            if tar -xzf "${UMBRAMUX_LOCALE_BUNDLE}" -C "${bdir}" 2>/dev/null; then
                local installed=0
                local lf="" base="" fsize=0
                for lf in "${bdir}/"*.json; do
                    [[ -f "${lf}" ]] || continue
                    base="$(basename "${lf}")"
                    [[ "${base}" =~ ^[A-Za-z0-9_-]+\.json$ ]] || continue
                    fsize="$(wc -c < "${lf}" 2>/dev/null || echo 0)"
                    if (( fsize > 0 && fsize <= 2097152 )) && grep -q '"meta"' "${lf}" 2>/dev/null; then
                        cp -f "${lf}" "${DATA_DIR}/locales/${base}"
                        chmod 0644 "${DATA_DIR}/locales/${base}" || true
                        installed=$((installed + 1))
                    fi
                done
                log_info "Installed ${installed} offline locale pack(s) from UMBRAMUX_LOCALE_BUNDLE."
            else
                log_warn "Failed to extract UMBRAMUX_LOCALE_BUNDLE (${UMBRAMUX_LOCALE_BUNDLE}); built-in en-US/zh-CN/zh-TW fallback remains active. / 离线语言合集解压失败，内置 en-US/zh-CN/zh-TW 安全回退仍正常生效。"
            fi
        else
            log_warn "UMBRAMUX_LOCALE_BUNDLE file not found (${UMBRAMUX_LOCALE_BUNDLE}); continuing with safe fallback. / 未找到离线语言合集文件，将继续使用内置安全回退。"
        fi
        return 0
    fi

    local code="${INSTALL_LANG:-}"
    case "${code}" in
        ""|en|en-US|zh-CN|zh-TW|aether|custom)
            return 0
            ;;
    esac
    if [[ ! "${code}" =~ ^[A-Za-z0-9_-]+$ ]]; then
        return 0
    fi

    local dest="${DATA_DIR}/locales/${code}.json"
    if [[ -s "${dest}" ]]; then
        return 0
    fi

    local tmp_loc="${tmpdir}/locale-${code}.json"
    local fetched=0
    if download_release_asset "${rel_json}" "${ver}" "umbramux-locale-${code}.json" "${tmp_loc}"; then
        fetched=1
    elif gh_download_file "https://raw.githubusercontent.com/${UMBRAMUX_REPO}/main/locales/${code}.json" "${tmp_loc}"; then
        fetched=1
    fi

    if [[ "${fetched}" -eq 1 ]] && [[ -s "${tmp_loc}" ]]; then
        local fsize
        fsize="$(wc -c < "${tmp_loc}" 2>/dev/null || echo 0)"
        if (( fsize > 0 && fsize <= 2097152 )) && grep -q '"meta"' "${tmp_loc}" 2>/dev/null; then
            mv -f "${tmp_loc}" "${dest}"
            chmod 0644 "${dest}" || true
            log_info "Downloaded external locale pack (${code}) to ${dest}."
            return 0
        fi
        rm -f "${tmp_loc}"
    fi

    log_info "External locale pack (${code}) unavailable or offline; 5-level safe fallback remains active (download later via Web UI Settings -> Download External Pack). / 外置语言包 (${code}) 暂不可用或处于离线环境，已自动启用 5 级安全回退（可稍后在 Web UI 设置中按需下载）。"
    return 0
}

install_modular_packages() {
    local arch="$1"
    local ver="$2"
    UMBRAMUX_TMPDIR="$(mktemp -d)"
    trap 'rm -rf "${UMBRAMUX_TMPDIR:-}"' EXIT
    local tmpdir="${UMBRAMUX_TMPDIR}"
    local stage_dir="${tmpdir}/stage"
    mkdir -p "${stage_dir}/launcher" "${stage_dir}/umbramux-ui" "${stage_dir}/umbramux-core" "${stage_dir}/umbramux-features"

    log_info "Downloading prebuilt modular Umbramux ${ver} packages (linux/${arch})..."

    local rel_json=""
    if [[ -n "${GITHUB_TOKEN}" ]]; then
        rel_json="$(gh_api_get "https://api.github.com/repos/${UMBRAMUX_REPO}/releases/tags/${ver}" || true)"
    fi

    local prebuilt_ok=1
    if ! download_release_asset "${rel_json}" "${ver}" "umbramux-launcher-linux-${arch}.tar.gz" "${tmpdir}/launcher.tar.gz"; then
        prebuilt_ok=0
    elif ! download_release_asset "${rel_json}" "${ver}" "umbramux-ui-linux-${arch}.tar.gz" "${tmpdir}/umbramux-ui.tar.gz"; then
        prebuilt_ok=0
    elif ! download_release_asset "${rel_json}" "${ver}" "umbramux-core-linux-${arch}.tar.gz" "${tmpdir}/umbramux-core.tar.gz"; then
        prebuilt_ok=0
    fi

    if [[ "${prebuilt_ok}" -eq 1 ]]; then
        tar -xzf "${tmpdir}/launcher.tar.gz" -C "${stage_dir}/launcher"
        tar -xzf "${tmpdir}/umbramux-ui.tar.gz" -C "${stage_dir}/umbramux-ui"
        tar -xzf "${tmpdir}/umbramux-core.tar.gz" -C "${stage_dir}/umbramux-core"
        if [[ "${INSTALL_FEATURES}" == "1" ]]; then
            if download_release_asset "${rel_json}" "${ver}" "umbramux-features-linux-${arch}.tar.gz" "${tmpdir}/umbramux-features.tar.gz"; then
                tar -xzf "${tmpdir}/umbramux-features.tar.gz" -C "${stage_dir}/umbramux-features"
            else
                log_warn "Optional umbramux-features prebuilt asset unavailable; continuing with umbramux-ui and umbramux-core."
            fi
        fi
        activate_staged_packages "${stage_dir}"
        fetch_external_locale_pack "${rel_json}" "${ver}" "${tmpdir}"
        return
    fi

    log_warn "Prebuilt modular Release assets unavailable; falling back to source build..."

    if [[ -f "./go.mod" ]] && [[ -d "./umbramux-core/cmd/umbramux-core" ]] && [[ -d "./cmd/umbramux" ]]; then
        if build_components_from_source "$(pwd)" "${arch}" "${stage_dir}"; then
            activate_staged_packages "${stage_dir}"
            fetch_external_locale_pack "${rel_json}" "${ver}" "${tmpdir}"
            log_info "Built and installed modular component packages from local source."
            return
        fi
    fi

    mkdir -p "${tmpdir}/src"
    local fetched_ref=""
    for ref in "${ver}" "main"; do
        local tar_url="https://api.github.com/repos/${UMBRAMUX_REPO}/tarball/${ref}"
        log_info "Fetching source archive (${UMBRAMUX_REPO}@${ref})..."
        if gh_download_file "${tar_url}" "${tmpdir}/source.tar.gz" "application/vnd.github+json"; then
            fetched_ref="${ref}"
            break
        fi
    done

    if [[ -n "${fetched_ref}" ]]; then
        tar -xzf "${tmpdir}/source.tar.gz" -C "${tmpdir}/src"
        local src_dir
        src_dir="$(find "${tmpdir}/src" -mindepth 1 -maxdepth 1 -type d | head -n1)"
        if [[ -n "${src_dir}" ]] && [[ -f "${src_dir}/go.mod" ]]; then
            if build_components_from_source "${src_dir}" "${arch}" "${stage_dir}"; then
                activate_staged_packages "${stage_dir}"
                fetch_external_locale_pack "${rel_json}" "${ver}" "${tmpdir}"
                log_info "Built and installed modular component packages from source (${fetched_ref})."
                return
            fi
        fi
    fi

    log_err "Both prebuilt download and source build failed. Check UMBRAMUX_REPO=${UMBRAMUX_REPO} and token permissions."
    exit 1
}

setup_quick_shortcuts() {
    ln -sf "${LAUNCHER_BIN}" "${MAIN_BIN}"
    ln -sf "${DATA_DIR}/components/umbramux-ui/um-ui" "${UI_BIN}"
    if [[ -d /etc/profile.d ]]; then
        cat > "${PROFILE_HINT}" <<'EOF'
case "$-" in
    *i*)
        echo "[Umbramux] Quick Cmd: umbramux (core CLI) | um-ui (interactive console) | umbramux info | umbramux rescue"
        ;;
esac
EOF
        chmod 0644 "${PROFILE_HINT}" || true
    fi
    log_info "Installed CLI entrypoints: ${MAIN_BIN} (core CLI) and ${UI_BIN} (interactive console)."
}

print_quick_ref_bar() {
    echo -e "${CYAN}+------------------------------------------------------------${PLAIN}"
    echo -e "${CYAN}|${PLAIN} ${GREEN}Core CLI: umbramux <cmd>   |   Interactive UI Console: um-ui${PLAIN}"
    echo -e "${CYAN}|${PLAIN} Tip: Type 'um-ui' anytime to reopen the interactive console."
    echo -e "${CYAN}+------------------------------------------------------------${PLAIN}"
}

on_install_interrupt() {
    rm -f "${DATA_DIR}/run/.install_summary" 2>/dev/null || true
    echo ""
    if [[ -x "${MAIN_BIN}" ]] || [[ -x "${LAUNCHER_BIN}" ]]; then
        print_quick_ref_bar
    fi
    exit 130
}

restart_modular_services() {
    if ! command -v systemctl >/dev/null 2>&1; then
        return 0
    fi
    systemctl restart umbramux-portd || true
    sleep 0.5
    systemctl restart umbramux-core || true
}

setup_systemd() {
    mkdir -p "${DATA_DIR}"
    if ! command -v systemctl >/dev/null 2>&1; then
        log_warn "systemd not detected; run manually: umbramux portd serve & umbramux core serve"
        return
    fi

    if [[ -f "${AIO_SERVICE_FILE}" ]]; then
        systemctl disable --now umbramux-aio 2>/dev/null || true
        rm -f "${AIO_SERVICE_FILE}"
    fi

    cat > "${PORTD_SERVICE_FILE}" <<EOF
[Unit]
Description=Umbramux System Core - Host Outer L4 Port Router (umbramux-portd)
After=network-online.target docker.service
Wants=network-online.target docker.service

[Service]
Type=simple
ExecStart=${DATA_DIR}/components/umbramux-core/umbramux-portd --data-dir ${DATA_DIR} serve
Restart=on-failure
RestartSec=2s
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
EOF

    cat > "${CORE_SERVICE_FILE}" <<EOF
[Unit]
Description=Umbramux System Core - API, Docker & Proxy Orchestrator (umbramux-core)
After=network-online.target docker.service umbramux-portd.service
Wants=network-online.target docker.service umbramux-portd.service

[Service]
Type=simple
ExecStart=${DATA_DIR}/components/umbramux-core/umbramux-core --data-dir ${DATA_DIR} --no-embedded-router serve
Restart=on-failure
RestartSec=3s
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
EOF

    systemctl daemon-reload
    systemctl enable umbramux-portd umbramux-core
    restart_modular_services
    log_info "Enabled and started modular systemd services: umbramux-portd.service + umbramux-core.service"
}

post_install_doctor_and_wizard() {
    sleep 1
    "${MAIN_BIN}" --data-dir "${DATA_DIR}" setting lang "${INSTALL_LANG}" >/dev/null 2>&1 || true
    local cfg_pmode=""
    cfg_pmode="$(sed -n 's/.*"panel_mode"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "${DATA_DIR}/config.json" 2>/dev/null | head -n 1 || true)"
    if [[ "${cfg_pmode}" != "localhost_only" ]] && [[ "${cfg_pmode}" != "headless_cli" ]]; then
        if grep -qE '"sub_base_url"[[:space:]]*:[[:space:]]*"https?://127\.0\.0\.1' "${DATA_DIR}/config.json" 2>/dev/null; then
            "${MAIN_BIN}" --data-dir "${DATA_DIR}" setting detect-ip >/dev/null 2>&1 || true
        fi
    fi

    local svc_ok=1
    if command -v systemctl >/dev/null 2>&1; then
        if ! systemctl is-active --quiet umbramux-core || ! systemctl is-active --quiet umbramux-portd; then
            svc_ok=0
        fi
    fi

    local doctor_ok=1
    if [[ "${IS_FRESH_INSTALL}" -eq 0 ]]; then
        if ! "${MAIN_BIN}" --data-dir "${DATA_DIR}" doctor >/dev/null 2>&1; then
            doctor_ok=0
        fi
    fi

    if [[ "${doctor_ok}" -eq 0 ]] || [[ "${svc_ok}" -eq 0 ]]; then
        echo -e "\n${YELLOW}============================================================${PLAIN}"
        log_warn "Detected configuration mismatch or daemon startup issue."
        "${MAIN_BIN}" --data-dir "${DATA_DIR}" doctor || true
        echo -e "${CYAN}------------------------------------------------------------${PLAIN}"
        echo -e "  Best Fix #1 (Safe auto-repair):"
        echo -e "    ${GREEN}umbramux doctor --fix && systemctl restart umbramux-portd umbramux-core${PLAIN}"
        echo -e "  Best Fix #2 (Verify packages and zero-dep rescue):"
        echo -e "    ${GREEN}umbramux verify && umbramux rescue${PLAIN}"
        echo -e "${YELLOW}============================================================${PLAIN}\n"

        if has_tty; then
            local fix_ans=""
            tty_read fix_ans "Run safe auto-repair (umbramux doctor --fix) and restart services now? [Y/n]: "
            if [[ ! "${fix_ans}" =~ ^[Nn]$ ]]; then
                "${MAIN_BIN}" --data-dir "${DATA_DIR}" doctor --fix || true
                restart_modular_services
                log_info "Auto-repair and service restart complete."
            fi
        fi
    fi

    if [[ -n "${INSTALL_ROLE}" ]]; then
        if [[ -n "${INSTALL_MASTER_ENDPOINT}" ]]; then
            "${MAIN_BIN}" --data-dir "${DATA_DIR}" setting role "${INSTALL_ROLE}" "${INSTALL_MASTER_ENDPOINT}" || true
        else
            "${MAIN_BIN}" --data-dir "${DATA_DIR}" setting role "${INSTALL_ROLE}" || true
        fi
    fi

    if [[ -n "${INSTALL_SPEC_FILE}" ]] && [[ -f "${INSTALL_SPEC_FILE}" ]]; then
        log_info "Applying declarative core spec (${INSTALL_SPEC_FILE})..."
        "${MAIN_BIN}" --data-dir "${DATA_DIR}" config apply "${INSTALL_SPEC_FILE}" || true
        restart_modular_services
    fi

    local is_initialized=0
    if grep -qE '"initialized"[[:space:]]*:[[:space:]]*true' "${DATA_DIR}/config.json" 2>/dev/null; then
        is_initialized=1
    fi

    if [[ "${IS_FRESH_INSTALL}" -eq 1 ]] || [[ "${is_initialized}" -eq 0 ]]; then
        if has_tty; then
            log_info "$(msg "Launching Setup Wizard (Edition / Panel Mode / Bootstrap Node)..." \
                            "啟動初始化精靈 (版本規模 / 面板安全模式 / 初始代理節點)...")"
            UMBRAMUX_SUMMARY_HANDOFF=1 UMBRAMUX_INSTALLER_HANDLES_UFW=1 "${MAIN_BIN}" --data-dir "${DATA_DIR}" wizard --lang "${INSTALL_LANG:-en}" </dev/tty >/dev/tty 2>&1 || true
            restart_modular_services
            log_info "$(msg "Restarted umbramux-portd and umbramux-core with your new panel configuration." \
                            "已套用最新面板設定並重啟 umbramux-portd 與 umbramux-core。")"
            open_ufw_panel_ports
            print_summary
            local open_menu=""
            tty_read open_menu "$(msg "Open the Umbramux interactive console (um-ui) now? [Y/n]: " \
                                      "是否立即開啟 Umbramux 互動控制台 (um-ui)？[Y/n]: ")"
            if [[ ! "${open_menu}" =~ ^[Nn]$ ]]; then
                "${UI_BIN}" --data-dir "${DATA_DIR}" </dev/tty >/dev/tty 2>&1 || true
            fi
            print_quick_ref_bar
            return
        else
            log_info "$(msg "Non-interactive fresh install: generating initial admin credentials and one-time Root API Key..." \
                            "非互動式全新安裝：正在產生初始管理帳密與一次性 Root API Key...")"
            UMBRAMUX_SUMMARY_HANDOFF=1 "${MAIN_BIN}" --data-dir "${DATA_DIR}" setting bootstrap-credentials >/dev/null 2>&1 || true
            restart_modular_services
        fi
    fi

    open_ufw_panel_ports
    print_summary
}

open_ufw_panel_ports() {
    if ! command -v ufw >/dev/null 2>&1; then
        return 0
    fi
    if ! ufw status 2>/dev/null | grep -q "Status: active"; then
        return 0
    fi
    local cfg_file="${DATA_DIR}/config.json"
    if [[ ! -f "${cfg_file}" ]]; then
        return 0
    fi
    local pmode="" pport=""
    pmode="$(sed -n 's/.*"panel_mode"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "${cfg_file}" | head -n 1 || true)"
    pport="$(sed -n 's/.*"listen_addr"[[:space:]]*:[[:space:]]*"[^"]*:\([0-9]*\)".*/\1/p' "${cfg_file}" | head -n 1 || true)"
    local opened=""
    if [[ "${pmode}" == "random_high_port" ]] && [[ -n "${pport}" ]]; then
        ufw allow "${pport}/tcp" >/dev/null 2>&1 || true
        opened="${pport}/tcp "
    fi
    if [[ "${pmode}" == "port_443_sync" ]] || [[ "${pmode}" == "random_high_port" ]]; then
        ufw allow 443/tcp >/dev/null 2>&1 || true
        ufw allow 443/udp >/dev/null 2>&1 || true
        ufw allow 80/tcp >/dev/null 2>&1 || true
        opened="${opened}443/tcp 443/udp 80/tcp"
    fi
    if [[ -n "${opened}" ]]; then
        log_info "Detected active UFW firewall; opened: ${opened}"
    fi
}

uninstall_umbramux() {
    require_root
    log_warn "Removing Umbramux services and component packages (preserving configs, certs and stacks in ${DATA_DIR})..."
    if command -v systemctl >/dev/null 2>&1; then
        systemctl disable --now umbramux-core umbramux-portd umbramux-aio 2>/dev/null || true
        rm -f "${CORE_SERVICE_FILE}" "${PORTD_SERVICE_FILE}" "${AIO_SERVICE_FILE}"
        systemctl daemon-reload || true
    fi
    rm -rf "${DATA_DIR}/bin" "${DATA_DIR}/components" "${DATA_DIR}/manifest.json"
    rm -f "${MAIN_BIN}" "${UI_BIN}" "${PROFILE_HINT}"
    log_info "Umbramux packages removed. To purge all data and Docker stacks manually run: rm -rf ${DATA_DIR}"
}

print_summary() {
    echo -e "\n${CYAN}============================================================${PLAIN}"
    echo -e "${GREEN}  $(msg "Umbramux Modular 3-Component Installation Complete" "Umbramux 三組件模組化安裝完成")${PLAIN}"
    echo -e "${CYAN}============================================================${PLAIN}"
    "${MAIN_BIN}" --data-dir "${DATA_DIR}" version || true
    local setting_json=""
    setting_json="$("${MAIN_BIN}" --data-dir "${DATA_DIR}" setting show 2>/dev/null || true)"
    if [[ -n "${setting_json}" ]]; then
        printf "%s\n" "${setting_json}"
    fi
    "${MAIN_BIN}" --data-dir "${DATA_DIR}" setting summary --consume-handoff || true
    rm -f "${DATA_DIR}/run/.install_summary" 2>/dev/null || true
    local custom_locale_path="${DATA_DIR}/locales/custom.json"
    local custom_locale_state
    custom_locale_state="$(msg "Not Loaded" "未載入")"
    if printf "%s" "${setting_json}" | grep -qE '"loaded"[[:space:]]*:[[:space:]]*true'; then
        custom_locale_state="$(msg "Loaded" "已載入")"
    elif printf "%s" "${setting_json}" | grep -qE '"status"[[:space:]]*:[[:space:]]*"invalid"'; then
        custom_locale_state="$(msg "Invalid JSON (safe fallback)" "JSON 格式異常（已安全回退）")"
    fi
    echo -e "${CYAN}------------------------------------------------------------${PLAIN}"
    echo -e "  $(msg "Component Dir      " "組件安裝目錄       ") : ${GREEN}${DATA_DIR}/components/{umbramux-ui,umbramux-core,umbramux-features}${PLAIN}"
    echo -e "  $(msg "Release Manifest   " "發行清單校驗       ") : ${GREEN}${DATA_DIR}/manifest.json${PLAIN}  (verify: ${GREEN}umbramux verify${PLAIN})"
    echo -e "  $(msg "Custom Locale Slot " "專項自訂語言槽位   ") : ${GREEN}${custom_locale_path}${PLAIN} (${custom_locale_state})"
    echo -e "  $(msg "Compact Login Card " "極簡登入資訊卡片   ") : ${GREEN}umbramux info${PLAIN}"
    echo -e "  $(msg "Core CLI / Console " "核心指令 / 控制台  ") : ${GREEN}umbramux${PLAIN} | ${GREEN}um-ui${PLAIN}"
    echo -e "  $(msg "Raw Paths & Rescue " "零依賴災難救援     ") : ${GREEN}umbramux rescue${PLAIN}"
    echo -e "  $(msg "Daemon Status      " "雙核心服務狀態     ") : ${GREEN}systemctl status umbramux-portd umbramux-core${PLAIN}"
    echo -e "  $(msg "Live Logs          " "即時運行日誌       ") : ${GREEN}journalctl -u umbramux-core -u umbramux-portd -f${PLAIN}"
    echo -e "${CYAN}============================================================${PLAIN}"
    print_quick_ref_bar
    echo ""
}

main() {
    trap on_install_interrupt INT TERM
    if [[ "${1:-}" == "uninstall" ]]; then
        uninstall_umbramux
        exit 0
    fi
    require_root
    detect_install_state
    prompt_fresh_install_preflight
    install_base_deps
    local arch ver
    arch="$(detect_arch)"
    ver="$(resolve_version)"
    ensure_docker "${ver}"
    install_modular_packages "${arch}" "${ver}"
    setup_quick_shortcuts
    setup_systemd
    post_install_doctor_and_wizard
}

main "$@"
