# Umbramux (`v0.6.4` · `20261229`)

> **언어 탐색**: [English](../../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · **한국어** · [Tiếng Việt](README.vi-VN.md) · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)
>
> **유지 관리 안내**: 이 문서는 `v0.6.4`(`20261229`) 기준으로 동기화되었습니다. 유일한 공식 기준은 영문 [`README.md`](../../README.md)이며, 다국어 개요 가이드는 메이저 릴리스 시 일괄 동기화됩니다.

**Umbramux**는 외부 런타임 의존성 없이 순수 Go 표준 라이브러리만으로 구축된 모듈형 호스트 L4 포트 라우터, 프록시 오케스트레이터, 웹 스택 컴포저 및 모노크롬 제어 패널 플랫폼이며, `pkg/contract` 계약을 통해 3개의 독립 컴포넌트 블록으로 분리되어 동작합니다.

---

## 1. 3-블록 아키텍처

| 구성 요소 | 저장소 경로 | 라이선스 | 핵심 역할 |
|---|---|---|---|
| **`umbramux-ui`** | 루트 `/` (`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`) | **MPL-2.0** | 모노크롬 듀얼 테마 Web UI(외부화 `locales/*.json` 공유 언어 팩), 9개 카테고리 대화형 SSH 콘솔(`um-ui`), 무의존성 재해 복구, 통합 CLI 런처(`umbramux`) 및 원라인 설치 스크립트(`install.sh`). |
| **`umbramux-core`** | `umbramux-core/` | **MPL-2.0** | 호스트 네이티브 Go L4 외부 포트 라우터 `umbramux-portd`(`direct`/`mux`/`raw`, 1:1 도메인 잠금, `*.`/`**.` 와일드카드) 및 코어 제어 데몬 `umbramux-core`: 순수 Docker 오케스트레이션, 31개 모듈(Standard 13 / Full 18), App Store 및 CasaOS Compose 정적 보안 스캐너, Zero-`sshd` 빈 Linux 샌드박스 및 순수 Go PTY 콘솔, PassWall 스타일 주력 프록시 빌더, 공유 TLS 인증서 센터(ACME/SAN/와일드카드/IP 인증서), RFC 6238 TOTP 2FA, Multi-VPS 관리, `core/v1` 선언적 구성 엔진 제공. |
| **`umbramux-features`** | `umbramux-features/` | **GPL-3.0** | 선택형 확장 도구 모음(RPRX 6차원 노출 위험 평가 및 강화, TCP BBR 튜닝, Config Doctor, VPS 네트워크 진단 `[80]`). 미설치 시에도 `umbramux-core`는 100% 독립적으로 동작합니다. |

---

## 2. 5단계 장애 격리 다국어 시스템

- **18개 표준 공개 언어**: Web UI와 SSH CLI가 동일한 구조화 JSON 언어 팩을 공유합니다. 바이너리에 `en-US`와 `zh-TW`가 기본 내장되어 있으며, 나머지 16개 표준 언어는 온디맨드 외부 JSON 팩으로 내려받을 수 있습니다.
- **드리프트 방지 보호**: 18개 스코프별 `scope_versions`와 FNV-1a `src_hash` 원본 해시 검증을 통해 누락·불일치·손상된 번역이 감지되면 항목 또는 스코프 단위로 기본 언어로 자동 폴백하여 화면 오류를 방지합니다.
- **2단계 사용자 지정 언어 라이브러리**: `/opt/umbramux/locales/custom/` 경로에 A–Z 순으로 최대 **99**개의 사용자 지정 언어 팩을 배치할 수 있으며(`custom.json` 참조 템플릿 생성 및 즉시 리로드 지원).
- **오프라인 설치 지원**: 폐쇄망 환경에서는 `UMBRAMUX_LOCALE_BUNDLE` 환경 변수로 전체 언어 팩 아카이브를 오프라인 일괄 설치할 수 있습니다.

---

## 3. 원라인 Linux VPS 설치

Ubuntu, Debian, CentOS, Rocky 또는 Alpine Linux의 root SSH 세션에서 실행합니다(Docker Engine·Compose v2 검증, SHA-256 무결성 확인 및 서비스 자동 시작):

**공개 저장소 설치:**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**비공개 저장소 설치(`Contents: Read` 권한의 GitHub PAT 필요):**
```bash
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN
```

**오프라인 언어 팩 포함 설치(선택 환경 변수):**
```bash
export UMBRAMUX_LOCALE_BUNDLE="/path/to/umbramux-locales-all.tar.gz"
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

---

## 4. 핵심 CLI 빠른 참조 및 공식 영문 문서 색인

```bash
um-ui                            # 9개 카테고리 대화형 SSH 콘솔 실행
umbramux info                    # Web UI 로그인 요약 카드 출력
umbramux verify                  # manifest.json 및 3개 블록 SHA-256 무결성 검증
umbramux rescue                  # 무의존성 디스크 경로 지도 및 수동 복구 가이드
umbramux app ls                  # 컨테이너 인스턴스, 빈 Linux 샌드박스, 템플릿 및 스캔 관리
umbramux site catalog            # 앱 및 런타임 센터, 스택 빌드 및 온디맨드 커널 보완
umbramux port matrix             # L4 외부 포트 매트릭스 (direct/mux/raw) 조회 및 적용
umbramux node kernels            # PassWall 프록시 빌더, 빠른 템플릿 및 노드 내보내기
umbramux cert list               # 공유 TLS 인증서 센터 (ACME / SAN / 와일드카드)
umbramux config export           # core/v1 선언적 구성 내보내기, 검증 및 롤백
```

- **공식 영문 주 문서**: [`README.md`](../../README.md)
- **저장소 및 모듈 탐색 지도**: [`REPO_MAP.md`](../../REPO_MAP.md)
- **코어 아키텍처 가이드**: [`umbramux-core/README.md`](../../umbramux-core/README.md)
- **프로덕션 운영 매뉴얼**: [`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- **거버넌스 및 버전 정책**: [`GOVERNANCE.md`](../../GOVERNANCE.md)
- **릴리스 변경 이력**: [`CHANGELOG.md`](../../CHANGELOG.md)
