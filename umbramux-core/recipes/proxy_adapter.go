package recipes

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/exporter"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

type ProxyKernelAdapter interface {
	ID() string
	Spec() model.ProxyKernelSpec
	Validate(req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) error
	Preview(e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) (model.ProxyPreviewResult, error)
	Build(ctx context.Context, e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec, autoStart bool, res DeployResult) (DeployResult, error)
}

func (e *Engine) ensureProxyAdaptersLocked() {
	if e.adapters != nil {
		return
	}
	e.adapters = map[string]ProxyKernelAdapter{}
	e.adapterOrder = nil
	for _, ad := range builtinProxyAdapters() {
		id := strings.ToLower(strings.TrimSpace(ad.ID()))
		if id == "" {
			continue
		}
		if _, exists := e.adapters[id]; !exists {
			e.adapterOrder = append(e.adapterOrder, id)
		}
		e.adapters[id] = ad
	}
}

func (e *Engine) ensureProxyAdapters() {
	e.adapterMu.RLock()
	ready := e.adapters != nil
	e.adapterMu.RUnlock()
	if ready {
		return
	}
	e.adapterMu.Lock()
	defer e.adapterMu.Unlock()
	e.ensureProxyAdaptersLocked()
}

func (e *Engine) RegisterProxyAdapter(adapter ProxyKernelAdapter) {
	if adapter == nil || strings.TrimSpace(adapter.ID()) == "" {
		return
	}
	e.adapterMu.Lock()
	defer e.adapterMu.Unlock()
	e.ensureProxyAdaptersLocked()
	id := strings.ToLower(strings.TrimSpace(adapter.ID()))
	if _, exists := e.adapters[id]; !exists {
		e.adapterOrder = append(e.adapterOrder, id)
	}
	e.adapters[id] = adapter
}

func (e *Engine) ProxyBuilderCatalog() []model.ProxyKernelSpec {
	return e.ProxyBuilderCatalogForEdition(config.EditionStandard)
}

func (e *Engine) ProxyBuilderCatalogForEdition(edition string) []model.ProxyKernelSpec {
	e.ensureProxyAdapters()
	e.adapterMu.RLock()
	defer e.adapterMu.RUnlock()
	includeFull := strings.EqualFold(strings.TrimSpace(edition), config.EditionFull) ||
		strings.EqualFold(strings.TrimSpace(edition), "all")
	out := make([]model.ProxyKernelSpec, 0, len(e.adapterOrder))
	for _, id := range e.adapterOrder {
		ad := e.adapters[id]
		if ad == nil {
			continue
		}
		sp := ad.Spec()
		if !includeFull && !strings.EqualFold(sp.Edition, config.EditionStandard) {
			continue
		}
		out = append(out, sp)
	}
	return out
}

func (e *Engine) lookupProxyAdapter(kernelID, protocolID string) (ProxyKernelAdapter, model.ProxyKernelSpec, model.ProxyProtocolSpec, error) {
	e.ensureProxyAdapters()
	e.adapterMu.RLock()
	kID := strings.ToLower(strings.TrimSpace(kernelID))
	pID := strings.ToLower(strings.TrimSpace(protocolID))
	ad, ok := e.adapters[kID]
	e.adapterMu.RUnlock()
	if !ok || ad == nil {
		return nil, model.ProxyKernelSpec{}, model.ProxyProtocolSpec{}, fmt.Errorf("unsupported proxy kernel %q (standard: xray, sing-box, hysteria2, wireguard, naiveproxy)", kernelID)
	}
	sp := ad.Spec()
	if pID == "" && len(sp.Protocols) > 0 {
		return ad, sp, sp.Protocols[0], nil
	}
	for _, p := range sp.Protocols {
		if p.ID == pID || p.Protocol == pID {
			return ad, sp, p, nil
		}
	}
	if kID == "xray" && pID == "vmess-tls" {
		for _, p := range sp.Protocols {
			if p.ID == "vmess-ws" {
				return ad, sp, p, nil
			}
		}
	}
	return ad, sp, model.ProxyProtocolSpec{}, fmt.Errorf("kernel %q does not support protocol %q", kernelID, protocolID)
}

func (e *Engine) PreviewProxyBuild(req model.ProxyBuildRequest) (model.ProxyPreviewResult, error) {
	ad, _, protoSpec, err := e.lookupProxyAdapter(req.Kernel, req.ProtocolID)
	if err != nil {
		return model.ProxyPreviewResult{}, err
	}
	if err := ad.Validate(req, protoSpec); err != nil {
		return model.ProxyPreviewResult{}, err
	}
	return ad.Preview(e, req, protoSpec)
}

func paramStr(req model.ProxyBuildRequest, key, fallback string) string {
	if req.Params != nil {
		if raw, ok := req.Params[key]; ok && raw != nil {
			switch v := raw.(type) {
			case string:
				if s := strings.TrimSpace(v); s != "" {
					return s
				}
			case float64:
				if v != 0 {
					return strconv.FormatInt(int64(v), 10)
				}
			case int:
				if v != 0 {
					return strconv.Itoa(v)
				}
			case bool:
				if v {
					return "true"
				}
				return "false"
			}
		}
	}
	return strings.TrimSpace(fallback)
}

func paramInt(req model.ProxyBuildRequest, key string, fallback int) int {
	if req.Params != nil {
		if raw, ok := req.Params[key]; ok && raw != nil {
			switch v := raw.(type) {
			case int:
				return v
			case int64:
				return int(v)
			case float64:
				return int(v)
			case string:
				if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
					return n
				}
			}
		}
	}
	return fallback
}

func paramBool(req model.ProxyBuildRequest, key string, fallback bool) bool {
	if req.Params != nil {
		if raw, ok := req.Params[key]; ok && raw != nil {
			switch v := raw.(type) {
			case bool:
				return v
			case string:
				low := strings.ToLower(strings.TrimSpace(v))
				if low == "true" || low == "1" || low == "yes" || low == "on" {
					return true
				}
				if low == "false" || low == "0" || low == "no" || low == "off" {
					return false
				}
			case float64:
				return v != 0
			case int:
				return v != 0
			}
		}
	}
	return fallback
}

