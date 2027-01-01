package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

type Registry struct {
	specs map[string]model.ModuleSpec
}

func New() *Registry {
	r := &Registry{specs: make(map[string]model.ModuleSpec)}
	for _, spec := range builtinModules() {
		r.specs[spec.ID] = spec
	}
	return r
}

func (r *Registry) Get(id string) (model.ModuleSpec, bool) {
	spec, ok := r.specs[id]
	return spec, ok
}

func (r *Registry) List(category model.Category) []model.ModuleSpec {
	return r.ListByEdition(category, "")
}

func (r *Registry) ListByEdition(category model.Category, edition string) []model.ModuleSpec {
	out := make([]model.ModuleSpec, 0, len(r.specs))
	for _, spec := range r.specs {
		if category != "" && spec.Category != category {
			continue
		}
		if strings.EqualFold(edition, "standard") && spec.Edition != "standard" {
			continue
		}
		out = append(out, spec)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (r *Registry) FetchUpstreamTags(ctx context.Context, moduleID string) ([]string, error) {
	spec, ok := r.specs[moduleID]
	if !ok {
		return nil, fmt.Errorf("unknown module %q", moduleID)
	}
	tags := append([]string(nil), spec.AvailableTags...)
	if spec.GitHubRepo == "" {
		return tags, nil
	}
	reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	url := fmt.Sprintf("https://api.github.com/repos/%s/releases?per_page=8", spec.GitHubRepo)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return tags, nil
	}
	req.Header.Set("User-Agent", "umbramux/"+config.Version)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := (&http.Client{Timeout: 4 * time.Second}).Do(req)
	if err != nil {
		return tags, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return tags, nil
	}
	var rels []struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rels); err != nil {
		return tags, nil
	}
	seen := make(map[string]bool)
	for _, t := range tags {
		seen[t] = true
	}
	for _, rel := range rels {
		t := strings.TrimSpace(rel.TagName)
		if t == "" {
			continue
		}

		if spec.ID == "xray" || spec.ID == "xray-prepqc" || spec.ID == "xray-1x" {
			t = strings.TrimPrefix(t, "v")
		}
		if !seen[t] {
			tags = append(tags, t)
			seen[t] = true
		}
	}
	return tags, nil
}

