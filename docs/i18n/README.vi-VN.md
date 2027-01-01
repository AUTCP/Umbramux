<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/brand/umbramux-readme-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="../assets/brand/umbramux-readme-light.svg">
    <img alt="Umbramux" src="../assets/brand/umbramux-readme-dark.svg" width="420">
  </picture>
</p>

# Umbramux (`v1.0.0` · `20270101`)

> **Tài liệu chính**: [English (Cài đặt nhanh)](../../README.md) · [**English (Hướng dẫn đầy đủ)**](../GUIDE.md) · [**简体中文（完整技术指南）**](../GUIDE.zh-CN.md) · [**Xem giao diện UI & SSH**](../SHOWCASE.md)  
> **Trang bìa đa ngôn ngữ**: [**简体中文**](README.zh-CN.md) · [**繁體中文**](README.zh-TW.md) · [Русский](README.ru-RU.md) · [فارسی](README.fa-IR.md) · [العربية](README.ar-SA.md) · [Türkçe](README.tr-TR.md) · [日本語](README.ja-JP.md) · [한국어](README.ko-KR.md) · **Tiếng Việt** · [ภาษาไทย](README.th-TH.md) · [Bahasa Indonesia](README.id-ID.md) · [Bahasa Melayu](README.ms-MY.md) · [हिन्दी](README.hi-IN.md) · [Español (LatAm)](README.es-419.md) · [Português (BR)](README.pt-BR.md) · [Deutsch](README.de-DE.md) · [Français](README.fr-FR.md)  
> *Lưu ý: Hướng dẫn kỹ thuật đầy đủ chỉ có bản tiếng Anh và tiếng Trung giản thể. Trang này là bản tóm tắt dựa trên `README.md`; nếu cần đọc toàn bộ tài liệu bằng tiếng Việt, vui lòng dùng tính năng dịch trang tích hợp của trình duyệt tại [`docs/GUIDE.md`](../GUIDE.md).*

> [!IMPORTANT]
> **Đọc trước khi cài đặt — Trạng thái phát triển & Thông báo:** Umbramux vẫn đang được hoàn thiện liên tục. Vui lòng xem [**Thông báo chính thức (`notices/announcement.md`)**](../../notices/announcement.md) và [**Trạng thái phát triển hiện tại (`notices/dev-status.md`)**](../../notices/dev-status.md) trước khi triển khai để nắm các giới hạn và cập nhật mới nhất.

**Umbramux** là bộ định tuyến cổng L4 trên máy chủ dạng mô-đun, trình điều phối proxy đa nhân, trung tâm ứng dụng & runtime và bảng điều khiển Web UI đơn sắc — xây dựng hoàn toàn bằng **thư viện chuẩn Go** (không phụ thuộc thư viện Go bên thứ ba).

<p align="center">
  <a href="../SHOWCASE.md">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="../assets/screenshots/overview-en-dark.jpg">
      <source media="(prefers-color-scheme: light)" srcset="../assets/screenshots/overview-en-light.jpg">
      <img alt="Umbramux Web UI Overview" src="../assets/screenshots/overview-en-dark.jpg" width="100%">
    </picture>
  </a>
</p>

> *Khó hình dung qua chữ? Hãy xem trực tiếp thành phẩm:* [**Trình diễn đầy đủ Web UI & Console SSH 9 danh mục (EN)**](../SHOWCASE.md) · [**简体中文图览**](../SHOWCASE.zh-CN.md) · [**繁體中文圖覽**](../SHOWCASE.zh-TW.md)

## Cài đặt nhanh (Linux VPS)

Chạy trong phiên SSH `root` trên Ubuntu, Debian, CentOS, Rocky hoặc Alpine Linux. Trình cài đặt tự kiểm tra Docker Engine + Compose v2, tải gói đúng kiến trúc (hoặc biên dịch từ mã nguồn), kiểm tra SHA-256, khởi động `umbramux-portd` + `umbramux-core` và in thẻ đăng nhập.

**Bản phát hành chuẩn mới nhất (Khuyến nghị — Đủ 3 thành phần):**
```bash
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)
```

**Cài phiên bản cụ thể, tùy chọn thành phần hoặc gỡ cài đặt:**
```bash
# Cài thẻ phiên bản chỉ định (vd: v1.0.0)
UMBRAMUX_VERSION=v1.0.0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Chỉ cài phần MPL-2.0 thuần túy (umbramux-ui + umbramux-core, bỏ qua gói GPL-3.0 tùy chọn)
UMBRAMUX_INSTALL_FEATURES=0 bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Chọn trước ngôn ngữ cài đặt & giao diện (vd: vi-VN)
UMBRAMUX_LANG=vi-VN bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh)

# Gỡ dịch vụ (giữ lại cấu hình, chứng chỉ và dữ liệu container trong /opt/umbramux)
bash <(curl -Ls https://raw.githubusercontent.com/AUTCP/Umbramux/main/install.sh) uninstall
```

**Lệnh tắt hằng ngày:** `um-ui` (console SSH tương tác) · `umbramux info` (thẻ đăng nhập) · `umbramux verify` (kiểm tra SHA-256) · `umbramux rescue` (cứu hộ không phụ thuộc).

## Kiến trúc & Đường dẫn chính

Umbramux chia thành ba khối độc lập kết nối qua `pkg/contract` trên Unix Socket IPC có xác thực:

| Khối | Đường dẫn kho mã | Giấy phép |
|---|---|---|
| **`umbramux-ui`** | Thư mục gốc `/` (`webui/`, `locales/`, `cli/`, `cmd/`) | **MPL-2.0** |
| **`umbramux-core`** | `umbramux-core/` (`portd`, Docker, TLS, API) | **MPL-2.0** |
| **`umbramux-features`** | `umbramux-features/` (BBR & chẩn đoán tùy chọn) | **GPL-3.0** |
| **`pkg/contract`** | `pkg/contract/` (SemVer, IPC, lược đồ i18n dùng chung) | **MPL-2.0** |

