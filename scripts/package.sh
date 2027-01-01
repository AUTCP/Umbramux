#!/usr/bin/env bash
set -euo pipefail

OUT_DIR="${OUT_DIR:-dist}"
TARGETS="${*:-linux/amd64 linux/arm64 linux/arm/7 darwin/arm64 windows/amd64}"
MODULE_PATH="$(sed -n 's/^module[[:space:]]\+//p' go.mod | head -n1)"
REPO_SLUG="${UMBRAMUX_REPO:-${GITHUB_REPOSITORY:-}}"
LDFLAGS="-s -w"
if [[ -n "${REPO_SLUG}" ]] && [[ -n "${MODULE_PATH}" ]]; then
    LDFLAGS="${LDFLAGS} -X ${MODULE_PATH}/umbramux-core/config.DefaultRepoSlug=${REPO_SLUG}"
fi

MASTER_VER="$(sed -n 's/^const Master = "\([^"]*\)".*/\1/p' pkg/contract/version.go | head -n1)"
BUILD_DATE="$(sed -n 's/^const BuildDate = "\([^"]*\)".*/\1/p' pkg/contract/version.go | head -n1)"
CONTRACT_VER="$(sed -n 's/^const ContractVersion = "\([^"]*\)".*/\1/p' pkg/contract/version.go | head -n1)"

if [[ -z "${MASTER_VER}" ]] || [[ -z "${BUILD_DATE}" ]] || [[ -z "${CONTRACT_VER}" ]]; then
    echo "ERROR: failed to read Master/BuildDate/ContractVersion from pkg/contract/version.go" >&2
    exit 1
fi

echo "==> Packaging Umbramux v${MASTER_VER} (${BUILD_DATE}) [Contract v${CONTRACT_VER}] into ${OUT_DIR}/"
mkdir -p "${OUT_DIR}"
OUT_ABS="$(cd "${OUT_DIR}" && pwd)"

write_comp_json() {
    local dst="$1"
    local id="$2"
    local kind="$3"
    local install_path="$4"
    local entrypoints_json="$5"
    cat > "${dst}" <<EOF
{
  "id": "${id}",
  "version": "${MASTER_VER}",
  "build_date": "${BUILD_DATE}",
  "contract_version": "${CONTRACT_VER}",
  "kind": "${kind}",
  "install_path": "${install_path}",
  "entrypoints": ${entrypoints_json}
}
EOF
}

pack_dir() {
    local src_dir="$1"
    local archive_base="$2"
    local goos="$3"
    if [[ "${goos}" == "windows" ]]; then
        (cd "${src_dir}" && zip -qr "${OUT_ABS}/${archive_base}.zip" .)
    else
        tar -czf "${OUT_ABS}/${archive_base}.tar.gz" -C "${src_dir}" .
    fi
}

STAGE_ROOT="$(mktemp -d)"
trap 'rm -rf "${STAGE_ROOT}"' EXIT

for target in ${TARGETS}; do
    IFS='/' read -r GOOS GOARCH GOARM <<< "${target}"
    suffix="${GOOS}-${GOARCH}"
    ext=""
    if [[ "${GOOS}" == "windows" ]]; then ext=".exe"; fi
    if [[ -n "${GOARM:-}" ]]; then suffix="${GOOS}-armv${GOARM}"; fi

    echo "--> Building target: ${suffix}"
    tdir="${STAGE_ROOT}/${suffix}"
    mkdir -p "${tdir}/launcher" "${tdir}/umbramux-ui/assets" "${tdir}/umbramux-core" "${tdir}/umbramux-features" "${tdir}/aio"

    CGO_ENABLED=0 GOOS="${GOOS}" GOARCH="${GOARCH}" GOARM="${GOARM:-}" \
        go build -trimpath -buildvcs=false -ldflags="${LDFLAGS}" -o "${tdir}/launcher/umbramux${ext}" ./cmd/umbramux
    cp LICENSE "${tdir}/launcher/LICENSE"

    CGO_ENABLED=0 GOOS="${GOOS}" GOARCH="${GOARCH}" GOARM="${GOARM:-}" \
        go build -trimpath -buildvcs=false -ldflags="${LDFLAGS}" -o "${tdir}/umbramux-ui/um-ui${ext}" ./cmd/um-ui
    cp -R webui/assets/. "${tdir}/umbramux-ui/assets/"
    if [[ -d "locales" ]]; then
        mkdir -p "${tdir}/umbramux-ui/assets/locales"
        for bcode in en-US zh-CN zh-TW; do
            if [[ -f "locales/${bcode}.json" ]]; then
                cp "locales/${bcode}.json" "${tdir}/umbramux-ui/assets/locales/"
            fi
        done
        mkdir -p "${tdir}/umbramux-ui/locales"
        (
            shopt -s nullglob
            for lf in locales/*.json; do
                base="$(basename "${lf}")"
                if [[ "${base}" == "en-US.json" ]] || [[ "${base}" == "zh-CN.json" ]] || [[ "${base}" == "zh-TW.json" ]]; then
                    continue
                fi
                cp "${lf}" "${tdir}/umbramux-ui/locales/${base}"
            done
        )
    fi
    cp LICENSE "${tdir}/umbramux-ui/LICENSE"
    write_comp_json "${tdir}/umbramux-ui/component.json" "umbramux-ui" "ui-product" "/opt/umbramux/components/umbramux-ui" '["um-ui", "assets/index.html"]'

    CGO_ENABLED=0 GOOS="${GOOS}" GOARCH="${GOARCH}" GOARM="${GOARM:-}" \
        go build -trimpath -buildvcs=false -ldflags="${LDFLAGS}" -o "${tdir}/umbramux-core/umbramux-core${ext}" ./umbramux-core/cmd/umbramux-core
    CGO_ENABLED=0 GOOS="${GOOS}" GOARCH="${GOARCH}" GOARM="${GOARM:-}" \
        go build -trimpath -buildvcs=false -ldflags="${LDFLAGS}" -o "${tdir}/umbramux-core/umbramux-portd${ext}" ./umbramux-core/cmd/umbramux-portd
    cp umbramux-core/LICENSE "${tdir}/umbramux-core/LICENSE"
    if [[ -d "templates/standard" ]]; then
        mkdir -p "${tdir}/umbramux-core/templates/standard"
        cp -R templates/standard/. "${tdir}/umbramux-core/templates/standard/"
    fi
    write_comp_json "${tdir}/umbramux-core/component.json" "umbramux-core" "core-service" "/opt/umbramux/components/umbramux-core" '["umbramux-core", "umbramux-portd"]'

    CGO_ENABLED=0 GOOS="${GOOS}" GOARCH="${GOARCH}" GOARM="${GOARM:-}" \
        go build -trimpath -buildvcs=false -ldflags="${LDFLAGS}" -o "${tdir}/umbramux-features/umbramux-features${ext}" ./umbramux-features/cmd/umbramux-features
    cp umbramux-features/LICENSE "${tdir}/umbramux-features/LICENSE"
    write_comp_json "${tdir}/umbramux-features/component.json" "umbramux-features" "feature-pack" "/opt/umbramux/components/umbramux-features" '["umbramux-features"]'

    CGO_ENABLED=0 GOOS="${GOOS}" GOARCH="${GOARCH}" GOARM="${GOARM:-}" \
        go build -trimpath -buildvcs=false -ldflags="${LDFLAGS}" -o "${tdir}/aio/umbramux-aio${ext}" ./cmd/umbramux-aio
    cp umbramux-features/LICENSE "${tdir}/aio/LICENSE"
    cp LICENSE "${tdir}/aio/LICENSE-umbramux.MPL-2.0"

    pack_dir "${tdir}/launcher"          "umbramux-launcher-${suffix}"  "${GOOS}"
    pack_dir "${tdir}/umbramux-ui"       "umbramux-ui-${suffix}"        "${GOOS}"
    pack_dir "${tdir}/umbramux-core"     "umbramux-core-${suffix}"      "${GOOS}"
    pack_dir "${tdir}/umbramux-features" "umbramux-features-${suffix}"  "${GOOS}"
    pack_dir "${tdir}/aio"               "umbramux-aio-${suffix}"       "${GOOS}"
done

if [[ -d "locales" ]]; then
    (
        shopt -s nullglob
        locale_files=(locales/*.json)
        locale_names=()
        for lf in "${locale_files[@]}"; do
            base="$(basename "${lf}")"
            if [[ "${base}" == "hbo.json" ]]; then
                continue
            fi
            cp "${lf}" "${OUT_ABS}/umbramux-locale-${base}"
            locale_names+=("${base}")
        done
        if (( ${#locale_names[@]} > 0 )); then
            echo "--> Packaging standalone public locale packs and offline bundle (${#locale_names[@]} packs)"
            tar -czf "${OUT_ABS}/umbramux-locales-all.tar.gz" -C "locales" "${locale_names[@]}"
        fi
    )
fi

(
    cd "${OUT_DIR}"
    rm -f checksums.txt
    shopt -s nullglob
    files=(*.tar.gz *.zip *.json)
    if (( ${#files[@]} > 0 )); then
        if command -v sha256sum >/dev/null 2>&1; then
            sha256sum "${files[@]}" > checksums.txt
        elif command -v shasum >/dev/null 2>&1; then
            shasum -a 256 "${files[@]}" > checksums.txt
        fi
    fi
)

echo "==> Done! Release packages written to ${OUT_DIR}/:"
ls -lh "${OUT_DIR}/"