func paramCSV(req model.ProxyBuildRequest, key string, fallback []string) []string {
	raw := paramStr(req, key, "")
	if raw == "" {
		return fallback
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return out
}

func sanitizeCaddyToken(raw string) string {
	cleaned := strings.NewReplacer("\r", "", "\n", "", "{", "", "}", "", "\"", "", "'", "", "`", "", ";", "").Replace(strings.TrimSpace(raw))
	return strings.Join(strings.Fields(cleaned), "")
}

func sanitizeConfigLine(raw string) string {
	return strings.TrimSpace(strings.NewReplacer("\r", "", "\n", "", "{", "", "}", "").Replace(raw))
}

func optsFromStrings(vals ...string) []model.ProxyFieldOption {
	out := make([]model.ProxyFieldOption, 0, len(vals))
	for _, v := range vals {
		out = append(out, model.ProxyFieldOption{Value: v, Label: v})
	}
	return out
}

func fpFieldOptions() []model.ProxyFieldOption {
	return []model.ProxyFieldOption{
		{Value: "chrome", Label: "chrome (recommended)"},
		{Value: "firefox", Label: "firefox"},
		{Value: "safari", Label: "safari"},
		{Value: "ios", Label: "ios"},
		{Value: "android", Label: "android"},
		{Value: "edge", Label: "edge"},
		{Value: "randomized", Label: "randomized"},
	}
}

func ssMethodOptions(includeLegacy bool) []model.ProxyFieldOption {
	out := []model.ProxyFieldOption{
		{Value: "2022-blake3-aes-128-gcm", Label: "2022-blake3-aes-128-gcm (recommended)"},
		{Value: "2022-blake3-aes-256-gcm", Label: "2022-blake3-aes-256-gcm"},
		{Value: "2022-blake3-chacha20-poly1305", Label: "2022-blake3-chacha20-poly1305"},
	}
	if includeLegacy {
		out = append(out,
			model.ProxyFieldOption{Value: "aes-256-gcm", Label: "aes-256-gcm (AEAD)"},
			model.ProxyFieldOption{Value: "chacha20-ietf-poly1305", Label: "chacha20-ietf-poly1305 (AEAD)"},
		)
	}
	return out
}

func xhttpModeOptions() []model.ProxyFieldOption {
	return []model.ProxyFieldOption{
		{Value: "auto", Label: "auto (recommended)"},
		{Value: "packet-up", Label: "packet-up"},
		{Value: "stream-up", Label: "stream-up"},
		{Value: "stream-one", Label: "stream-one"},
	}
}

func builtinProxyAdapters() []ProxyKernelAdapter {
	return []ProxyKernelAdapter{
		xrayAdapter{},
		singBoxAdapter{},
		hysteria2Adapter{},
		wireGuardAdapter{},
		naiveProxyAdapter{},
		mihomoAdapter{},
		tuicAdapter{},
		openVPNAdapter{},
		shadowsocksRustAdapter{},
		xrayPrePQCAdapter{},
		xray1xAdapter{},
		v2rayV4Adapter{},
		v2rayV5Adapter{},
	}
}

type xrayAdapter struct{}

func (xrayAdapter) ID() string { return "xray" }

func (xrayAdapter) Spec() model.ProxyKernelSpec {
	return model.ProxyKernelSpec{
		ID:            "xray",
		Name:          "Xray-core (Modern Primary Core)",
		DefaultTag:    "latest",
		AvailableTags: []string{"latest", "26.9.30", "26.3.27"},
		Summary:       "Modern primary core supporting VLESS Vision/REALITY (PQC), XHTTP (SplitHTTP), HTTPUpgrade, WebSocket, gRPC, VMess, Trojan, and SS-2022.",
		Edition:       config.EditionStandard,
		Primary:       true,
		Protocols: []model.ProxyProtocolSpec{
			{
				ID:           "vless-reality",
				Name:         "VLESS + REALITY (TCP / XHTTP / gRPC)",
				Protocol:     "vless",
				Transport:    "tcp",
				DefaultPort:  443,
				Security:     "reality",
				Summary:      "No domain or X.509 cert required; supports Vision TCP, XHTTP (SplitHTTP), and gRPC with auto X25519 keys.",
				SupportsSNI:  true,
				SupportsUUID: true,
				SupportsPath: true,
				Networks:     []string{"tcp", "xhttp", "grpc"},
				Fields: []model.ProxyFieldSpec{
					{Key: "network", Label: "Transport Network", Type: "select", Group: "transport", Tier: "basic", Default: "tcp", Options: []model.ProxyFieldOption{{Value: "tcp", Label: "TCP (Raw + Vision)"}, {Value: "xhttp", Label: "XHTTP (SplitHTTP)"}, {Value: "grpc", Label: "gRPC"}}},
					{Key: "sni", Label: "REALITY Camouflage SNI", Type: "text", Group: "security", Tier: "basic", Default: "www.microsoft.com", Placeholder: "www.microsoft.com"},
					{Key: "fingerprint", Label: "uTLS Fingerprint", Type: "select", Group: "security", Tier: "basic", Default: "chrome", Options: fpFieldOptions()},
					{Key: "custom_uuid", Label: "Custom UUID (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"},
					{Key: "xhttp_mode", Label: "XHTTP Mode", Type: "select", Group: "transport", Tier: "basic", Default: "auto", Options: xhttpModeOptions(), VisibleWhen: map[string][]string{"network": {"xhttp"}}},
					{Key: "path", Label: "XHTTP Path / gRPC ServiceName", Type: "text", Group: "transport", Tier: "basic", Placeholder: "/xhttp-edge or grpc-edge", VisibleWhen: map[string][]string{"network": {"xhttp", "grpc"}}},
					{Key: "host", Label: "Transport Host Header (optional)", Type: "text", Group: "transport", Tier: "advanced", Placeholder: "Leave blank to follow SNI", VisibleWhen: map[string][]string{"network": {"xhttp"}}},
					{Key: "flow", Label: "XTLS Flow Control", Type: "select", Group: "auth", Tier: "advanced", Default: "xtls-rprx-vision", Options: []model.ProxyFieldOption{{Value: "xtls-rprx-vision", Label: "xtls-rprx-vision (recommended)"}, {Value: "none", Label: "None"}}, VisibleWhen: map[string][]string{"network": {"tcp"}}},
					{Key: "reality_dest", Label: "REALITY Handshake Target (host:port)", Type: "text", Group: "security", Tier: "advanced", Placeholder: "Defaults to <SNI>:443"},
					{Key: "short_id", Label: "REALITY Short IDs (hex, comma-separated)", Type: "text", Group: "security", Tier: "advanced", Placeholder: "Auto-generated 8-hex ID if blank"},
					{Key: "spider_x", Label: "REALITY SpiderX Path", Type: "text", Group: "security", Tier: "advanced", Default: "/", Placeholder: "/"},
					{Key: "vless_encryption", Label: "VLESS Encryption (none or PQC string)", Type: "text", Group: "security", Tier: "advanced", Default: "none", Placeholder: "none"},
					{Key: "sniffing", Label: "Enable Traffic Sniffing (HTTP/TLS/QUIC)", Type: "bool", Group: "tuning", Tier: "advanced", Default: "true"},
					{Key: "tcp_fast_open", Label: "Enable TCP Fast Open (sockopt)", Type: "bool", Group: "tuning", Tier: "advanced", Default: "false"},
					{Key: "block_cn", Label: "Block CN & private egress (anti-return ACL)", Type: "bool", Group: "routing", Tier: "advanced", Default: "true"},
				},
			},
			{
				ID:               "vless-tls",
				Name:             "VLESS + TLS (Vision / XHTTP / WS / HTTPUpgrade / gRPC)",
				Protocol:         "vless",
				Transport:        "tcp",
				DefaultPort:      443,
				Security:         "tls",
				Summary:          "Standard X.509 TLS with mid-nginx camouflage fallback on TCP, or CDN-friendly XHTTP / WebSocket / HTTPUpgrade / gRPC.",
				SupportsSNI:      true,
				NeedsCert:        true,
				SupportsUUID:     true,
				SupportsPath:     true,
				SupportsFallback: true,
				Networks:         []string{"tcp", "xhttp", "ws", "httpupgrade", "grpc"},
				Fields: []model.ProxyFieldSpec{
					{Key: "network", Label: "Transport Network", Type: "select", Group: "transport", Tier: "basic", Default: "tcp", Options: []model.ProxyFieldOption{{Value: "tcp", Label: "TCP (Vision + Fallback)"}, {Value: "xhttp", Label: "XHTTP (SplitHTTP)"}, {Value: "ws", Label: "WebSocket"}, {Value: "httpupgrade", Label: "HTTPUpgrade"}, {Value: "grpc", Label: "gRPC"}}},
					{Key: "sni", Label: "TLS SNI Domain", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. edge.example.com"},
					{Key: "shared_cert_host", Label: "Reuse Cert Center Host (blank = auto)", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. example.com"},
					{Key: "custom_uuid", Label: "Custom UUID (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"},
					{Key: "xhttp_mode", Label: "XHTTP Mode", Type: "select", Group: "transport", Tier: "basic", Default: "auto", Options: xhttpModeOptions(), VisibleWhen: map[string][]string{"network": {"xhttp"}}},
					{Key: "path", Label: "Path / gRPC ServiceName", Type: "text", Group: "transport", Tier: "basic", Placeholder: "/ws-edge or /xhttp-edge", VisibleWhen: map[string][]string{"network": {"xhttp", "ws", "httpupgrade", "grpc"}}},
					{Key: "host", Label: "Host Header (CDN / SNI override)", Type: "text", Group: "transport", Tier: "advanced", Placeholder: "Defaults to SNI", VisibleWhen: map[string][]string{"network": {"xhttp", "ws", "httpupgrade"}}},
					{Key: "flow", Label: "XTLS Flow Control", Type: "select", Group: "auth", Tier: "advanced", Default: "xtls-rprx-vision", Options: []model.ProxyFieldOption{{Value: "xtls-rprx-vision", Label: "xtls-rprx-vision"}, {Value: "none", Label: "None"}}, VisibleWhen: map[string][]string{"network": {"tcp"}}},
					{Key: "alpn", Label: "TLS ALPN (comma-separated)", Type: "text", Group: "security", Tier: "advanced", Default: "h2,http/1.1", Placeholder: "h2,http/1.1"},
					{Key: "min_tls_version", Label: "Minimum TLS Version", Type: "select", Group: "security", Tier: "advanced", Default: "1.2", Options: optsFromStrings("1.2", "1.3")},
					{Key: "reject_unknown_sni", Label: "Reject Unknown SNI Handshakes", Type: "bool", Group: "security", Tier: "advanced", Default: "false"},
					{Key: "sniffing", Label: "Enable Traffic Sniffing", Type: "bool", Group: "tuning", Tier: "advanced", Default: "true"},
					{Key: "tcp_fast_open", Label: "Enable TCP Fast Open (sockopt)", Type: "bool", Group: "tuning", Tier: "advanced", Default: "false"},
					{Key: "block_cn", Label: "Block CN & private egress (anti-return ACL)", Type: "bool", Group: "routing", Tier: "advanced", Default: "true"},
				},
			},
			{
				ID:           "vmess-ws",
				Name:         "VMess + TLS (WS / XHTTP / HTTPUpgrade / gRPC)",
				Protocol:     "vmess",
				Transport:    "tcp",
				DefaultPort:  443,
				Security:     "tls",
				Summary:      "Compatible VMess TLS supporting WebSocket, XHTTP, HTTPUpgrade, gRPC, and TCP with port 443 SNI coexistence.",
				SupportsSNI:  true,
				NeedsCert:    true,
				SupportsUUID: true,
				SupportsPath: true,
				Networks:     []string{"ws", "xhttp", "httpupgrade", "grpc", "tcp"},
				Fields: []model.ProxyFieldSpec{
					{Key: "network", Label: "Transport Network", Type: "select", Group: "transport", Tier: "basic", Default: "ws", Options: []model.ProxyFieldOption{{Value: "ws", Label: "WebSocket (CDN ready)"}, {Value: "xhttp", Label: "XHTTP (SplitHTTP)"}, {Value: "httpupgrade", Label: "HTTPUpgrade"}, {Value: "grpc", Label: "gRPC"}, {Value: "tcp", Label: "TCP"}}},
					{Key: "sni", Label: "TLS SNI Domain", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. cdn.example.com"},
					{Key: "shared_cert_host", Label: "Reuse Cert Center Host (blank = auto)", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. example.com"},
					{Key: "custom_uuid", Label: "Custom UUID (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"},
					{Key: "path", Label: "Path / gRPC ServiceName", Type: "text", Group: "transport", Tier: "basic", Placeholder: "/ws-edge (auto if blank)", VisibleWhen: map[string][]string{"network": {"ws", "xhttp", "httpupgrade", "grpc"}}},
					{Key: "xhttp_mode", Label: "XHTTP Mode", Type: "select", Group: "transport", Tier: "advanced", Default: "auto", Options: xhttpModeOptions(), VisibleWhen: map[string][]string{"network": {"xhttp"}}},
					{Key: "host", Label: "Host Header (optional)", Type: "text", Group: "transport", Tier: "advanced", Placeholder: "Defaults to SNI"},
					{Key: "alpn", Label: "TLS ALPN", Type: "text", Group: "security", Tier: "advanced", Default: "http/1.1", Placeholder: "h2,http/1.1"},
					{Key: "min_tls_version", Label: "Minimum TLS Version", Type: "select", Group: "security", Tier: "advanced", Default: "1.2", Options: optsFromStrings("1.2", "1.3")},
					{Key: "sniffing", Label: "Enable Traffic Sniffing", Type: "bool", Group: "tuning", Tier: "advanced", Default: "true"},
					{Key: "block_cn", Label: "Block CN & private egress", Type: "bool", Group: "routing", Tier: "advanced", Default: "true"},
				},
			},
			{
				ID:               "trojan-tls",
				Name:             "Trojan + TLS (TCP / WS / XHTTP / gRPC)",
				Protocol:         "trojan",
				Transport:        "tcp",
				DefaultPort:      443,
				Security:         "tls",
				Summary:          "Broadly compatible Trojan TLS supporting TCP, WebSocket, XHTTP, and gRPC with port 443 SNI multiplexing.",
				SupportsSNI:      true,
				NeedsCert:        true,
				SupportsPassword: true,
				SupportsPath:     true,
				Networks:         []string{"tcp", "ws", "xhttp", "grpc"},
				Fields: []model.ProxyFieldSpec{
					{Key: "network", Label: "Transport Network", Type: "select", Group: "transport", Tier: "basic", Default: "tcp", Options: []model.ProxyFieldOption{{Value: "tcp", Label: "TCP"}, {Value: "ws", Label: "WebSocket"}, {Value: "xhttp", Label: "XHTTP (SplitHTTP)"}, {Value: "grpc", Label: "gRPC"}}},
					{Key: "sni", Label: "TLS SNI Domain", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. edge.example.com"},
					{Key: "shared_cert_host", Label: "Reuse Cert Center Host (blank = auto)", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. example.com"},
					{Key: "custom_password", Label: "Trojan Password (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "Auto-generated if blank"},
					{Key: "path", Label: "Path / gRPC ServiceName", Type: "text", Group: "transport", Tier: "basic", Placeholder: "/tj-edge (auto if blank)", VisibleWhen: map[string][]string{"network": {"ws", "xhttp", "grpc"}}},
					{Key: "xhttp_mode", Label: "XHTTP Mode", Type: "select", Group: "transport", Tier: "advanced", Default: "auto", Options: xhttpModeOptions(), VisibleWhen: map[string][]string{"network": {"xhttp"}}},
					{Key: "host", Label: "Host Header (optional)", Type: "text", Group: "transport", Tier: "advanced", Placeholder: "Defaults to SNI"},
					{Key: "alpn", Label: "TLS ALPN", Type: "text", Group: "security", Tier: "advanced", Default: "h2,http/1.1", Placeholder: "h2,http/1.1"},
					{Key: "min_tls_version", Label: "Minimum TLS Version", Type: "select", Group: "security", Tier: "advanced", Default: "1.2", Options: optsFromStrings("1.2", "1.3")},
					{Key: "sniffing", Label: "Enable Traffic Sniffing", Type: "bool", Group: "tuning", Tier: "advanced", Default: "true"},
					{Key: "block_cn", Label: "Block CN & private egress", Type: "bool", Group: "routing", Tier: "advanced", Default: "true"},
				},
			},
			{
				ID:               "shadowsocks",
				Name:             "Shadowsocks (SS-2022 / AEAD)",
				Protocol:         "shadowsocks",
				Transport:        "tcp+udp",
				DefaultPort:      8388,
				Security:         "none",
				Summary:          "Built-in Xray Shadowsocks supporting 2022-blake3 and classic AEAD ciphers without extra containers.",
				SupportsPassword: true,
				SupportsMethod:   true,
				Methods:          []string{"2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305", "aes-256-gcm", "chacha20-ietf-poly1305"},
				Fields: []model.ProxyFieldSpec{
					{Key: "method", Label: "Cipher Method", Type: "select", Group: "auth", Tier: "basic", Default: "2022-blake3-aes-128-gcm", Options: ssMethodOptions(true)},
					{Key: "custom_password", Label: "Password / Base64 PSK (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "Auto-generated compliant key if blank"},
					{Key: "ss_network", Label: "Relay Protocol Mode", Type: "select", Group: "transport", Tier: "advanced", Default: "tcp,udp", Options: []model.ProxyFieldOption{{Value: "tcp,udp", Label: "TCP + UDP"}, {Value: "tcp", Label: "TCP Only"}, {Value: "udp", Label: "UDP Only"}}},
					{Key: "block_cn", Label: "Block CN & private egress", Type: "bool", Group: "routing", Tier: "advanced", Default: "true"},
				},
			},
		},
	}
}

func (xrayAdapter) Validate(req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) error {
	if req.CustomUUID != "" && !config.IsValidUUID(strings.TrimSpace(req.CustomUUID)) {
		return fmt.Errorf("invalid custom_uuid %q: expected RFC 4122 UUID", req.CustomUUID)
	}
	return nil
}

func (xrayAdapter) Preview(e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) (model.ProxyPreviewResult, error) {
	return e.previewXrayConfig(req, proto)
}

func (xrayAdapter) Build(ctx context.Context, e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec, autoStart bool, res DeployResult) (DeployResult, error) {
	switch proto.ID {
	case "vless-reality":
		return e.buildXrayVVR(ctx, req, autoStart, res)
	case "vless-tls":
		return e.buildXrayVlessTLS(ctx, req, autoStart, res)
	case "vmess-ws":
		return e.buildXrayVMessWS(ctx, req, autoStart, res)
	case "trojan-tls":
		return e.buildXrayTrojanTLS(ctx, req, autoStart, res)
	case "shadowsocks":
		return e.buildXrayShadowsocks(ctx, req, autoStart, res)
	default:
		return res, fmt.Errorf("unhandled xray protocol %q", proto.ID)
	}
}

type singBoxAdapter struct{}

func (singBoxAdapter) ID() string { return "sing-box" }

func (singBoxAdapter) Spec() model.ProxyKernelSpec {
	return model.ProxyKernelSpec{
		ID:            "sing-box",
		Name:          "Sing-box (Universal Modern Core)",
		DefaultTag:    "v1.11.0",
		AvailableTags: []string{"v1.11.0", "v1.10.7", "latest"},
		Summary:       "All-in-one core supporting VLESS REALITY/TLS, VMess, Trojan, Hysteria 2, TUIC v5, AnyTLS, and Shadowsocks 2022 with automatic version dialect matching.",
		Edition:       config.EditionStandard,
		Primary:       true,
		Protocols: []model.ProxyProtocolSpec{
			{
				ID:           "vless-reality",
				Name:         "VLESS + REALITY (TCP / WS / gRPC / HTTPUpgrade)",
				Protocol:     "vless",
				Transport:    "tcp",
				DefaultPort:  443,
				Security:     "reality",
				Summary:      "Native Sing-box VLESS REALITY with Vision flow, optional Multiplex/Brutal, and port 443 SNI coexistence.",
				SupportsSNI:  true,
				SupportsUUID: true,
				SupportsPath: true,
				Networks:     []string{"tcp", "ws", "grpc", "httpupgrade"},
				Fields: []model.ProxyFieldSpec{
					{Key: "network", Label: "Transport Network", Type: "select", Group: "transport", Tier: "basic", Default: "tcp", Options: []model.ProxyFieldOption{{Value: "tcp", Label: "TCP (Vision)"}, {Value: "ws", Label: "WebSocket"}, {Value: "grpc", Label: "gRPC"}, {Value: "httpupgrade", Label: "HTTPUpgrade"}}},
					{Key: "sni", Label: "REALITY Camouflage SNI", Type: "text", Group: "security", Tier: "basic", Default: "www.microsoft.com", Placeholder: "www.microsoft.com"},
					{Key: "fingerprint", Label: "uTLS Fingerprint", Type: "select", Group: "security", Tier: "basic", Default: "chrome", Options: fpFieldOptions()},
					{Key: "custom_uuid", Label: "Custom UUID (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"},
					{Key: "path", Label: "WS / HTTPUpgrade Path / gRPC Service", Type: "text", Group: "transport", Tier: "basic", Placeholder: "/ws-sb", VisibleWhen: map[string][]string{"network": {"ws", "grpc", "httpupgrade"}}},
					{Key: "host", Label: "Transport Host Header", Type: "text", Group: "transport", Tier: "advanced", Placeholder: "Defaults to SNI", VisibleWhen: map[string][]string{"network": {"ws", "httpupgrade"}}},
					{Key: "flow", Label: "XTLS Flow Control", Type: "select", Group: "auth", Tier: "advanced", Default: "xtls-rprx-vision", Options: []model.ProxyFieldOption{{Value: "xtls-rprx-vision", Label: "xtls-rprx-vision"}, {Value: "none", Label: "None"}}, VisibleWhen: map[string][]string{"network": {"tcp"}}},
					{Key: "reality_dest", Label: "Handshake Server (host:port)", Type: "text", Group: "security", Tier: "advanced", Placeholder: "Defaults to <SNI>:443"},
					{Key: "short_id", Label: "Short IDs (hex, comma-separated)", Type: "text", Group: "security", Tier: "advanced", Placeholder: "Auto-generated if blank"},
					{Key: "multiplex", Label: "Enable Sing-box Multiplex (sing-mux)", Type: "bool", Group: "tuning", Tier: "advanced", Default: "false"},
					{Key: "sniff", Label: "Enable Protocol Sniffing", Type: "bool", Group: "tuning", Tier: "advanced", Default: "true"},
					{Key: "block_cn", Label: "Block private egress routes", Type: "bool", Group: "routing", Tier: "advanced", Default: "true"},
				},
			},
			{
				ID:           "vless-tls",
				Name:         "VLESS + TLS (TCP / WS / gRPC / HTTPUpgrade)",
				Protocol:     "vless",
				Transport:    "tcp",
				DefaultPort:  443,
				Security:     "tls",
				Summary:      "Native Sing-box VLESS over X.509 TLS with Cert Center binding and 443 SNI coexistence.",
				SupportsSNI:  true,
				NeedsCert:    true,
				SupportsUUID: true,
				SupportsPath: true,
				Networks:     []string{"tcp", "ws", "grpc", "httpupgrade"},
				Fields: []model.ProxyFieldSpec{
					{Key: "network", Label: "Transport Network", Type: "select", Group: "transport", Tier: "basic", Default: "tcp", Options: []model.ProxyFieldOption{{Value: "tcp", Label: "TCP (Vision)"}, {Value: "ws", Label: "WebSocket"}, {Value: "grpc", Label: "gRPC"}, {Value: "httpupgrade", Label: "HTTPUpgrade"}}},
					{Key: "sni", Label: "TLS SNI Domain", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. edge.example.com"},
					{Key: "shared_cert_host", Label: "Reuse Cert Center Host", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. example.com"},
					{Key: "custom_uuid", Label: "Custom UUID (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"},
					{Key: "path", Label: "Path / gRPC ServiceName", Type: "text", Group: "transport", Tier: "basic", Placeholder: "/ws-sb", VisibleWhen: map[string][]string{"network": {"ws", "grpc", "httpupgrade"}}},
					{Key: "host", Label: "Host Header", Type: "text", Group: "transport", Tier: "advanced", Placeholder: "Defaults to SNI", VisibleWhen: map[string][]string{"network": {"ws", "httpupgrade"}}},
					{Key: "alpn", Label: "TLS ALPN", Type: "text", Group: "security", Tier: "advanced", Default: "h2,http/1.1"},
					{Key: "multiplex", Label: "Enable Sing-box Multiplex", Type: "bool", Group: "tuning", Tier: "advanced", Default: "false"},
					{Key: "sniff", Label: "Enable Protocol Sniffing", Type: "bool", Group: "tuning", Tier: "advanced", Default: "true"},
					{Key: "block_cn", Label: "Block private egress routes", Type: "bool", Group: "routing", Tier: "advanced", Default: "true"},
				},
			},
			{
				ID:           "vmess-tls",
				Name:         "VMess + TLS (WS / TCP / gRPC / HTTPUpgrade)",
				Protocol:     "vmess",
				Transport:    "tcp",
				DefaultPort:  443,
				Security:     "tls",
				Summary:      "Native Sing-box VMess TLS with CDN-ready WebSocket/HTTPUpgrade and 443 SNI coexistence.",
				SupportsSNI:  true,
				NeedsCert:    true,
				SupportsUUID: true,
				SupportsPath: true,
				Networks:     []string{"ws", "tcp", "grpc", "httpupgrade"},
				Fields: []model.ProxyFieldSpec{
					{Key: "network", Label: "Transport Network", Type: "select", Group: "transport", Tier: "basic", Default: "ws", Options: []model.ProxyFieldOption{{Value: "ws", Label: "WebSocket"}, {Value: "httpupgrade", Label: "HTTPUpgrade"}, {Value: "grpc", Label: "gRPC"}, {Value: "tcp", Label: "TCP"}}},
					{Key: "sni", Label: "TLS SNI Domain", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. cdn.example.com"},
					{Key: "shared_cert_host", Label: "Reuse Cert Center Host", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. example.com"},
					{Key: "custom_uuid", Label: "Custom UUID (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"},
					{Key: "path", Label: "Path / gRPC ServiceName", Type: "text", Group: "transport", Tier: "basic", Placeholder: "/vmess-sb", VisibleWhen: map[string][]string{"network": {"ws", "grpc", "httpupgrade"}}},
					{Key: "host", Label: "Host Header", Type: "text", Group: "transport", Tier: "advanced", Placeholder: "Defaults to SNI"},
					{Key: "alpn", Label: "TLS ALPN", Type: "text", Group: "security", Tier: "advanced", Default: "http/1.1"},
					{Key: "multiplex", Label: "Enable Sing-box Multiplex", Type: "bool", Group: "tuning", Tier: "advanced", Default: "false"},
					{Key: "sniff", Label: "Enable Protocol Sniffing", Type: "bool", Group: "tuning", Tier: "advanced", Default: "true"},
					{Key: "block_cn", Label: "Block private egress routes", Type: "bool", Group: "routing", Tier: "advanced", Default: "true"},
				},
			},
			{
				ID:               "hysteria2",
				Name:             "Hysteria 2 (QUIC / Brutal / Hopping)",
				Protocol:         "hysteria2",
				Transport:        "udp",
				DefaultPort:      443,
				Security:         "tls",
				Summary:          "Built-in Sing-box Hysteria 2 server with bandwidth cap, masquerade URL, Salamander obfs, and Kernel NAT hopping.",
				SupportsSNI:      true,
				NeedsCert:        true,
				SupportsPassword: true,
				SupportsObfs:     true,
				SupportsHopping:  true,
				Fields: []model.ProxyFieldSpec{
					{Key: "sni", Label: "TLS SNI Domain", Type: "text", Group: "security", Tier: "basic", Placeholder: "Defaults to domain or www.bing.com"},
					{Key: "shared_cert_host", Label: "Reuse Cert Center Host", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. example.com"},
					{Key: "custom_password", Label: "Auth Password (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "Auto-generated if blank"},
					{Key: "enable_obfs", Label: "Enable Salamander Obfuscation", Type: "bool", Group: "security", Tier: "basic", Default: "false"},
					{Key: "obfs_password", Label: "Salamander Password (blank = auto)", Type: "secret", Group: "security", Tier: "basic", Placeholder: "Auto-generated if blank", VisibleWhen: map[string][]string{"enable_obfs": {"true"}}},
					{Key: "enable_hopping", Label: "Enable Kernel NAT UDP Port Hopping", Type: "bool", Group: "transport", Tier: "basic", Default: "false"},
					{Key: "hop_start_port", Label: "Hop Start Port", Type: "number", Group: "transport", Tier: "basic", Default: "20000", Min: 1024, Max: 65535, VisibleWhen: map[string][]string{"enable_hopping": {"true"}}},
					{Key: "hop_end_port", Label: "Hop End Port", Type: "number", Group: "transport", Tier: "basic", Default: "50000", Min: 1024, Max: 65535, VisibleWhen: map[string][]string{"enable_hopping": {"true"}}},
					{Key: "up_mbps", Label: "Max Upload Bandwidth (Mbps, 0 = auto)", Type: "number", Group: "tuning", Tier: "advanced", Default: "0", Min: 0, Max: 10000},
					{Key: "down_mbps", Label: "Max Download Bandwidth (Mbps, 0 = auto)", Type: "number", Group: "tuning", Tier: "advanced", Default: "0", Min: 0, Max: 10000},
					{Key: "ignore_client_bandwidth", Label: "Ignore Client Bandwidth (use BBR)", Type: "bool", Group: "tuning", Tier: "advanced", Default: "false"},
					{Key: "masquerade_url", Label: "Masquerade Proxy URL (optional)", Type: "text", Group: "security", Tier: "advanced", Placeholder: "https://www.bing.com"},
					{Key: "block_cn", Label: "Block private egress routes", Type: "bool", Group: "routing", Tier: "advanced", Default: "true"},
				},
			},
			{
				ID:               "tuic",
				Name:             "TUIC v5 (0-RTT QUIC)",
				Protocol:         "tuic",
				Transport:        "udp",
				DefaultPort:      8443,
				Security:         "tls",
				Summary:          "Built-in Sing-box TUIC v5 with selectable congestion control (BBR/Cubic/NewReno) and optional 0-RTT handshake.",
				SupportsSNI:      true,
				NeedsCert:        true,
				SupportsUUID:     true,
				SupportsPassword: true,
				Fields: []model.ProxyFieldSpec{
					{Key: "sni", Label: "TLS SNI Domain", Type: "text", Group: "security", Tier: "basic", Placeholder: "Defaults to domain or www.bing.com"},
					{Key: "shared_cert_host", Label: "Reuse Cert Center Host", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. example.com"},
					{Key: "custom_uuid", Label: "Custom UUID (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"},
					{Key: "custom_password", Label: "Auth Password (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "Auto-generated if blank"},
					{Key: "congestion_control", Label: "Congestion Control", Type: "select", Group: "tuning", Tier: "advanced", Default: "bbr", Options: optsFromStrings("bbr", "cubic", "new_reno")},
					{Key: "zero_rtt_handshake", Label: "Enable 0-RTT QUIC Handshake", Type: "bool", Group: "tuning", Tier: "advanced", Default: "false"},
					{Key: "auth_timeout", Label: "Auth Timeout", Type: "text", Group: "tuning", Tier: "advanced", Default: "3s", Placeholder: "3s"},
					{Key: "heartbeat", Label: "Heartbeat Interval", Type: "text", Group: "tuning", Tier: "advanced", Default: "10s", Placeholder: "10s"},
					{Key: "alpn", Label: "TLS ALPN", Type: "text", Group: "security", Tier: "advanced", Default: "h3"},
					{Key: "block_cn", Label: "Block private egress routes", Type: "bool", Group: "routing", Tier: "advanced", Default: "true"},
				},
			},
			{
				ID:               "anytls",
				Name:             "AnyTLS (Modern Padded TLS · 1.12+)",
				Protocol:         "anytls",
				Transport:        "tcp",
				DefaultPort:      443,
				Security:         "tls",
				Summary:          "Sing-box 1.12+ AnyTLS protocol mitigating TLS-in-TLS length fingerprinting with configurable padding schemes.",
				SupportsSNI:      true,
				NeedsCert:        true,
				SupportsPassword: true,
				Fields: []model.ProxyFieldSpec{
					{Key: "sni", Label: "TLS SNI Domain", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. edge.example.com"},
					{Key: "shared_cert_host", Label: "Reuse Cert Center Host", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. example.com"},
					{Key: "custom_password", Label: "AnyTLS Password (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "Auto-generated if blank"},
					{Key: "alpn", Label: "TLS ALPN", Type: "text", Group: "security", Tier: "advanced", Default: "h2,http/1.1"},
					{Key: "padding_scheme", Label: "Padding Profile", Type: "select", Group: "security", Tier: "advanced", Default: "default", Options: []model.ProxyFieldOption{{Value: "default", Label: "Default (recommended)"}, {Value: "minimal", Label: "Minimal overhead"}, {Value: "strict", Label: "Strict anti-fingerprinting"}}},
					{Key: "block_cn", Label: "Block private egress routes", Type: "bool", Group: "routing", Tier: "advanced", Default: "true"},
				},
			},
			{
				ID:               "trojan-tls",
				Name:             "Trojan + TLS (TCP / WS / gRPC)",
				Protocol:         "trojan",
				Transport:        "tcp",
				DefaultPort:      443,
				Security:         "tls",
				Summary:          "Native Sing-box Trojan TLS supporting TCP, WebSocket, and gRPC with port 443 SNI coexistence.",
				SupportsSNI:      true,
				NeedsCert:        true,
				SupportsPassword: true,
				SupportsPath:     true,
				Networks:         []string{"tcp", "ws", "grpc"},
				Fields: []model.ProxyFieldSpec{
					{Key: "network", Label: "Transport Network", Type: "select", Group: "transport", Tier: "basic", Default: "tcp", Options: []model.ProxyFieldOption{{Value: "tcp", Label: "TCP"}, {Value: "ws", Label: "WebSocket"}, {Value: "grpc", Label: "gRPC"}}},
					{Key: "sni", Label: "TLS SNI Domain", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. edge.example.com"},
					{Key: "shared_cert_host", Label: "Reuse Cert Center Host", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. example.com"},
					{Key: "custom_password", Label: "Trojan Password (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "Auto-generated if blank"},
					{Key: "path", Label: "WS Path / gRPC ServiceName", Type: "text", Group: "transport", Tier: "basic", Placeholder: "/tj-sb", VisibleWhen: map[string][]string{"network": {"ws", "grpc"}}},
					{Key: "host", Label: "Host Header", Type: "text", Group: "transport", Tier: "advanced", Placeholder: "Defaults to SNI", VisibleWhen: map[string][]string{"network": {"ws"}}},
					{Key: "alpn", Label: "TLS ALPN", Type: "text", Group: "security", Tier: "advanced", Default: "h2,http/1.1"},
					{Key: "multiplex", Label: "Enable Sing-box Multiplex", Type: "bool", Group: "tuning", Tier: "advanced", Default: "false"},
					{Key: "block_cn", Label: "Block private egress routes", Type: "bool", Group: "routing", Tier: "advanced", Default: "true"},
				},
			},
			{
				ID:               "shadowsocks-2022",
				Name:             "Shadowsocks 2022",
				Protocol:         "shadowsocks",
				Transport:        "tcp+udp",
				DefaultPort:      8388,
				Security:         "none",
				Summary:          "Built-in Sing-box SS-2022 with compliant base64 key generation and optional sing-mux.",
				SupportsPassword: true,
				SupportsMethod:   true,
				Methods:          []string{"2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305"},
				Fields: []model.ProxyFieldSpec{
					{Key: "method", Label: "SS-2022 Cipher Method", Type: "select", Group: "auth", Tier: "basic", Default: "2022-blake3-aes-128-gcm", Options: ssMethodOptions(false)},
					{Key: "custom_password", Label: "Base64 Key (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "Auto-generated if blank"},
					{Key: "multiplex", Label: "Enable Sing-box Multiplex", Type: "bool", Group: "tuning", Tier: "advanced", Default: "false"},
					{Key: "block_cn", Label: "Block private egress routes", Type: "bool", Group: "routing", Tier: "advanced", Default: "true"},
				},
			},
		},
	}
}

func (singBoxAdapter) Validate(req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) error {
	if req.CustomUUID != "" && !config.IsValidUUID(strings.TrimSpace(req.CustomUUID)) {
		return fmt.Errorf("invalid custom_uuid %q: expected RFC 4122 UUID", req.CustomUUID)
	}
	return nil
}

func (singBoxAdapter) Preview(e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) (model.ProxyPreviewResult, error) {
	return e.previewSingBoxConfig(req, proto)
}

func (singBoxAdapter) Build(ctx context.Context, e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec, autoStart bool, res DeployResult) (DeployResult, error) {
	switch proto.ID {
	case "vless-reality":
		return e.buildSingBoxVlessReality(ctx, req, autoStart, res)
	case "vless-tls":
		return e.buildSingBoxVlessTLS(ctx, req, autoStart, res)
	case "vmess-tls":
		return e.buildSingBoxVMessTLS(ctx, req, autoStart, res)
	case "hysteria2":
		return e.buildSingBoxHysteria2(ctx, req, autoStart, res)
	case "tuic":
		return e.buildSingBoxTUIC(ctx, req, autoStart, res)
	case "anytls":
		return e.buildSingBoxAnyTLS(ctx, req, autoStart, res)
	case "trojan-tls":
		return e.buildSingBoxTrojanTLS(ctx, req, autoStart, res)
	case "shadowsocks-2022":
		return e.buildSingBoxShadowsocks(ctx, req, autoStart, res)
	default:
		return res, fmt.Errorf("unhandled sing-box protocol %q", proto.ID)
	}
}

type hysteria2Adapter struct{}

func (hysteria2Adapter) ID() string { return "hysteria2" }

func (hysteria2Adapter) Spec() model.ProxyKernelSpec {
	return model.ProxyKernelSpec{
		ID:            "hysteria2",
		Name:          "Hysteria 2 (Dedicated QUIC Core)",
		DefaultTag:    "v2",
		AvailableTags: []string{"v2", "latest", "v2.6.0"},
		Summary:       "Dedicated high-throughput UDP/QUIC proxy with Brutal congestion control, Salamander obfs, HTTP/3 masquerade, and Kernel NAT port hopping.",
		Edition:       config.EditionStandard,
		Primary:       true,
		Protocols: []model.ProxyProtocolSpec{
			{
				ID:               "hysteria2",
				Name:             "Hysteria 2 (UDP 443 / Optional Port Hopping)",
				Protocol:         "hysteria2",
				Transport:        "udp",
				DefaultPort:      443,
				Security:         "tls",
				Summary:          "Official Hysteria 2 core with bandwidth tuning, flexible masquerade (proxy/file/string), CN block ACL, and NAT hopping.",
				SupportsSNI:      true,
				NeedsCert:        true,
				SupportsPassword: true,
				SupportsObfs:     true,
				SupportsHopping:  true,
				Fields: []model.ProxyFieldSpec{
					{Key: "sni", Label: "TLS SNI Hostname", Type: "text", Group: "security", Tier: "basic", Placeholder: "Defaults to domain or www.bing.com"},
					{Key: "shared_cert_host", Label: "Reuse Cert Center Host", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. example.com"},
					{Key: "custom_password", Label: "Auth Password (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "Auto-generated if blank"},
					{Key: "enable_obfs", Label: "Enable Salamander Obfuscation (obfs)", Type: "bool", Group: "security", Tier: "basic", Default: "false"},
					{Key: "obfs_password", Label: "Salamander Password (blank = auto)", Type: "secret", Group: "security", Tier: "basic", Placeholder: "Auto-generated if blank", VisibleWhen: map[string][]string{"enable_obfs": {"true"}}},
					{Key: "enable_hopping", Label: "Enable Kernel NAT UDP Port Hopping", Type: "bool", Group: "transport", Tier: "basic", Default: "false"},
					{Key: "hop_start_port", Label: "Hop Start Port", Type: "number", Group: "transport", Tier: "basic", Default: "20000", Min: 1024, Max: 65535, VisibleWhen: map[string][]string{"enable_hopping": {"true"}}},
					{Key: "hop_end_port", Label: "Hop End Port", Type: "number", Group: "transport", Tier: "basic", Default: "50000", Min: 1024, Max: 65535, VisibleWhen: map[string][]string{"enable_hopping": {"true"}}},
					{Key: "up_mbps", Label: "Max Upload Bandwidth (Mbps, 0 = auto)", Type: "number", Group: "tuning", Tier: "advanced", Default: "0", Min: 0, Max: 10000},
					{Key: "down_mbps", Label: "Max Download Bandwidth (Mbps, 0 = auto)", Type: "number", Group: "tuning", Tier: "advanced", Default: "0", Min: 0, Max: 10000},
					{Key: "ignore_client_bandwidth", Label: "Ignore Client Bandwidth (force BBR)", Type: "bool", Group: "tuning", Tier: "advanced", Default: "false"},
					{Key: "masquerade_type", Label: "Masquerade Mode", Type: "select", Group: "security", Tier: "advanced", Default: "proxy", Options: []model.ProxyFieldOption{{Value: "proxy", Label: "Reverse Proxy (recommended)"}, {Value: "file", Label: "Static Webroot (/srv/webroot)"}, {Value: "string", Label: "Custom HTTP Status / Body"}}},
					{Key: "masquerade_url", Label: "Masquerade Upstream URL", Type: "text", Group: "security", Tier: "advanced", Default: "https://www.bing.com", Placeholder: "https://www.bing.com", VisibleWhen: map[string][]string{"masquerade_type": {"proxy"}}},
					{Key: "masquerade_rewrite_host", Label: "Rewrite Host Header on Proxy Masquerade", Type: "bool", Group: "security", Tier: "advanced", Default: "true", VisibleWhen: map[string][]string{"masquerade_type": {"proxy"}}},
					{Key: "masquerade_status_code", Label: "Masquerade HTTP Status Code", Type: "number", Group: "security", Tier: "advanced", Default: "404", Min: 200, Max: 599, VisibleWhen: map[string][]string{"masquerade_type": {"string"}}},
					{Key: "quic_max_idle_timeout", Label: "QUIC Max Idle Timeout", Type: "text", Group: "tuning", Tier: "advanced", Default: "30s", Placeholder: "30s"},
					{Key: "disable_path_mtu", Label: "Disable QUIC Path MTU Discovery", Type: "bool", Group: "tuning", Tier: "advanced", Default: "false"},
					{Key: "block_cn", Label: "Block CN & private egress (anti-return ACL)", Type: "bool", Group: "routing", Tier: "advanced", Default: "true"},
				},
			},
		},
	}
}

func (hysteria2Adapter) Validate(req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) error {
	return nil
}

func (hysteria2Adapter) Preview(e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) (model.ProxyPreviewResult, error) {
	return e.previewHysteria2Config(req)
}

func (hysteria2Adapter) Build(ctx context.Context, e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec, autoStart bool, res DeployResult) (DeployResult, error) {
	return e.buildHysteria2Dedicated(ctx, req, autoStart, res)
}

type wireGuardAdapter struct{}

func (wireGuardAdapter) ID() string { return "wireguard" }

func (wireGuardAdapter) Spec() model.ProxyKernelSpec {
	return model.ProxyKernelSpec{
		ID:            "wireguard",
		Name:          "WireGuard (Native L3 VPN Core)",
		DefaultTag:    "latest",
		AvailableTags: []string{"latest"},
		Summary:       "Native L3 VPN tunnel with multi-peer auto-provisioning, subnet/DNS/MTU tuning, and QR code output.",
		Edition:       config.EditionStandard,
		Primary:       true,
		Protocols: []model.ProxyProtocolSpec{
			{
				ID:            "wireguard",
				Name:          "WireGuard VPN (UDP 51820)",
				Protocol:      "wireguard",
				Transport:     "udp",
				DefaultPort:   51820,
				Security:      "wireguard",
				Summary:       "Ready-to-use native WireGuard with automatic peer keys, client configs, and customizable subnet/AllowedIPs.",
				SupportsPeers: true,
				Fields: []model.ProxyFieldSpec{
					{Key: "wireguard_peers", Label: "Auto-Generated Peers", Type: "number", Group: "auth", Tier: "basic", Default: "3", Min: 1, Max: 50},
					{Key: "internal_subnet", Label: "Internal VPN Subnet", Type: "text", Group: "transport", Tier: "advanced", Default: "10.13.13.0", Placeholder: "10.13.13.0"},
					{Key: "peer_dns", Label: "Peer DNS Servers", Type: "text", Group: "routing", Tier: "advanced", Default: "auto", Placeholder: "auto or 1.1.1.1, 8.8.8.8"},
					{Key: "allowed_ips", Label: "Peer AllowedIPs (Full or Split Tunnel)", Type: "text", Group: "routing", Tier: "advanced", Default: "0.0.0.0/0, ::/0", Placeholder: "0.0.0.0/0, ::/0"},
					{Key: "mtu", Label: "Interface MTU (0 = auto)", Type: "number", Group: "tuning", Tier: "advanced", Default: "0", Min: 0, Max: 1500, Placeholder: "1420 or 1280"},
					{Key: "persistent_keepalive", Label: "Persistent Keepalive (seconds)", Type: "number", Group: "tuning", Tier: "advanced", Default: "25", Min: 0, Max: 300},
					{Key: "tz", Label: "Container Timezone", Type: "text", Group: "tuning", Tier: "advanced", Default: "Etc/UTC", Placeholder: "Etc/UTC"},
				},
			},
		},
	}
}

func (wireGuardAdapter) Validate(req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) error {
	return nil
}

func (wireGuardAdapter) Preview(e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) (model.ProxyPreviewResult, error) {
	return e.previewWireGuardConfig(req)
}

func (wireGuardAdapter) Build(ctx context.Context, e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec, autoStart bool, res DeployResult) (DeployResult, error) {
	return e.buildWireGuardCustom(ctx, req, autoStart, res)
}

type naiveProxyAdapter struct{}

func (naiveProxyAdapter) ID() string { return "naiveproxy" }

func (naiveProxyAdapter) Spec() model.ProxyKernelSpec {
	return model.ProxyKernelSpec{
		ID:            "naiveproxy",
		Name:          "NaiveProxy (Caddy ForwardProxy Core)",
		DefaultTag:    "latest",
		AvailableTags: []string{"latest"},
		Summary:       "Chromium-stack HTTP/2 & HTTP/3 forward proxy built on Caddy with probe resistance, padding, camouflage website, and 443 SNI coexistence.",
		Edition:       config.EditionStandard,
		Primary:       true,
		Protocols: []model.ProxyProtocolSpec{
			{
				ID:               "naive-https",
				Name:             "NaiveProxy (HTTP/2 + HTTP/3 TLS)",
				Protocol:         "naive",
				Transport:        "tcp",
				DefaultPort:      443,
				Security:         "tls",
				Summary:          "Caddy forward_proxy with Chrome-aligned TLS, probe_resistance, hide_ip/hide_via, static or reverse-proxy camouflage, and naive+https:// export.",
				SupportsSNI:      true,
				NeedsCert:        true,
				SupportsPassword: true,
				Fields: []model.ProxyFieldSpec{
					{Key: "sni", Label: "TLS Domain / SNI Hostname", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. edge.example.com (domain strongly recommended)"},
					{Key: "shared_cert_host", Label: "Reuse Cert Center Host (blank = auto)", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. example.com"},
					{Key: "username", Label: "Proxy Username (blank = auto)", Type: "text", Group: "auth", Tier: "basic", Placeholder: "Auto-generated if blank"},
					{Key: "custom_password", Label: "Proxy Password (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "Auto-generated if blank"},
					{Key: "transport_mode", Label: "Client Link Scheme", Type: "select", Group: "transport", Tier: "basic", Default: "https", Options: []model.ProxyFieldOption{{Value: "https", Label: "naive+https (HTTP/2 TLS, recommended)"}, {Value: "quic", Label: "naive+quic (HTTP/3 QUIC)"}}},
					{Key: "camouflage_mode", Label: "Camouflage Site Mode", Type: "select", Group: "security", Tier: "advanced", Default: "file_server", Options: []model.ProxyFieldOption{{Value: "file_server", Label: "Local Static Webroot (/srv/webroot)"}, {Value: "reverse_proxy", Label: "Reverse Proxy Upstream Website"}}},
					{Key: "camouflage_site", Label: "Camouflage Upstream URL", Type: "text", Group: "security", Tier: "advanced", Default: "https://www.bing.com", Placeholder: "https://www.bing.com", VisibleWhen: map[string][]string{"camouflage_mode": {"reverse_proxy"}}},
					{Key: "probe_resistance", Label: "Probe Resistance Secret Host", Type: "text", Group: "security", Tier: "advanced", Placeholder: "Auto-generated *.invalid host if blank"},
					{Key: "hide_ip", Label: "Hide Client IP (hide_ip)", Type: "bool", Group: "security", Tier: "advanced", Default: "true"},
					{Key: "hide_via", Label: "Hide Proxy Via Header (hide_via)", Type: "bool", Group: "security", Tier: "advanced", Default: "true"},
					{Key: "padding", Label: "Enable Padding in Client URI", Type: "bool", Group: "tuning", Tier: "advanced", Default: "true"},
					{Key: "enable_h3", Label: "Enable HTTP/3 (QUIC / UDP alongside TCP)", Type: "bool", Group: "transport", Tier: "advanced", Default: "true"},
					{Key: "tls_mode", Label: "TLS Certificate Source", Type: "select", Group: "security", Tier: "advanced", Default: "shared_cert", Options: []model.ProxyFieldOption{{Value: "shared_cert", Label: "Shared Cert Center / Auto ACME"}, {Value: "self_signed", Label: "Fallback Self-Signed (Lab Only)"}, {Value: "custom", Label: "Uploaded Custom Certificate"}}},
					{Key: "client_listen", Label: "Client Local SOCKS5 Listen", Type: "text", Group: "tuning", Tier: "advanced", Default: "socks://127.0.0.1:1080", Placeholder: "socks://127.0.0.1:1080"},
				},
			},
		},
	}
}

func (naiveProxyAdapter) Validate(req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) error {
	return nil
}

func (naiveProxyAdapter) Preview(e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) (model.ProxyPreviewResult, error) {
	return e.previewNaiveProxyConfig(req)
}

func (naiveProxyAdapter) Build(ctx context.Context, e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec, autoStart bool, res DeployResult) (DeployResult, error) {
	return e.buildNaiveProxy(ctx, req, autoStart, res)
}

type tuicAdapter struct{}

func (tuicAdapter) ID() string { return "tuic" }

func (tuicAdapter) Spec() model.ProxyKernelSpec {
	return model.ProxyKernelSpec{
		ID:            "tuic",
		Name:          "TUIC v5 (Dedicated Standalone Core · Proxy Full)",
		DefaultTag:    "latest",
		AvailableTags: []string{"latest"},
		Summary:       "Standalone TUIC v5 server unlocked via Proxy Full Edition (TUIC v5 is also built directly into Sing-box Standard).",
		Edition:       config.EditionFull,
		Primary:       false,
		Protocols: []model.ProxyProtocolSpec{
			{
				ID:               "tuic",
				Name:             "TUIC v5 (UDP QUIC)",
				Protocol:         "tuic",
				Transport:        "udp",
				DefaultPort:      8443,
				Security:         "tls",
				Summary:          "Auto-generates UUID/password and TLS certificate, exporting tuic:// share links.",
				SupportsSNI:      true,
				NeedsCert:        true,
				SupportsUUID:     true,
				SupportsPassword: true,
				Fields: []model.ProxyFieldSpec{
					{Key: "sni", Label: "TLS SNI Domain", Type: "text", Group: "security", Tier: "basic", Placeholder: "Defaults to domain or www.bing.com"},
					{Key: "shared_cert_host", Label: "Reuse Cert Center Host", Type: "text", Group: "security", Tier: "basic", Placeholder: "e.g. example.com"},
					{Key: "custom_uuid", Label: "Custom UUID (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"},
					{Key: "custom_password", Label: "Auth Password (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "Auto-generated if blank"},
					{Key: "congestion_control", Label: "Congestion Control", Type: "select", Group: "tuning", Tier: "advanced", Default: "bbr", Options: optsFromStrings("bbr", "cubic", "new_reno")},
					{Key: "zero_rtt_handshake", Label: "Enable 0-RTT Handshake", Type: "bool", Group: "tuning", Tier: "advanced", Default: "false"},
					{Key: "alpn", Label: "TLS ALPN", Type: "text", Group: "security", Tier: "advanced", Default: "h3"},
				},
			},
		},
	}
}

func (tuicAdapter) Validate(req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) error {
	if req.Port < 0 || req.Port > 65535 {
		return fmt.Errorf("invalid port %d", req.Port)
	}
	if u := paramStr(req, "custom_uuid", req.CustomUUID); u != "" && !config.IsValidUUID(u) {
		return fmt.Errorf("invalid custom_uuid %q: expected RFC 4122 UUID", u)
	}
	return nil
}

func (tuicAdapter) Preview(e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) (model.ProxyPreviewResult, error) {
	return e.previewTUICConfig(req)
}

func (tuicAdapter) Build(ctx context.Context, e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec, autoStart bool, res DeployResult) (DeployResult, error) {
	return e.buildTUICStandalone(ctx, req, autoStart, res)
}

type shadowsocksRustAdapter struct{}

func (shadowsocksRustAdapter) ID() string { return "shadowsocks-rust" }

func (shadowsocksRustAdapter) Spec() model.ProxyKernelSpec {
	return model.ProxyKernelSpec{
		ID:            "shadowsocks-rust",
		Name:          "Shadowsocks-Rust (Standalone Core · Proxy Full)",
		DefaultTag:    "latest",
		AvailableTags: []string{"latest"},
		Summary:       "Standalone Rust Shadowsocks server unlocked via Proxy Full Edition (SS-2022 is already built into Xray & Sing-box Standard).",
		Edition:       config.EditionFull,
		Primary:       false,
		Protocols: []model.ProxyProtocolSpec{
			{
				ID:               "shadowsocks-2022",
				Name:             "Shadowsocks-Rust (SS-2022 / AEAD)",
				Protocol:         "shadowsocks",
				Transport:        "tcp+udp",
				DefaultPort:      8388,
				Security:         "none",
				Summary:          "Auto-generates compliant keys with TCP+UDP forwarding enabled.",
				SupportsPassword: true,
				SupportsMethod:   true,
				Methods:          []string{"2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305", "aes-256-gcm", "chacha20-ietf-poly1305"},
				Fields: []model.ProxyFieldSpec{
					{Key: "method", Label: "Cipher Method", Type: "select", Group: "auth", Tier: "basic", Default: "2022-blake3-aes-128-gcm", Options: ssMethodOptions(true)},
					{Key: "custom_password", Label: "Password / Base64 PSK (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "Auto-generated if blank"},
					{Key: "ss_mode", Label: "Relay Mode", Type: "select", Group: "transport", Tier: "advanced", Default: "tcp_and_udp", Options: optsFromStrings("tcp_and_udp", "tcp_only", "udp_only")},
					{Key: "timeout", Label: "Idle Timeout (seconds)", Type: "number", Group: "tuning", Tier: "advanced", Default: "300", Min: 30, Max: 3600},
				},
			},
		},
	}
}

func (shadowsocksRustAdapter) Validate(req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) error {
	return nil
}

func (shadowsocksRustAdapter) Preview(e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) (model.ProxyPreviewResult, error) {
	return e.previewShadowsocksRustConfig(req)
}

func (shadowsocksRustAdapter) Build(ctx context.Context, e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec, autoStart bool, res DeployResult) (DeployResult, error) {
	return e.buildShadowsocksRust(ctx, req, autoStart, res)
}

type SchemaOutOfBoundsError struct {
	Kernel   string
	Protocol string
	Field    string
	Detail   string
}

func (e *SchemaOutOfBoundsError) Error() string {
	if strings.TrimSpace(e.Detail) != "" {
		return e.Detail
	}
	return fmt.Sprintf("out-of-bounds proxy field %q for %s/%s", e.Field, e.Kernel, e.Protocol)
}

func DefaultProxyCatalog() []model.ProxyKernelSpec {
	ads := builtinProxyAdapters()
	out := make([]model.ProxyKernelSpec, 0, len(ads))
	for _, ad := range ads {
		out = append(out, ad.Spec())
	}
	return out
}

func ValidateProxyParamsStrict(kernelID, protocolID string, params map[string]any) error {
	kID := strings.ToLower(strings.TrimSpace(kernelID))
	pID := strings.ToLower(strings.TrimSpace(protocolID))
	var matchedKernel *model.ProxyKernelSpec
	for _, sp := range DefaultProxyCatalog() {
		if strings.EqualFold(sp.ID, kID) {
			cp := sp
			matchedKernel = &cp
			break
		}
	}
	if matchedKernel == nil {
		return &SchemaOutOfBoundsError{Kernel: kernelID, Protocol: protocolID, Detail: fmt.Sprintf("unknown proxy kernel %q outside Umbramux schema", kernelID)}
	}
	var matchedProto *model.ProxyProtocolSpec
	if pID == "" && len(matchedKernel.Protocols) > 0 {
		cp := matchedKernel.Protocols[0]
		matchedProto = &cp
	} else {
		for _, pr := range matchedKernel.Protocols {
			if strings.EqualFold(pr.ID, pID) || strings.EqualFold(pr.Protocol, pID) {
				cp := pr
				matchedProto = &cp
				break
			}
		}
	}
	if matchedProto == nil {
		return &SchemaOutOfBoundsError{Kernel: matchedKernel.ID, Protocol: protocolID, Detail: fmt.Sprintf("unsupported protocol %q for kernel %q", protocolID, matchedKernel.ID)}
	}
	if len(params) == 0 {
		return nil
	}
	allowed := map[string]model.ProxyFieldSpec{}
	for _, f := range matchedProto.Fields {
		allowed[f.Key] = f
	}
	builtinMeta := map[string]bool{
		"sni": true, "network": true, "path": true, "fingerprint": true,
		"custom_uuid": true, "custom_password": true, "username": true,
		"probe_resistance": true, "obfs_password": true, "short_id": true,
		"shared_cert_host": true, "camouflage_site": true, "block_cn": true,
		"insecure": true, "congestion_control": true, "xhttp_mode": true,
	}
	for k, rawVal := range params {
		f, inSchema := allowed[k]
		if !inSchema {
			if builtinMeta[k] {
				continue
			}
			return &SchemaOutOfBoundsError{
				Kernel:   matchedKernel.ID,
				Protocol: matchedProto.ID,
				Field:    k,
				Detail:   fmt.Sprintf("unknown out-of-schema proxy parameter %q for %s/%s", k, matchedKernel.ID, matchedProto.ID),
			}
		}
		if f.Type == "select" && len(f.Options) > 0 && rawVal != nil {
			sv := strings.TrimSpace(fmt.Sprintf("%v", rawVal))
			if sv != "" {
				okOpt := false
				for _, o := range f.Options {
					if strings.EqualFold(o.Value, sv) {
						okOpt = true
						break
					}
				}
				if !okOpt {
					return &SchemaOutOfBoundsError{
						Kernel:   matchedKernel.ID,
						Protocol: matchedProto.ID,
						Field:    k,
						Detail:   fmt.Sprintf("parameter %q value %q is outside allowed schema options", k, sv),
					}
				}
			}
		}
		if f.Type == "number" && rawVal != nil {
			var numVal float64
			hasNum := false
			switch v := rawVal.(type) {
			case int:
				numVal, hasNum = float64(v), true
			case int64:
				numVal, hasNum = float64(v), true
			case float64:
				numVal, hasNum = v, true
			case string:
				if strings.TrimSpace(v) != "" {
					if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
						numVal, hasNum = n, true
					}
				}
			}
			if hasNum {
				if f.Min > 0 && numVal != 0 && int(numVal) < f.Min {
					return &SchemaOutOfBoundsError{Kernel: matchedKernel.ID, Protocol: matchedProto.ID, Field: k, Detail: fmt.Sprintf("parameter %q value %v is below minimum %d", k, numVal, f.Min)}
				}
				if f.Max > 0 && int(numVal) > f.Max {
					return &SchemaOutOfBoundsError{Kernel: matchedKernel.ID, Protocol: matchedProto.ID, Field: k, Detail: fmt.Sprintf("parameter %q value %v exceeds maximum %d", k, numVal, f.Max)}
				}
			}
		}
	}
	return nil
}

func formatPreviewJSON(v any) string {
	raw, _ := json.MarshalIndent(v, "", "  ")
	return string(raw) + "\n"
}

func safePreviewShareURI(n model.ProxyNode) string {
	uri, err := exporter.ShareLink(n)
	if err != nil {
		return ""
	}
	return uri
}