func (r *Registry) DefaultFiles(moduleID, instanceName string) (map[string]string, error) {
	if _, ok := r.specs[moduleID]; !ok {
		return nil, fmt.Errorf("unknown module: %s", moduleID)
	}
	switch moduleID {
	case "sing-box":
		return map[string]string{
			"config.json": `{
  "log": {
    "level": "info",
    "timestamp": true
  },
  "inbounds": [
    {
      "type": "vless",
      "tag": "vless-in",
      "listen": "::",
      "listen_port": 443,
      "users": [
        {
          "uuid": "00000000-0000-0000-0000-000000000000",
          "flow": "xtls-rprx-vision"
        }
      ]
    }
  ],
  "outbounds": [
    {
      "type": "direct",
      "tag": "direct"
    }
  ]
}
`,
		}, nil
	case "xray", "xray-prepqc":
		return map[string]string{
			"config.json": `{
  "log": {
    "loglevel": "warning"
  },
  "inbounds": [
    {
      "tag": "vless-in",
      "port": 8443,
      "protocol": "vless",
      "settings": {
        "clients": [
          {
            "id": "00000000-0000-0000-0000-000000000000",
            "flow": "xtls-rprx-vision"
          }
        ],
        "decryption": "none"
      },
      "streamSettings": {
        "network": "tcp"
      }
    }
  ],
  "outbounds": [
    {
      "protocol": "freedom",
      "tag": "direct"
    }
  ]
}
`,
		}, nil
	case "hysteria2":
		return map[string]string{
			"config.yaml": `listen: :443

tls:
  cert: /etc/umbramux/certs/fullchain.pem
  key: /etc/umbramux/certs/privkey.pem

auth:
  type: password
  password: change-me-strong-password

masquerade:
  type: proxy
  proxy:
    url: https://example.com
    rewriteHost: true
`,
		}, nil
	case "mihomo":
		return map[string]string{
			"config.yaml": `mixed-port: 7890
allow-lan: true
mode: rule
log-level: info
external-controller: 0.0.0.0:9090
rules:
  - MATCH,DIRECT
`,
		}, nil
	case "tuic":
		return map[string]string{
			"config.json": `{
  "server": "[::]:8443",
  "users": {
    "00000000-0000-0000-0000-000000000000": "change-me"
  },
  "certificate": "/etc/umbramux/certs/fullchain.pem",
  "private_key": "/etc/umbramux/certs/privkey.pem",
  "congestion_control": "bbr",
  "alpn": ["h3"]
}
`,
		}, nil
	case "naiveproxy":
		return map[string]string{
			"Caddyfile": `:443, example.com {
  tls /etc/umbramux/certs/fullchain.pem /etc/umbramux/certs/privkey.pem
  route {
    forward_proxy {
      basic_auth user change-me
      hide_ip
      hide_via
      probe_resistance
    }
    file_server {
      root /srv/webroot
    }
  }
}
`,
		}, nil
	case "shadowsocks-rust":
		return map[string]string{
			"config.json": `{
  "server": "0.0.0.0",
  "server_port": 8388,
  "password": "change-me-ss2022",
  "method": "2022-blake3-aes-128-gcm",
  "mode": "tcp_and_udp"
}
`,
		}, nil
	case "nginx", "camouflage-static":
		return map[string]string{
			"nginx.conf": `worker_processes auto;
events { worker_connections 1024; }
http {
    include mime.types;
    default_type application/octet-stream;
    sendfile on;
    server {
        listen 80;
        server_name _;
        root /srv/webroot;
        index index.html;
    }
}
`,
		}, nil
	case "caddy":
		return map[string]string{
			"Caddyfile": `:80 {
    root * /srv/webroot
    file_server
}
`,
		}, nil
	case "haproxy":
		return map[string]string{
			"haproxy.cfg": `global
    log stdout format raw local0

defaults
    mode tcp
    timeout connect 5s
    timeout client 30s
    timeout server 30s

frontend sni_in
    bind *:443
    tcp-request inspect-delay 5s
    tcp-request content accept if { req_ssl_hello_type 1 }
    default_backend fallback_web

backend fallback_web
    server web1 127.0.0.1:8080
`,
		}, nil
	case "apache":
		return map[string]string{
			"httpd.conf": `ServerRoot "/usr/local/apache2"
Listen 80
LoadModule mpm_event_module modules/mod_mpm_event.so
LoadModule authn_core_module modules/mod_authn_core.so
LoadModule authz_core_module modules/mod_authz_core.so
LoadModule unixd_module modules/mod_unixd.so
LoadModule dir_module modules/mod_dir.so
LoadModule mime_module modules/mod_mime.so
LoadModule log_config_module modules/mod_log_config.so
LoadModule headers_module modules/mod_headers.so
LoadModule proxy_module modules/mod_proxy.so
LoadModule proxy_http_module modules/mod_proxy_http.so
LoadModule proxy_wstunnel_module modules/mod_proxy_wstunnel.so
User www-data
Group www-data
ServerName localhost
TypesConfig conf/mime.types
DirectoryIndex index.html
ErrorLog /proc/self/fd/2
CustomLog /proc/self/fd/1 common

<Directory "/srv/webroot">
    AllowOverride None
    Require all granted
</Directory>

<VirtualHost *:80>
    DocumentRoot "/srv/webroot"
</VirtualHost>
`,
		}, nil
	case "python":
		return map[string]string{
			"requirements.txt": "fastapi>=0.115.0\nuvicorn>=0.32.0\n",
			"main.py": `from fastapi import FastAPI

app = FastAPI(title="` + instanceName + `")

@app.get("/health")
def health():
    return {"status": "ok", "module": "python"}
`,
		}, nil
	case "wireguard":
		return map[string]string{
			"README.txt": fmt.Sprintf("# Native WireGuard Core (%s)\n# Managed by Umbramux (lscr.io/linuxserver/wireguard)\n# Peer configs & QR codes are generated automatically under ./config/peer1/\n# View QR codes via: docker logs umbramux-%s\n", instanceName, instanceName),
		}, nil
	case "openvpn":
		return map[string]string{
			"README.txt": fmt.Sprintf("# Native OpenVPN Server (%s)\n# Managed by Umbramux (hwdsl2/openvpn-server)\n# Client .ovpn profile is generated automatically under ./openvpn/\n# Inspect startup details via: docker logs umbramux-%s\n", instanceName, instanceName),
		}, nil
	case "golang":
		return map[string]string{
			"go.mod": "module app\n\ngo 1.23\n",
			"main.go": `package main

import (
	"fmt"
	"net/http"
)

func main() {
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	_ = http.ListenAndServe(":8080", nil)
}
`,
		}, nil
	case "cpp":
		return map[string]string{
			"CMakeLists.txt": "cmake_minimum_required(VERSION 3.20)\nproject(umbramux_cpp_worker)\nset(CMAKE_CXX_STANDARD 20)\nadd_executable(worker main.cpp)\n",
			"main.cpp": `#include <iostream>
int main() {
    std::cout << "Umbramux C++ runtime ready" << std::endl;
    return 0;
}
`,
		}, nil
	case "php":
		return map[string]string{
			"composer.json":    "{\n  \"name\": \"umbramux/php-app\",\n  \"require\": {}\n}\n",
			"public/index.php": "<?php echo json_encode(['status' => 'ok', 'runtime' => 'php']);\n",
		}, nil
	case "nodejs":
		return map[string]string{
			"package.json": "{\n  \"name\": \"umbramux-node\",\n  \"version\": \"0.1.0\",\n  \"scripts\": { \"start\": \"node index.js\" }\n}\n",
			"index.js":     "const http = require('http');\nhttp.createServer((_, res) => res.end('ok')).listen(3000);\n",
		}, nil
	case "rust":
		return map[string]string{
			"Cargo.toml":  "[package]\nname = \"umbramux_rust_worker\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
			"src/main.rs": "fn main() { println!(\"Umbramux Rust runtime ready\"); }\n",
		}, nil
	case "bash":
		return map[string]string{
			"run.sh": "#!/usr/bin/env bash\nset -euo pipefail\necho \"Umbramux Bash worker tick: $(date -Iseconds)\"\n",
		}, nil
	case "xray-1x":
		return map[string]string{
			"config.json": `{
  "log": { "loglevel": "warning" },
  "inbounds": [
    {
      "tag": "legacy-vless-xtls",
      "port": 443,
      "protocol": "vless",
      "settings": {
        "clients": [
          {
            "id": "00000000-0000-0000-0000-000000000000",
            "flow": "xtls-rprx-direct"
          }
        ],
        "decryption": "none"
      },
      "streamSettings": {
        "network": "tcp",
        "security": "xtls"
      }
    }
  ],
  "outbounds": [{ "protocol": "freedom" }]
}
`,
		}, nil
	case "v2ray-v4":
		return map[string]string{
			"config.json": `{
  "inbounds": [
    {
      "port": 10086,
      "protocol": "vmess",
      "settings": {
        "clients": [
          {
            "id": "00000000-0000-0000-0000-000000000000",
            "alterId": 64
          }
        ]
      },
      "streamSettings": {
        "network": "ws",
        "wsSettings": { "path": "/ray" }
      }
    }
  ],
  "outbounds": [{ "protocol": "freedom" }]
}
`,
		}, nil
	case "v2ray-v5":
		return map[string]string{
			"config.json": `{
  "version": "v5",
  "inbounds": [
    {
      "protocol": "vmess",
      "port": 10086,
      "settings": {
        "clients": [
          { "id": "00000000-0000-0000-0000-000000000000" }
        ]
      }
    }
  ],
  "outbounds": [{ "protocol": "freedom" }]
}
`,
		}, nil
	default:
		return map[string]string{
			".env": fmt.Sprintf("UMBRAMUX_INSTANCE=%s\n", instanceName),
		}, nil
	}
}

