# Umbramux (`v0.6.4` · `20261229`)

> **Ngôn ngữ**: [English](../../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · **Tiếng Việt** · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)
>
> **Ghi chú bảo trì**: Tài liệu này được đồng bộ tại phiên bản `v0.6.4` (`20261229`). Tài liệu gốc chính thức bằng tiếng Anh tại [`README.md`](../../README.md) là nguồn chuẩn duy nhất; các bản dịch hướng dẫn được cập nhật định kỳ theo các bản phát hành lớn (major).

**Umbramux** là nền tảng mô-đun viết thuần bằng thư viện chuẩn Go (không phụ thuộc thư viện bên thứ ba khi chạy), kết hợp bộ định tuyến cổng L4 trên máy chủ, trình điều phối proxy Docker, trình dựng web stack và bảng điều khiển đơn sắc.

---

## 1. Kiến trúc 3 khối (Three-Block Architecture)

| Thành phần | Đường dẫn | Giấy phép | Nhiệm vụ cốt lõi |
|---|---|---|---|
| **`umbramux-ui`** | Gốc `/` (`webui/`, `locales/`, `cli/`, `i18n/`, `cmd/`) | **MPL-2.0** | Bảng điều khiển Web UI đơn sắc (sáng/tối), giao diện SSH tương tác 9 danh mục (`um-ui`), bộ cứu hộ không phụ thuộc, CLI hợp nhất (`umbramux`) và trình cài đặt một dòng (`install.sh`). |
| **`umbramux-core`** | `umbramux-core/` | **MPL-2.0** | Bộ định tuyến cổng L4 gốc máy chủ `umbramux-portd` (`direct`/`mux`/`raw`, khóa tên miền 1-1) và tiến trình lõi `umbramux-core`: 31 mô-đun (**Standard 13 / Full 18**), Kho ứng dụng & trình quét bảo mật tĩnh CasaOS Compose, Linux sandbox trống không `sshd` kèm bảng điều khiển PTY thuần Go, trình dựng proxy PassWall, trung tâm chứng chỉ TLS/ACME dùng chung, xác thực 2FA TOTP, quản lý Multi-VPS và đặc tả khai báo `core/v1`. |
| **`umbramux-features`** | `umbramux-features/` | **GPL-3.0** *(Tùy chọn)* | Bộ công cụ bổ trợ (đánh giá rủi ro RPRX 6 chiều & gia cố, tinh chỉnh TCP BBR, Config Doctor, Chẩn đoán VPS `[80]`). `umbramux-core` vận hành độc lập 100% mà không cần khối này. |
| **`pkg/contract`** | `pkg/contract/` | **MPL-2.0** | Lớp giao ước dùng chung: quản lý phiên bản SemVer, xác minh SHA-256 (`manifest.json`), giao tiếp IPC và động cơ đa ngôn ngữ cách ly lỗi 5 cấp. |

---

## 2. Hệ thống đa ngôn ngữ cách ly lỗi 5 cấp

- **18 ngôn ngữ tiêu chuẩn công khai**: Tích hợp sẵn `en-US` và `zh-TW` ngay trong nhị phân; 16 gói ngôn ngữ JSON bên ngoài (`locales/*.json`) được tải xuống theo yêu cầu ngay từ Web UI hoặc CLI.
- **Chống lệch bản dịch (`scope_versions` + `src_hash`)**: Kiểm soát độc lập 18 phạm vi `scope_versions` kết hợp băm FNV-1a `src_hash` cho từng chuỗi nguồn — nếu một khóa cũ hoặc sai lệch, hệ thống tự quay về ngôn ngữ dự phòng cục bộ mà không làm hỏng giao diện.
- **Thư viện ngôn ngữ tùy chỉnh cấp 2**: Hỗ trợ tối đa **99 gói tùy chỉnh** sắp xếp theo thứ tự A–Z, xuất mẫu tham chiếu `custom.json` và quét lại thư mục trực tiếp.
- **Cài đặt ngoại tuyến (Air-gapped)**: Hỗ trợ nạp toàn bộ gói ngôn ngữ không cần mạng thông qua biến môi trường `UMBRAMUX_LOCALE_BUNDLE`.

---

## 3. Cài đặt một dòng trên Linux VPS

Chạy dưới quyền `root` trên Ubuntu, Debian, CentOS, Rocky hoặc Alpine Linux (tự kiểm tra Docker Engine + Compose v2 và xác minh SHA-256):

**Kho công khai (Public):**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Kho riêng tư (Private với `GITHUB_TOKEN`):**
```bash
export GITHUB_TOKEN="github_pat_YOUR_TOKEN"
curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" \
  https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh | bash
unset GITHUB_TOKEN
```

**Cài đặt gói ngôn ngữ ngoại tuyến (`UMBRAMUX_LOCALE_BUNDLE`):**
```bash
UMBRAMUX_LOCALE_BUNDLE=/path/to/umbramux-locales-all.tar.gz \
  bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

> Có thể thêm `UMBRAMUX_INSTALL_FEATURES=0` để bỏ qua khối tùy chọn `umbramux-features`.

---

## 4. Tra cứu nhanh CLI & Danh mục tài liệu tiếng Anh chính thức

```bash
um-ui                        # Mở bảng điều khiển SSH tương tác 9 danh mục
umbramux info                # In thẻ đăng nhập nhanh Web UI (URL / User / 2FA)
umbramux version             # Xem bảng phiên bản & manifest v0.6.4 (20261229)
umbramux verify              # Kiểm tra manifest.json và mã băm SHA-256 của cả 3 khối
umbramux app ls              # Liệt kê container, ứng dụng & Linux sandbox không sshd
umbramux site catalog        # Xem danh mục 31 mô-đun & công cụ bổ sung nhân
umbramux port matrix         # Xem ma trận cổng L4 (direct/mux/raw) & quy tắc SNI
umbramux node kernels        # Liệt kê nhân proxy & trình dựng PassWall
umbramux cert list           # Xem kho chứng chỉ TLS/ACME dùng chung
umbramux config export       # Xuất cấu hình khai báo chuẩn core/v1
umbramux diag score          # Chấm điểm rủi ro RPRX (nếu cài umbramux-features)
umbramux rescue              # Bản đồ đường dẫn trên đĩa & hướng dẫn cứu hộ thủ công
```

### Tài liệu tiếng Anh chính thức
- **Tổng quan & Hướng dẫn chính**: [`README.md`](../../README.md)
- **Bản đồ kho mã & Mô-đun**: [`REPO_MAP.md`](../../REPO_MAP.md)
- **Hướng dẫn lõi `umbramux-core`**: [`umbramux-core/README.md`](../../umbramux-core/README.md)
- **Sổ tay vận hành & Bảo trì sản xuất**: [`umbramux-core/OPERATIONS.md`](../../umbramux-core/OPERATIONS.md)
- **Quản trị & Quy tắc phiên bản**: [`GOVERNANCE.md`](../../GOVERNANCE.md)
- **Lịch sử phát hành**: [`CHANGELOG.md`](../../CHANGELOG.md)