**Bố cục trên VPS**: `/opt/umbramux/bin/umbramux` · `/opt/umbramux/components/{umbramux-ui,umbramux-core,umbramux-features}` · `/opt/umbramux/manifest.json`

## Phụ thuộc thượng nguồn & Nguồn nhân

Umbramux biên dịch với **không có phụ thuộc Go bên ngoài** và điều phối các container mã nguồn mở qua **Docker Engine + Compose v2**, **Linux systemd/OpenRC** và **ACME TLS**.

**Nhân Proxy — Bản Standard (5 nhân chính):**
- **Xray-core** (`ghcr.io/xtls/xray-core`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)
- **Sing-box** (`ghcr.io/sagernet/sing-box`) — [github.com/SagerNet/sing-box](https://github.com/SagerNet/sing-box)
- **Hysteria 2** (`tobyxdd/hysteria`) — [github.com/apernet/hysteria](https://github.com/apernet/hysteria)
- **NaiveProxy** (`tinyserve/naiveproxy`) — [github.com/klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)
- **WireGuard** (`lscr.io/linuxserver/wireguard`) — [wireguard.com](https://www.wireguard.com/)

**Nhân Proxy & Tương thích — Bản Full mở rộng:**
- **Mihomo / Clash Meta** (`metacubex/mihomo`) — [github.com/MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo)
- **TUIC v5** (`itsusinn/tuic-server`) — [github.com/EAimTY/tuic](https://github.com/EAimTY/tuic)
- **Shadowsocks-Rust** (`ghcr.io/shadowsocks/ssserver-rust`) — [github.com/shadowsocks/shadowsocks-rust](https://github.com/shadowsocks/shadowsocks-rust)
- **OpenVPN Server** (`hwdsl2/openvpn-server`) — [openvpn.net](https://openvpn.net/)
- **V2Ray-core v4 / v5** (`v2fly/v2fly-core`) — [github.com/v2fly/v2ray-core](https://github.com/v2fly/v2ray-core)
- **Nhánh cũ Xray-core** (`ghcr.io/xtls/xray-core:26.3.27`, `teddysun/xray:1.8.24`) — [github.com/XTLS/Xray-core](https://github.com/XTLS/Xray-core)

**Web, Runtime, Cơ sở dữ liệu & Kho ứng dụng tích hợp:**
- **Standard**: [Nginx](https://nginx.org/), [Caddy](https://caddyserver.com/), [Python](https://www.python.org/), [Go](https://go.dev/), [Node.js](https://nodejs.org/), [GNU Bash](https://www.gnu.org/software/bash/), [Redis](https://redis.io/), cùng các mẫu [OpenSpeedTest](https://openspeedtest.com), [FileBrowser](https://filebrowser.org), [Uptime Kuma](https://uptime.kuma.pet), [vlmcsd](https://github.com/Wind4/vlmcsd) và [Halo CMS](https://www.halo.run).
- **Full**: [HAProxy](https://www.haproxy.org/), [Apache HTTP Server](https://httpd.apache.org/), [GCC / C++](https://gcc.gnu.org/), [PHP](https://www.php.net/), [Rust](https://www.rust-lang.org/), [MySQL](https://www.mysql.com/), [MariaDB](https://mariadb.org/), [PostgreSQL](https://www.postgresql.org/), [WordPress](https://wordpress.org/) và [Alpine Linux](https://www.alpinelinux.org/).

## Ủng hộ & Cam kết Mã nguồn mở

Mọi dự án thuộc **Project AU** sẽ luôn **miễn phí và mã nguồn mở**, không có gói trả phí hay tường thu phí.

Thẳng thắn mà nói, duy trì máy chủ thử nghiệm và chi phí token AI đều tốn nguồn lực thực tế đối với một nhà phát triển độc lập. Dù vậy, việc mở và quản lý kênh quyên góp lúc này khá phiền phức, nên **chúng tôi sẽ không mở bất kỳ kênh quyên góp nào trước khi kho mã đạt ít nhất 1.000 sao**.

Nếu Umbramux hữu ích với bạn, hãy ủng hộ trực tiếp cho các dự án mã nguồn mở thượng nguồn kể trên — hoặc tự thưởng cho mình một gói đăng ký AI.

## Giấy phép

- **`umbramux-ui` (gốc), `umbramux-core/`, `pkg/contract/`**: [**MPL-2.0**](../../LICENSE) (tương thích GPL-3.0 Larger Works theo MPL-2.0 §3.3).
- **`umbramux-features/` & `umbramux-aio`**: [**GPL-3.0**](../../umbramux-features/LICENSE). Khi không cài `umbramux-features`, `umbramux-core` vẫn hoạt động độc lập 100%.

## Tài liệu chuyên sâu & Tham khảo

[English Full Guide](../GUIDE.md) · [简体中文完整技术指南](../GUIDE.zh-CN.md) · [UI & SSH Showcase](../SHOWCASE.md) · [Origin Story](../ORIGIN_STORY.md) · [Dev Logs](../dev-logs/README.md) · [Core Package Map](../../umbramux-core/README.md) · [Production Operations](../../umbramux-core/OPERATIONS.md) · [Ports & TLS](../../umbramux-core/docs/ports-and-tls.md) · [Security & IPC](../../umbramux-core/docs/security-and-ipc.md) · [Declarative Spec (`core/v1`)](../../umbramux-core/docs/spec-v1.md) · [Repository Map](../../REPO_MAP.md) · [Governance](../../GOVERNANCE.md) · [Changelog](../../CHANGELOG.md)