func builtinModules() []model.ModuleSpec {
	return []model.ModuleSpec{

		{
			ID:           "sing-box",
			Name:         "Sing-box",
			Category:     model.CategoryProxy,
			Edition:      "standard",
			ApproxSizeMB: 40,
			GitHubRepo:   "SagerNet/sing-box",
			VersionNotes: map[string]string{
				"v1.11.0": "Pinned stable release (recommended)",
				"v1.10.7": "Legacy compatibility stable release",
				"latest":  "Upstream latest (may include breaking config changes)",
			},
			Description:   "Universal proxy platform supporting VLESS/REALITY, Hysteria2, TUIC, VMess, Trojan, and SS2022.",
			DefaultImage:  "ghcr.io/sagernet/sing-box",
			DefaultTag:    "v1.10.7",
			AvailableTags: []string{"v1.10.7", "v1.11.0", "latest"},
			ConfigPath:    "/etc/sing-box/config.json",
			ConfigFormat:  "json",
			ValidateCmd:   []string{"sing-box", "check", "-c", "/etc/sing-box/config.json"},
			ReloadCmd:     []string{"kill", "-HUP", "1"},
			SchemaVersion: "sing-box-1.11",
			DefaultPorts:  []model.PortMapping{{HostPort: 443, ContainerPort: 443, Protocol: "tcp+udp"}},
			Protocols:     []string{"vless", "vmess", "trojan", "hysteria2", "tuic", "shadowsocks"},
		},
		{
			ID:           "xray",
			Name:         "Xray-core (Modern Latest - Post-Quantum PQC)",
			Category:     model.CategoryProxy,
			Edition:      "standard",
			ApproxSizeMB: 35,
			GitHubRepo:   "XTLS/Xray-core",
			VersionNotes: map[string]string{
				"latest":  "Primary modern release (REALITY post-quantum X25519MLKEM768 and VLESS Encryption)",
				"26.9.30": "2026-09 PQC stable milestone",
				"26.3.27": "2026-03 pre-PQC legacy release (manual fallback pin for legacy clients)",
			},
			Description:   "Modern latest Xray-core supporting VLESS/REALITY with post-quantum X25519MLKEM768, Vision, XHTTP, VMess, and Trojan.",
			DefaultImage:  "ghcr.io/xtls/xray-core",
			DefaultTag:    "latest",
			AvailableTags: []string{"latest", "26.9.30", "26.3.27"},
			ConfigPath:    "/usr/local/etc/xray/config.json",
			ConfigFormat:  "json",
			ValidateCmd:   []string{"/usr/local/bin/xray", "run", "-test", "-config", "/usr/local/etc/xray/config.json"},
			SchemaVersion: "xray-latest",
			DefaultPorts:  []model.PortMapping{{HostPort: 443, ContainerPort: 8443, Protocol: "tcp"}},
			Protocols:     []string{"vless", "vmess", "trojan", "shadowsocks", "xhttp", "socks", "http", "dokodemo-door"},
		},
		{
			ID:           "xray-prepqc",
			Name:         "Xray-core 26.3.27 (Legacy Pre-PQC Track)",
			Category:     model.CategoryLegacy,
			Edition:      "full",
			ApproxSizeMB: 35,
			GitHubRepo:   "XTLS/Xray-core",
			VersionNotes: map[string]string{
				"26.3.27": "Final pre-PQC 2026-03 release (for outdated clients only)",
				"25.12.8": "2025-12 classic stable release",
			},
			Description:    "Optional Full-edition legacy Xray 26.3.27 slot for outdated clients without ML-KEM-768 REALITY support.",
			DefaultImage:   "ghcr.io/xtls/xray-core",
			DefaultTag:     "26.3.27",
			AvailableTags:  []string{"26.3.27", "25.12.8"},
			ConfigPath:     "/usr/local/etc/xray/config.json",
			ConfigFormat:   "json",
			ValidateCmd:    []string{"/usr/local/bin/xray", "run", "-test", "-config", "/usr/local/etc/xray/config.json"},
			SupportsLegacy: true,
			SchemaVersion:  "xray-26.3-prepqc",
			DefaultPorts:   []model.PortMapping{{HostPort: 8444, ContainerPort: 8443, Protocol: "tcp"}},
			Protocols:      []string{"vless", "vmess", "trojan", "shadowsocks"},
		},
		{
			ID:            "hysteria2",
			Name:          "Hysteria 2",
			Category:      model.CategoryProxy,
			Edition:       "standard",
			ApproxSizeMB:  35,
			GitHubRepo:    "apernet/hysteria",
			Description:   "QUIC-based high-throughput UDP proxy with Brutal congestion control and HTTP/3 masquerade.",
			DefaultImage:  "tobyxdd/hysteria",
			DefaultTag:    "v2",
			AvailableTags: []string{"v2", "latest", "v2.6.0"},
			ConfigPath:    "/etc/hysteria/config.yaml",
			ConfigFormat:  "yaml",
			ValidateCmd:   []string{"hysteria", "version"},
			SchemaVersion: "hysteria-v2",
			DefaultPorts:  []model.PortMapping{{HostPort: 443, ContainerPort: 443, Protocol: "udp"}},
			WorkingDir:    "/var/lib/hysteria",
			DataMounts:    []string{"{inst}/data:/var/lib/hysteria"},
			Protocols:     []string{"hysteria2"},
		},
		{
			ID:            "mihomo",
			Name:          "Mihomo (Clash Meta)",
			Category:      model.CategoryProxy,
			Edition:       "full",
			ApproxSizeMB:  45,
			GitHubRepo:    "MetaCubeX/mihomo",
			Description:   "Rule-based proxy core and routing engine compatible with Clash Meta subscriptions.",
			DefaultImage:  "metacubex/mihomo",
			DefaultTag:    "latest",
			AvailableTags: []string{"latest", "Alpha"},
			ConfigPath:    "/root/.config/mihomo/config.yaml",
			ConfigFormat:  "yaml",
			ValidateCmd:   []string{"/mihomo", "-t", "-f", "/root/.config/mihomo/config.yaml"},
			SchemaVersion: "mihomo-latest",
			DefaultPorts:  []model.PortMapping{{HostPort: 7890, ContainerPort: 7890, Protocol: "tcp"}},
			Protocols:     []string{"mixed", "socks", "http", "vless", "vmess", "trojan", "hysteria2"},
		},
		{
			ID:            "tuic",
			Name:          "TUIC v5",
			Category:      model.CategoryProxy,
			Edition:       "full",
			ApproxSizeMB:  30,
			Description:   "0-RTT QUIC proxy core designed for low-latency multiplexed relaying.",
			DefaultImage:  "itsusinn/tuic-server",
			DefaultTag:    "latest",
			AvailableTags: []string{"latest"},
			ConfigPath:    "/etc/tuic/config.json",
			ConfigFormat:  "json",
			SchemaVersion: "tuic-v5",
			DefaultPorts:  []model.PortMapping{{HostPort: 8443, ContainerPort: 8443, Protocol: "udp"}},
			Protocols:     []string{"tuic"},
		},
		{
			ID:            "naiveproxy",
			Name:          "NaiveProxy (Caddy ForwardProxy)",
			Category:      model.CategoryProxy,
			Edition:       "standard",
			ApproxSizeMB:  55,
			Description:   "HTTP/2 & HTTP/3 forward proxy built on Caddy with Chrome TLS fingerprint & probe resistance.",
			DefaultImage:  "tinyserve/naiveproxy",
			DefaultTag:    "latest",
			AvailableTags: []string{"latest"},
			ConfigPath:    "/etc/caddy/Caddyfile",
			ConfigFormat:  "conf",
			ValidateCmd:   []string{"caddy", "validate", "--config", "/etc/caddy/Caddyfile"},
			ReloadCmd:     []string{"caddy", "reload", "--config", "/etc/caddy/Caddyfile"},
			SchemaVersion: "caddy-naive-v2",
			DefaultPorts:  []model.PortMapping{{HostPort: 443, ContainerPort: 443, Protocol: "tcp+udp"}},
			Protocols:     []string{"naive"},
		},
		{
			ID:            "wireguard",
			Name:          "WireGuard (Native Core)",
			Category:      model.CategoryProxy,
			Edition:       "standard",
			ApproxSizeMB:  75,
			GitHubRepo:    "linuxserver/docker-wireguard",
			Description:   "Native WireGuard L3 VPN core (multi-arch Alpine) with automatic peer keygen, QR codes, and kernel/userspace fallback.",
			DefaultImage:  "lscr.io/linuxserver/wireguard",
			DefaultTag:    "latest",
			AvailableTags: []string{"latest"},
			ConfigFormat:  "env",
			SchemaVersion: "wireguard-v1",
			DefaultPorts:  []model.PortMapping{{HostPort: 51820, ContainerPort: 51820, Protocol: "udp"}},
			DefaultEnv: map[string]string{
				"PUID":       "1000",
				"PGID":       "1000",
				"TZ":         "Etc/UTC",
				"SERVERURL":  "auto",
				"SERVERPORT": "51820",
				"PEERS":      "1",
				"PEERDNS":    "auto",
				"ALLOWEDIPS": "0.0.0.0/0, ::/0",
			},
			CapAdd:     []string{"NET_ADMIN", "SYS_MODULE"},
			Sysctls:    []string{"net.ipv4.conf.all.src_valid_mark=1", "net.ipv4.ip_forward=1"},
			DataMounts: []string{"{inst}/config:/config", "/lib/modules:/lib/modules:ro"},
			Protocols:  []string{"wireguard"},
		},
		{
			ID:            "openvpn",
			Name:          "OpenVPN Server (Native VPN Core)",
			Category:      model.CategoryProxy,
			Edition:       "full",
			ApproxSizeMB:  45,
			GitHubRepo:    "hwdsl2/docker-openvpn-server",
			Description:   "Multi-arch Alpine OpenVPN server with EasyRSA PKI, AES-128-GCM, tls-crypt, and automatic client.ovpn generation.",
			DefaultImage:  "hwdsl2/openvpn-server",
			DefaultTag:    "latest",
			AvailableTags: []string{"latest"},
			ConfigFormat:  "env",
			SchemaVersion: "openvpn-2.6",
			DefaultPorts:  []model.PortMapping{{HostPort: 1194, ContainerPort: 1194, Protocol: "udp"}},
			DefaultEnv: map[string]string{
				"VPN_PROTO":       "udp",
				"VPN_PORT":        "1194",
				"VPN_CLIENT_NAME": "um-uient",
			},
			CapAdd:     []string{"NET_ADMIN"},
			Devices:    []string{"/dev/net/tun:/dev/net/tun"},
			Sysctls:    []string{"net.ipv4.ip_forward=1"},
			DataMounts: []string{"{inst}/openvpn:/etc/openvpn"},
			Protocols:  []string{"openvpn"},
		},
		{
			ID:            "shadowsocks-rust",
			Name:          "Shadowsocks-Rust",
			Category:      model.CategoryProxy,
			Edition:       "full",
			ApproxSizeMB:  35,
			GitHubRepo:    "shadowsocks/shadowsocks-rust",
			Description:   "High-performance Shadowsocks AEAD & SS-2022 Rust implementation.",
			DefaultImage:  "ghcr.io/shadowsocks/ssserver-rust",
			DefaultTag:    "latest",
			AvailableTags: []string{"latest"},
			ConfigPath:    "/etc/shadowsocks-rust/config.json",
			ConfigFormat:  "json",
			SchemaVersion: "ss-rust-latest",
			DefaultPorts:  []model.PortMapping{{HostPort: 8388, ContainerPort: 8388, Protocol: "tcp+udp"}},
			Protocols:     []string{"shadowsocks"},
		},

		{
			ID:            "nginx",
			Name:          "Nginx",
			Category:      model.CategoryIngress,
			Edition:       "standard",
			ApproxSizeMB:  45,
			Description:   "Core reverse proxy, SNI stream multiplexer, and static camouflage web server.",
			DefaultImage:  "nginx",
			DefaultTag:    "1.27-alpine",
			AvailableTags: []string{"1.27-alpine", "1.26-alpine", "stable-alpine"},
			ConfigPath:    "/etc/nginx/nginx.conf",
			ConfigFormat:  "conf",
			ValidateCmd:   []string{"nginx", "-t"},
			ReloadCmd:     []string{"nginx", "-s", "reload"},
			SchemaVersion: "nginx-1.27",
			DefaultPorts:  []model.PortMapping{{HostPort: 80, ContainerPort: 80, Protocol: "tcp"}, {HostPort: 443, ContainerPort: 443, Protocol: "tcp"}},
		},
		{
			ID:            "caddy",
			Name:          "Caddy",
			Category:      model.CategoryIngress,
			Edition:       "standard",
			ApproxSizeMB:  50,
			Description:   "Automatic HTTPS/ACME reverse proxy and web server.",
			DefaultImage:  "caddy",
			DefaultTag:    "2.9-alpine",
			AvailableTags: []string{"2.9-alpine", "2.8-alpine", "2-alpine"},
			ConfigPath:    "/etc/caddy/Caddyfile",
			ConfigFormat:  "conf",
			ValidateCmd:   []string{"caddy", "validate", "--config", "/etc/caddy/Caddyfile"},
			ReloadCmd:     []string{"caddy", "reload", "--config", "/etc/caddy/Caddyfile"},
			SchemaVersion: "caddy-v2",
			DefaultPorts:  []model.PortMapping{{HostPort: 80, ContainerPort: 80, Protocol: "tcp"}, {HostPort: 443, ContainerPort: 443, Protocol: "tcp+udp"}},
		},
		{
			ID:            "haproxy",
			Name:          "HAProxy",
			Category:      model.CategoryIngress,
			Edition:       "full",
			ApproxSizeMB:  40,
			Description:   "Layer 4/7 load balancer and SNI passthrough router.",
			DefaultImage:  "haproxy",
			DefaultTag:    "3.0-alpine",
			AvailableTags: []string{"3.0-alpine", "2.9-alpine", "lts-alpine"},
			ConfigPath:    "/usr/local/etc/haproxy/haproxy.cfg",
			ConfigFormat:  "conf",
			ValidateCmd:   []string{"haproxy", "-c", "-f", "/usr/local/etc/haproxy/haproxy.cfg"},
			ReloadCmd:     []string{"kill", "-USR2", "1"},
			CapAdd:        []string{"NET_BIND_SERVICE"},
			SchemaVersion: "haproxy-3.0",
			DefaultPorts:  []model.PortMapping{{HostPort: 443, ContainerPort: 443, Protocol: "tcp"}},
		},
		{
			ID:            "apache",
			Name:          "Apache HTTP Server",
			Category:      model.CategoryIngress,
			Edition:       "full",
			ApproxSizeMB:  70,
			Description:   "Classic Apache httpd for legacy Web2 apps and reverse proxying.",
			DefaultImage:  "httpd",
			DefaultTag:    "2.4-alpine",
			AvailableTags: []string{"2.4-alpine", "alpine"},
			ConfigPath:    "/usr/local/apache2/conf/httpd.conf",
			ConfigFormat:  "conf",
			ValidateCmd:   []string{"httpd", "-t"},
			ReloadCmd:     []string{"httpd", "-k", "graceful"},
			SchemaVersion: "httpd-2.4",
			DefaultPorts:  []model.PortMapping{{HostPort: 8080, ContainerPort: 80, Protocol: "tcp"}},
		},

		{
			ID:              "python",
			Name:            "Python Runtime (CPython / uv / FastAPI)",
			Category:        model.CategoryRuntime,
			Edition:         "standard",
			ApproxSizeMB:    130,
			Description:     "Lightweight Python runtime for automation workers, APIs, and 3x-ui SQLite migration.",
			DefaultImage:    "python",
			DefaultTag:      "3.12-slim",
			AvailableTags:   []string{"3.13-slim", "3.12-slim", "3.11-slim", "3.10-slim"},
			ConfigPath:      "/app/main.py",
			ConfigFormat:    "raw",
			DependencyFiles: []string{"requirements.txt", "pyproject.toml"},
			SchemaVersion:   "python-3.12",
			DefaultPorts:    []model.PortMapping{{HostPort: 8000, ContainerPort: 8000, Protocol: "tcp"}},
		},
		{
			ID:              "golang",
			Name:            "Go Toolchain & Binary Slot",
			Category:        model.CategoryRuntime,
			Edition:         "standard",
			ApproxSizeMB:    240,
			Description:     "Go container workspace with go.mod management and cross-platform static binary builds.",
			DefaultImage:    "golang",
			DefaultTag:      "1.23-alpine",
			AvailableTags:   []string{"1.24-alpine", "1.23-alpine", "1.22-alpine"},
			ConfigPath:      "/app/main.go",
			ConfigFormat:    "raw",
			DependencyFiles: []string{"go.mod", "go.sum"},
			SchemaVersion:   "go-1.23",
			DefaultPorts:    []model.PortMapping{{HostPort: 8080, ContainerPort: 8080, Protocol: "tcp"}},
		},
		{
			ID:              "cpp",
			Name:            "C++ Build & Native Runtime (GCC/Clang/CMake)",
			Category:        model.CategoryRuntime,
			Edition:         "full",
			ApproxSizeMB:    1400,
			Description:     "Containerized GCC/Clang + CMake/Ninja build environment for native binaries (~1.4 GB image).",
			DefaultImage:    "gcc",
			DefaultTag:      "14-bookworm",
			AvailableTags:   []string{"14-bookworm", "13-bookworm", "12-bookworm"},
			ConfigPath:      "/app/CMakeLists.txt",
			ConfigFormat:    "raw",
			DependencyFiles: []string{"CMakeLists.txt"},
			SchemaVersion:   "cpp20-cmake",
		},
		{
			ID:              "php",
			Name:            "PHP Runtime (Web2 / CMS)",
			Category:        model.CategoryRuntime,
			Edition:         "full",
			ApproxSizeMB:    420,
			Description:     "PHP-FPM / Apache runtime for traditional Web2 apps and CMS stacks.",
			DefaultImage:    "php",
			DefaultTag:      "8.3-apache",
			AvailableTags:   []string{"8.4-apache", "8.3-apache", "8.2-fpm-alpine", "7.4-apache"},
			ConfigPath:      "/var/www/html/index.php",
			ConfigFormat:    "raw",
			DependencyFiles: []string{"composer.json"},
			SchemaVersion:   "php-8.3",
			DefaultPorts:    []model.PortMapping{{HostPort: 8081, ContainerPort: 80, Protocol: "tcp"}},
		},
		{
			ID:              "nodejs",
			Name:            "Node.js Runtime",
			Category:        model.CategoryRuntime,
			Edition:         "standard",
			ApproxSizeMB:    140,
			Description:     "Node.js LTS container workspace for JavaScript/TypeScript services.",
			DefaultImage:    "node",
			DefaultTag:      "22-alpine",
			AvailableTags:   []string{"22-alpine", "20-alpine", "18-alpine"},
			ConfigPath:      "/app/index.js",
			ConfigFormat:    "raw",
			DependencyFiles: []string{"package.json"},
			SchemaVersion:   "node-22",
			DefaultPorts:    []model.PortMapping{{HostPort: 3000, ContainerPort: 3000, Protocol: "tcp"}},
		},
		{
			ID:              "rust",
			Name:            "Rust Toolchain & Worker",
			Category:        model.CategoryRuntime,
			Edition:         "full",
			ApproxSizeMB:    1500,
			Description:     "Cargo build and execution container for Rust microservices (lazy-pull ~1.5 GB only when started).",
			DefaultImage:    "rust",
			DefaultTag:      "1.83-slim",
			AvailableTags:   []string{"1.84-slim", "1.83-slim", "1.82-slim"},
			ConfigPath:      "/app/Cargo.toml",
			ConfigFormat:    "raw",
			DependencyFiles: []string{"Cargo.toml"},
			SchemaVersion:   "rust-2021",
		},
		{
			ID:            "bash",
			Name:          "Shell / Bash Automation Runner",
			Category:      model.CategoryRuntime,
			Edition:       "standard",
			ApproxSizeMB:  15,
			Description:   "Lightweight Alpine/Bash script runner with cron job scheduling.",
			DefaultImage:  "bash",
			DefaultTag:    "5.2-alpine3.20",
			AvailableTags: []string{"5.2-alpine3.20", "latest"},
			ConfigPath:    "/app/run.sh",
			ConfigFormat:  "raw",
			SchemaVersion: "bash-5.2",
		},

		{
			ID:            "camouflage-static",
			Name:          "Static Camouflage Web Site",
			Category:      model.CategoryWeb2,
			Edition:       "standard",
			ApproxSizeMB:  0,
			Description:   "Built-in static fallback website container served behind SNI/REALITY/WebSocket.",
			DefaultImage:  "nginx",
			DefaultTag:    "1.27-alpine",
			AvailableTags: []string{"1.27-alpine", "stable-alpine"},
			ConfigPath:    "/etc/nginx/nginx.conf",
			ConfigFormat:  "conf",
			ValidateCmd:   []string{"nginx", "-t"},
			ReloadCmd:     []string{"nginx", "-s", "reload"},
			SchemaVersion: "web2-static-v1",
			DefaultPorts:  []model.PortMapping{{HostPort: 8088, ContainerPort: 80, Protocol: "tcp"}},
		},
		{
			ID:            "mysql",
			Name:          "MySQL",
			Category:      model.CategoryWeb2,
			Edition:       "full",
			ApproxSizeMB:  580,
			Description:   "Relational database container for Web2 & CMS stacks.",
			DefaultImage:  "mysql",
			DefaultTag:    "8.4",
			AvailableTags: []string{"8.4", "8.0", "5.7"},
			ConfigFormat:  "env",
			SchemaVersion: "mysql-8.4",
			DefaultPorts:  []model.PortMapping{{HostPort: 3306, ContainerPort: 3306, Protocol: "tcp"}},
			DefaultEnv:    map[string]string{"MYSQL_ROOT_PASSWORD": "change-me", "MYSQL_DATABASE": "app"},
		},
		{
			ID:            "mariadb",
			Name:          "MariaDB",
			Category:      model.CategoryWeb2,
			Edition:       "full",
			ApproxSizeMB:  380,
			Description:   "Drop-in MySQL-compatible relational database widely required by third-party app store and CMS stacks.",
			DefaultImage:  "mariadb",
			DefaultTag:    "11.4",
			AvailableTags: []string{"11.4", "10.11", "latest"},
			ConfigFormat:  "env",
			SchemaVersion: "mariadb-11.4",
			DefaultPorts:  []model.PortMapping{{HostPort: 3306, ContainerPort: 3306, Protocol: "tcp"}},
			DefaultEnv:    map[string]string{"MARIADB_ROOT_PASSWORD": "change-me", "MARIADB_DATABASE": "app"},
		},
		{
			ID:            "postgres",
			Name:          "PostgreSQL",
			Category:      model.CategoryWeb2,
			Edition:       "full",
			ApproxSizeMB:  240,
			Description:   "PostgreSQL relational database container.",
			DefaultImage:  "postgres",
			DefaultTag:    "17-alpine",
			AvailableTags: []string{"17-alpine", "16-alpine", "15-alpine"},
			ConfigFormat:  "env",
			SchemaVersion: "postgres-17",
			DefaultPorts:  []model.PortMapping{{HostPort: 5432, ContainerPort: 5432, Protocol: "tcp"}},
			DefaultEnv:    map[string]string{"POSTGRES_PASSWORD": "change-me", "POSTGRES_DB": "app"},
		},
		{
			ID:            "redis",
			Name:          "Redis",
			Category:      model.CategoryWeb2,
			Edition:       "standard",
			ApproxSizeMB:  40,
			Description:   "In-memory cache and queue container.",
			DefaultImage:  "redis",
			DefaultTag:    "7.4-alpine",
			AvailableTags: []string{"7.4-alpine", "7.2-alpine"},
			ConfigFormat:  "env",
			SchemaVersion: "redis-7.4",
			DefaultPorts:  []model.PortMapping{{HostPort: 6379, ContainerPort: 6379, Protocol: "tcp"}},
		},
		{
			ID:            "wordpress",
			Name:          "WordPress CMS",
			Category:      model.CategoryWeb2,
			Edition:       "full",
			ApproxSizeMB:  680,
			Description:   "Classic WordPress container for full Web2 site or high-fidelity camouflage.",
			DefaultImage:  "wordpress",
			DefaultTag:    "6.7-php8.3-apache",
			AvailableTags: []string{"6.7-php8.3-apache", "6.6-php8.2-apache", "latest"},
			ConfigFormat:  "env",
			SchemaVersion: "wordpress-6.7",
			DefaultPorts:  []model.PortMapping{{HostPort: 8082, ContainerPort: 80, Protocol: "tcp"}},
		},

		{
			ID:             "xray-1x",
			Name:           "Xray-core 1.x (Legacy X-UI / 3x-ui)",
			Category:       model.CategoryLegacy,
			Edition:        "full",
			ApproxSizeMB:   40,
			Description:    "Legacy Xray 1.x container preserving XTLS-Direct, XTLS-Splice, early Vision, and 3x-ui JSON schemas.",
			DefaultImage:   "teddysun/xray",
			DefaultTag:     "1.8.24",
			AvailableTags:  []string{"1.8.24", "1.8.4", "1.7.5", "1.6.1"},
			ConfigPath:     "/etc/xray/config.json",
			ConfigFormat:   "json",
			ValidateCmd:    []string{"/usr/bin/xray", "run", "-test", "-config", "/etc/xray/config.json"},
			SupportsLegacy: true,
			SchemaVersion:  "xray-1.x-legacy",
			DefaultPorts:   []model.PortMapping{{HostPort: 1443, ContainerPort: 443, Protocol: "tcp"}},
			Protocols:      []string{"vless", "vmess", "trojan", "shadowsocks", "socks", "http", "dokodemo-door"},
		},
		{
			ID:             "v2ray-v4",
			Name:           "V2Ray-core v4 (Legacy JSON / v2-ui)",
			Category:       model.CategoryLegacy,
			Edition:        "full",
			ApproxSizeMB:   45,
			GitHubRepo:     "v2fly/v2ray-core",
			Description:    "Classic V2Ray v4 container with VMess AlterID, mKCP, TCP HTTP masquerade, QUIC, and DomainSocket.",
			DefaultImage:   "v2fly/v2fly-core",
			DefaultTag:     "v4.45.0",
			AvailableTags:  []string{"v4.45.0", "v4.34.0"},
			ConfigPath:     "/etc/v2ray/config.json",
			ConfigFormat:   "json",
			ValidateCmd:    []string{"v2ray", "-test", "-config", "/etc/v2ray/config.json"},
			SupportsLegacy: true,
			SchemaVersion:  "v2ray-v4-legacy",
			DefaultPorts:   []model.PortMapping{{HostPort: 10086, ContainerPort: 10086, Protocol: "tcp+udp"}},
			Protocols:      []string{"vmess", "vless", "shadowsocks", "trojan", "socks", "http", "dokodemo-door"},
		},
		{
			ID:             "v2ray-v5",
			Name:           "V2Ray-core v5",
			Category:       model.CategoryLegacy,
			Edition:        "full",
			ApproxSizeMB:   45,
			GitHubRepo:     "v2fly/v2ray-core",
			Description:    "V2Ray v5 container supporting both v4 compatibility mode and v5 JSON/Protobuf schema.",
			DefaultImage:   "v2fly/v2fly-core",
			DefaultTag:     "latest",
			AvailableTags:  []string{"latest", "v5.16.1"},
			ConfigPath:     "/etc/v2ray/config.json",
			ConfigFormat:   "json",
			ValidateCmd:    []string{"v2ray", "test", "-c", "/etc/v2ray/config.json"},
			SupportsLegacy: true,
			SchemaVersion:  "v2ray-v5",
			DefaultPorts:   []model.PortMapping{{HostPort: 10087, ContainerPort: 10086, Protocol: "tcp+udp"}},
			Protocols:      []string{"vmess", "vless", "shadowsocks", "trojan", "socks", "http", "dokodemo-door"},
		},

		{
			ID:            "alert-webhook",
			Name:          "System Alert & Webhook Relay",
			Category:      model.CategoryAddon,
			Edition:       "full",
			ApproxSizeMB:  8,
			Description:   "Lightweight notification bridge for Telegram, Discord, or custom webhooks.",
			DefaultImage:  "alpine",
			DefaultTag:    "3.21",
			AvailableTags: []string{"3.21", "3.20"},
			ConfigFormat:  "env",
			SchemaVersion: "addon-v1",
		},
		{
			ID:            "api-bridge",
			Name:          "Custom API Adapter Slot",
			Category:      model.CategoryAddon,
			Edition:       "full",
			ApproxSizeMB:  8,
			Description:   "Generic container slot for custom API bridges and third-party integrations.",
			DefaultImage:  "alpine",
			DefaultTag:    "3.21",
			AvailableTags: []string{"3.21", "3.20"},
			ConfigFormat:  "env",
			SchemaVersion: "addon-v1",
		},
	}
}
