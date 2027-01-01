package exporter

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/model"
)

func ShareLink(n model.ProxyNode) (string, error) {
	tag := url.QueryEscape(n.Tag)
	switch strings.ToLower(n.Protocol) {
	case "vless":
		q := url.Values{}
		enc := "none"
		if n.Extra != nil && strings.TrimSpace(n.Extra["encryption"]) != "" {
			enc = strings.TrimSpace(n.Extra["encryption"])
		}
		q.Set("encryption", enc)
		if n.Network != "" {
			q.Set("type", n.Network)
		}
		if n.Security != "" {
			q.Set("security", n.Security)
		}
		if n.Flow != "" {
			q.Set("flow", n.Flow)
		}
		if n.SNI != "" {
			q.Set("sni", n.SNI)
		}
		if n.PublicKey != "" {
			q.Set("pbk", n.PublicKey)
		}
		if n.ShortID != "" {
			q.Set("sid", n.ShortID)
		}
		if n.Fingerprint != "" {
			q.Set("fp", n.Fingerprint)
		}
		if n.Path != "" {
			q.Set("path", n.Path)
		}
		if n.Host != "" {
			q.Set("host", n.Host)
		}
		if n.ServiceName != "" {
			q.Set("serviceName", n.ServiceName)
		}
		if n.Extra != nil && strings.TrimSpace(n.Extra["xhttp_mode"]) != "" {
			q.Set("mode", strings.TrimSpace(n.Extra["xhttp_mode"]))
		}
		if n.Extra != nil && strings.TrimSpace(n.Extra["spider_x"]) != "" {
			q.Set("spx", strings.TrimSpace(n.Extra["spider_x"]))
		}
		if len(n.ALPN) > 0 {
			q.Set("alpn", strings.Join(n.ALPN, ","))
		}
		if n.Extra != nil && n.Extra["insecure"] == "1" {
			q.Set("allowInsecure", "1")
		}
		return fmt.Sprintf("vless://%s@%s:%d?%s#%s", n.UUID, formatHost(n.Address), n.Port, q.Encode(), tag), nil

	case "vmess":
		netType := n.Network
		if netType == "" {
			netType = "tcp"
		}
		tlsVal := ""
		if n.Security == "tls" {
			tlsVal = "tls"
		}
		payload := map[string]any{
			"v":    "2",
			"ps":   n.Tag,
			"add":  n.Address,
			"port": fmt.Sprintf("%d", n.Port),
			"id":   n.UUID,
			"aid":  fmt.Sprintf("%d", n.AlterID),
			"scy":  "auto",
			"net":  netType,
			"type": "none",
			"host": n.Host,
			"path": n.Path,
			"tls":  tlsVal,
			"sni":  n.SNI,
		}
		raw, _ := json.Marshal(payload)
		return "vmess://" + base64.StdEncoding.EncodeToString(raw), nil

	case "hysteria2", "hy2":
		q := url.Values{}
		if n.SNI != "" {
			q.Set("sni", n.SNI)
		}
		if n.Extra != nil && n.Extra["obfs"] != "" {
			q.Set("obfs", n.Extra["obfs"])
			if pw := n.Extra["obfs-password"]; pw != "" {
				q.Set("obfs-password", pw)
			}
		}
		if n.Extra != nil && n.Extra["insecure"] == "1" {
			q.Set("insecure", "1")
		}
		if n.Extra != nil && n.Extra["mport"] != "" {
			q.Set("mport", n.Extra["mport"])
		}
		qs := ""
		if encoded := q.Encode(); encoded != "" {
			qs = "/?" + encoded
		}
		return fmt.Sprintf("hy2://%s@%s:%d%s#%s", escapeHy2UserInfo(n.Password), formatHost(n.Address), n.Port, qs, tag), nil

	case "trojan":
		q := url.Values{}
		if n.Security != "" {
			q.Set("security", n.Security)
		}
		if n.SNI != "" {
			q.Set("sni", n.SNI)
		}
		if n.Network != "" {
			q.Set("type", n.Network)
		}
		if n.Path != "" {
			q.Set("path", n.Path)
		}
		if len(n.ALPN) > 0 {
			q.Set("alpn", strings.Join(n.ALPN, ","))
		}
		if n.Extra != nil && n.Extra["insecure"] == "1" {
			q.Set("allowInsecure", "1")
		}
		return fmt.Sprintf("trojan://%s@%s:%d?%s#%s", escapeUserInfoComponent(n.Password), formatHost(n.Address), n.Port, q.Encode(), tag), nil

	case "shadowsocks", "ss":
		method := n.Method
		if method == "" {
			method = "2022-blake3-aes-128-gcm"
		}
		userInfo := base64.RawURLEncoding.EncodeToString([]byte(method + ":" + n.Password))
		return fmt.Sprintf("ss://%s@%s:%d#%s", userInfo, formatHost(n.Address), n.Port, tag), nil

	case "tuic":
		q := url.Values{}
		cc := "bbr"
		if n.Extra != nil && strings.TrimSpace(n.Extra["congestion_control"]) != "" {
			cc = strings.TrimSpace(n.Extra["congestion_control"])
		}
		q.Set("congestion_control", cc)
		if len(n.ALPN) > 0 {
			q.Set("alpn", strings.Join(n.ALPN, ","))
		} else {
			q.Set("alpn", "h3")
		}
		if n.SNI != "" {
			q.Set("sni", n.SNI)
		}
		if n.Extra != nil && n.Extra["insecure"] == "1" {
			q.Set("allow_insecure", "1")
		}
		return fmt.Sprintf("tuic://%s:%s@%s:%d?%s#%s", n.UUID, escapeUserInfoComponent(n.Password), formatHost(n.Address), n.Port, q.Encode(), tag), nil

	case "naive", "naive+https", "naive+quic":
		scheme := "naive+https"
		if strings.EqualFold(n.Protocol, "naive+quic") || strings.EqualFold(n.Network, "quic") || strings.EqualFold(n.Network, "h3") {
			scheme = "naive+quic"
		}
		user := "user"
		if n.Extra != nil && strings.TrimSpace(n.Extra["username"]) != "" {
			user = strings.TrimSpace(n.Extra["username"])
		}
		q := url.Values{}
		if n.Extra == nil || n.Extra["padding"] != "0" {
			q.Set("padding", "1")
		}
		if n.SNI != "" && !strings.EqualFold(n.SNI, n.Address) {
			q.Set("sni", n.SNI)
		}
		if n.Extra != nil && n.Extra["insecure"] == "1" {
			q.Set("insecure", "1")
		}
		qs := ""
		if enc := q.Encode(); enc != "" {
			qs = "?" + enc
		}
		host := n.Address
		if n.SNI != "" && strings.Contains(n.SNI, ".") && !strings.Contains(n.SNI, ":") {
			if n.Address == "" {
				host = n.SNI
			}
		}
		return fmt.Sprintf("%s://%s:%s@%s:%d%s#%s", scheme, escapeUserInfoComponent(user), escapeUserInfoComponent(n.Password), formatHost(host), n.Port, qs, tag), nil

	case "anytls":
		q := url.Values{}
		if n.SNI != "" {
			q.Set("sni", n.SNI)
		}
		if len(n.ALPN) > 0 {
			q.Set("alpn", strings.Join(n.ALPN, ","))
		}
		if n.Extra != nil && n.Extra["insecure"] == "1" {
			q.Set("insecure", "1")
		}
		qs := ""
		if enc := q.Encode(); enc != "" {
			qs = "?" + enc
		}
		return fmt.Sprintf("anytls://%s@%s:%d%s#%s", escapeUserInfoComponent(n.Password), formatHost(n.Address), n.Port, qs, tag), nil

	default:
		return "", fmt.Errorf("unsupported protocol for share link: %q", n.Protocol)
	}
}

func RenderSubscription(format string, nodes []model.ProxyNode) (contentType string, body string, err error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", "v2rayn", "shadowrocket", "base64":
		var links []string
		for _, n := range nodes {
			if l, lErr := ShareLink(n); lErr == nil {
				links = append(links, l)
			}
		}
		encoded := base64.StdEncoding.EncodeToString([]byte(strings.Join(links, "\n")))
		return "text/plain; charset=utf-8", encoded, nil

	case "raw", "links":
		var links []string
		for _, n := range nodes {
			if l, lErr := ShareLink(n); lErr == nil {
				links = append(links, l)
			}
		}
		return "text/plain; charset=utf-8", strings.Join(links, "\n") + "\n", nil

	case "clash", "mihomo":
		return "text/yaml; charset=utf-8", renderClashYAML(nodes), nil

	case "sing-box", "singbox":
		return "application/json; charset=utf-8", renderSingBoxClientJSON(nodes), nil

	default:
		return "", "", fmt.Errorf("unknown subscription format %q (supported: v2rayn, shadowrocket, clash, mihomo, sing-box, raw)", format)
	}
}

func renderClashYAML(nodes []model.ProxyNode) string {
	var b strings.Builder
	b.WriteString("# Generated by Umbramux Subscription Exporter (Clash / Mihomo)\n")
	b.WriteString("mixed-port: 7890\nallow-lan: false\nmode: rule\nlog-level: info\n\nproxies:\n")
	var names []string
	for _, n := range nodes {
		switch strings.ToLower(n.Protocol) {
		case "vless":
			names = append(names, n.Tag)
			b.WriteString(fmt.Sprintf("  - name: %q\n    type: vless\n    server: %s\n    port: %d\n    uuid: %s\n    udp: true\n", n.Tag, n.Address, n.Port, n.UUID))
			if n.Flow != "" {
				b.WriteString(fmt.Sprintf("    flow: %s\n", n.Flow))
			}
			if n.Security == "tls" || n.Security == "reality" {
				b.WriteString("    tls: true\n")
				if n.SNI != "" {
					b.WriteString(fmt.Sprintf("    servername: %s\n", n.SNI))
				}
				fp := n.Fingerprint
				if fp == "" && n.Security == "reality" {
					fp = "chrome"
				}
				if fp != "" {
					b.WriteString(fmt.Sprintf("    client-fingerprint: %s\n", fp))
				}
				if n.Security == "tls" && n.Extra != nil && n.Extra["insecure"] == "1" {
					b.WriteString("    skip-cert-verify: true\n")
				}
				if n.Security == "reality" {
					b.WriteString(fmt.Sprintf("    reality-opts:\n      public-key: %s\n      short-id: %s\n", n.PublicKey, n.ShortID))
				}
			}
			writeClashTransport(&b, n)
		case "vmess":
			names = append(names, n.Tag)
			b.WriteString(fmt.Sprintf("  - name: %q\n    type: vmess\n    server: %s\n    port: %d\n    uuid: %s\n    alterId: %d\n    cipher: auto\n    udp: true\n", n.Tag, n.Address, n.Port, n.UUID, n.AlterID))
			if n.Security == "tls" {
				b.WriteString("    tls: true\n")
				if n.SNI != "" {
					b.WriteString(fmt.Sprintf("    servername: %s\n", n.SNI))
				}
				if n.Extra != nil && n.Extra["insecure"] == "1" {
					b.WriteString("    skip-cert-verify: true\n")
				}
			}
			writeClashTransport(&b, n)
		case "hysteria2", "hy2":
			names = append(names, n.Tag)
			b.WriteString(fmt.Sprintf("  - name: %q\n    type: hysteria2\n    server: %s\n    port: %d\n    password: %q\n", n.Tag, n.Address, n.Port, n.Password))
			if n.SNI != "" {
				b.WriteString(fmt.Sprintf("    sni: %s\n", n.SNI))
			}
			if n.Extra != nil && n.Extra["obfs"] != "" {
				b.WriteString(fmt.Sprintf("    obfs: %s\n", n.Extra["obfs"]))
				if pw := n.Extra["obfs-password"]; pw != "" {
					b.WriteString(fmt.Sprintf("    obfs-password: %q\n", pw))
				}
			}
			if n.Extra != nil && n.Extra["insecure"] == "1" {
				b.WriteString("    skip-cert-verify: true\n")
			}
			if n.Extra != nil && n.Extra["mport"] != "" {
				b.WriteString(fmt.Sprintf("    ports: %s\n", n.Extra["mport"]))
			}
		case "trojan":
			names = append(names, n.Tag)
			b.WriteString(fmt.Sprintf("  - name: %q\n    type: trojan\n    server: %s\n    port: %d\n    password: %q\n", n.Tag, n.Address, n.Port, n.Password))
			if n.SNI != "" {
				b.WriteString(fmt.Sprintf("    sni: %s\n", n.SNI))
			}
			if n.Extra != nil && n.Extra["insecure"] == "1" {
				b.WriteString("    skip-cert-verify: true\n")
			}
			writeClashTransport(&b, n)
		case "shadowsocks", "ss":
			names = append(names, n.Tag)
			method := n.Method
			if method == "" {
				method = "2022-blake3-aes-128-gcm"
			}
			b.WriteString(fmt.Sprintf("  - name: %q\n    type: ss\n    server: %s\n    port: %d\n    cipher: %s\n    password: %q\n", n.Tag, n.Address, n.Port, method, n.Password))
		case "tuic":
			names = append(names, n.Tag)
			cc := "bbr"
			if n.Extra != nil && strings.TrimSpace(n.Extra["congestion_control"]) != "" {
				cc = strings.TrimSpace(n.Extra["congestion_control"])
			}
			b.WriteString(fmt.Sprintf("  - name: %q\n    type: tuic\n    server: %s\n    port: %d\n    uuid: %s\n    password: %q\n    congestion-controller: %s\n    alpn: [h3]\n", n.Tag, n.Address, n.Port, n.UUID, n.Password, cc))
			if n.SNI != "" {
				b.WriteString(fmt.Sprintf("    sni: %s\n", n.SNI))
			}
			if n.Extra != nil && n.Extra["insecure"] == "1" {
				b.WriteString("    skip-cert-verify: true\n")
			}
		case "anytls":
			names = append(names, n.Tag)
			b.WriteString(fmt.Sprintf("  - name: %q\n    type: anytls\n    server: %s\n    port: %d\n    password: %q\n    udp: true\n", n.Tag, n.Address, n.Port, n.Password))
			if n.SNI != "" {
				b.WriteString(fmt.Sprintf("    sni: %s\n", n.SNI))
			}
			if n.Extra != nil && n.Extra["insecure"] == "1" {
				b.WriteString("    skip-cert-verify: true\n")
			}
		case "naive", "naive+https", "naive+quic":
			names = append(names, n.Tag)
			user := "user"
			if n.Extra != nil && strings.TrimSpace(n.Extra["username"]) != "" {
				user = strings.TrimSpace(n.Extra["username"])
			}
			b.WriteString(fmt.Sprintf("  - name: %q\n    type: http\n    server: %s\n    port: %d\n    username: %q\n    password: %q\n    tls: true\n", n.Tag, n.Address, n.Port, user, n.Password))
			if n.SNI != "" {
				b.WriteString(fmt.Sprintf("    sni: %s\n", n.SNI))
			}
			if n.Extra != nil && n.Extra["insecure"] == "1" {
				b.WriteString("    skip-cert-verify: true\n")
			}
		}
	}
	b.WriteString("\nproxy-groups:\n  - name: Umbramux\n    type: select\n    proxies:\n")
	for _, name := range names {
		b.WriteString(fmt.Sprintf("      - %q\n", name))
	}
	b.WriteString("      - DIRECT\n\nrules:\n  - MATCH,Umbramux\n")
	return b.String()
}

func renderSingBoxClientJSON(nodes []model.ProxyNode) string {
	var outbounds []map[string]any
	var tags []string
	for _, n := range nodes {
		ob := map[string]any{
			"tag":         n.Tag,
			"type":        strings.ToLower(n.Protocol),
			"server":      n.Address,
			"server_port": n.Port,
		}
		emitted := true
		switch strings.ToLower(n.Protocol) {
		case "vless":
			ob["uuid"] = n.UUID
			if n.Flow != "" {
				ob["flow"] = n.Flow
			}
			if n.Security == "reality" {
				fp := n.Fingerprint
				if fp == "" {
					fp = "chrome"
				}
				ob["tls"] = map[string]any{
					"enabled":     true,
					"server_name": n.SNI,
					"utls":        map[string]any{"enabled": true, "fingerprint": fp},
					"reality": map[string]any{
						"enabled":    true,
						"public_key": n.PublicKey,
						"short_id":   n.ShortID,
					},
				}
			} else if n.Security == "tls" {
				tlsObj := map[string]any{"enabled": true, "server_name": n.SNI}
				if len(n.ALPN) > 0 {
					tlsObj["alpn"] = n.ALPN
				}
				if n.Extra != nil && n.Extra["insecure"] == "1" {
					tlsObj["insecure"] = true
				}
				ob["tls"] = tlsObj
			}
			attachSingBoxTransport(ob, n)
		case "vmess":
			ob["uuid"] = n.UUID
			ob["alter_id"] = n.AlterID
			if n.Security == "tls" {
				tlsObj := map[string]any{"enabled": true, "server_name": n.SNI}
				if n.Extra != nil && n.Extra["insecure"] == "1" {
					tlsObj["insecure"] = true
				}
				ob["tls"] = tlsObj
			}
			attachSingBoxTransport(ob, n)
		case "hysteria2", "hy2":
			ob["type"] = "hysteria2"
			ob["password"] = n.Password
			if n.Extra != nil && n.Extra["obfs"] != "" {
				ob["obfs"] = map[string]any{
					"type":     n.Extra["obfs"],
					"password": n.Extra["obfs-password"],
				}
			}
			if n.Extra != nil && n.Extra["mport"] != "" {

				delete(ob, "server_port")
				ob["server_ports"] = []string{strings.ReplaceAll(n.Extra["mport"], "-", ":")}
				ob["hop_interval"] = "30s"
			}
			tlsObj := map[string]any{"enabled": true, "server_name": n.SNI}
			if n.Extra != nil && n.Extra["insecure"] == "1" {
				tlsObj["insecure"] = true
			}
			ob["tls"] = tlsObj
		case "trojan":
			ob["password"] = n.Password
			tlsObj := map[string]any{"enabled": true, "server_name": n.SNI}
			if len(n.ALPN) > 0 {
				tlsObj["alpn"] = n.ALPN
			}
			if n.Extra != nil && n.Extra["insecure"] == "1" {
				tlsObj["insecure"] = true
			}
			ob["tls"] = tlsObj
			attachSingBoxTransport(ob, n)
		case "shadowsocks", "ss":
			ob["type"] = "shadowsocks"
			method := n.Method
			if method == "" {
				method = "2022-blake3-aes-128-gcm"
			}
			ob["method"] = method
			ob["password"] = n.Password
		case "tuic":
			ob["type"] = "tuic"
			ob["uuid"] = n.UUID
			ob["password"] = n.Password
			cc := "bbr"
			if n.Extra != nil && strings.TrimSpace(n.Extra["congestion_control"]) != "" {
				cc = strings.TrimSpace(n.Extra["congestion_control"])
			}
			ob["congestion_control"] = cc
			if n.Extra != nil && n.Extra["zero_rtt"] == "1" {
				ob["zero_rtt_handshake"] = true
			}
			tlsObj := map[string]any{"enabled": true, "server_name": n.SNI, "alpn": []string{"h3"}}
			if n.Extra != nil && n.Extra["insecure"] == "1" {
				tlsObj["insecure"] = true
			}
			ob["tls"] = tlsObj
		case "anytls":
			ob["type"] = "anytls"
			ob["password"] = n.Password
			tlsObj := map[string]any{"enabled": true, "server_name": n.SNI}
			if len(n.ALPN) > 0 {
				tlsObj["alpn"] = n.ALPN
			}
			if n.Extra != nil && n.Extra["insecure"] == "1" {
				tlsObj["insecure"] = true
			}
			ob["tls"] = tlsObj
		case "naive", "naive+https", "naive+quic":
			ob["type"] = "http"
			user := "user"
			if n.Extra != nil && strings.TrimSpace(n.Extra["username"]) != "" {
				user = strings.TrimSpace(n.Extra["username"])
			}
			ob["username"] = user
			ob["password"] = n.Password
			tlsObj := map[string]any{"enabled": true, "server_name": n.SNI}
			if n.Extra != nil && n.Extra["insecure"] == "1" {
				tlsObj["insecure"] = true
			}
			ob["tls"] = tlsObj
		default:
			emitted = false
		}
		if emitted {
			tags = append(tags, n.Tag)
			outbounds = append(outbounds, ob)
		}
	}
	selector := map[string]any{
		"type":      "selector",
		"tag":       "proxy",
		"outbounds": append(tags, "direct"),
	}
	allOut := append([]map[string]any{selector}, outbounds...)
	allOut = append(allOut, map[string]any{"type": "direct", "tag": "direct"})

	doc := map[string]any{
		"log":       map[string]any{"level": "info"},
		"outbounds": allOut,
	}
	raw, _ := json.MarshalIndent(doc, "", "  ")
	return string(raw) + "\n"
}

func writeClashTransport(b *strings.Builder, n model.ProxyNode) {
	switch strings.ToLower(n.Network) {
	case "ws":
		b.WriteString(fmt.Sprintf("    network: ws\n    ws-opts:\n      path: %s\n", n.Path))
		if n.Host != "" {
			b.WriteString(fmt.Sprintf("      headers:\n        Host: %s\n", n.Host))
		}
	case "httpupgrade":
		b.WriteString(fmt.Sprintf("    network: ws\n    ws-opts:\n      path: %s\n      v2ray-http-upgrade: true\n", n.Path))
		if n.Host != "" {
			b.WriteString(fmt.Sprintf("      headers:\n        Host: %s\n", n.Host))
		}
	case "grpc":
		b.WriteString(fmt.Sprintf("    network: grpc\n    grpc-opts:\n      grpc-service-name: %s\n", n.ServiceName))
	case "h2", "http":
		b.WriteString(fmt.Sprintf("    network: h2\n    h2-opts:\n      path: %s\n", n.Path))
		if n.Host != "" {
			b.WriteString(fmt.Sprintf("      host: [%s]\n", n.Host))
		}
	}
}

func attachSingBoxTransport(ob map[string]any, n model.ProxyNode) {
	switch strings.ToLower(n.Network) {
	case "ws":
		tr := map[string]any{"type": "ws", "path": n.Path}
		if n.Host != "" {
			tr["headers"] = map[string]string{"Host": n.Host}
		}
		ob["transport"] = tr
	case "httpupgrade":
		tr := map[string]any{"type": "httpupgrade", "path": n.Path}
		if n.Host != "" {
			tr["host"] = n.Host
		}
		ob["transport"] = tr
	case "grpc":
		ob["transport"] = map[string]any{"type": "grpc", "service_name": n.ServiceName}
	case "h2", "http":
		tr := map[string]any{"type": "http", "path": n.Path}
		if n.Host != "" {
			tr["host"] = []string{n.Host}
		}
		ob["transport"] = tr
	}
}

func escapeUserInfoComponent(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func escapeHy2UserInfo(s string) string {
	if u, p, ok := strings.Cut(s, ":"); ok {
		return escapeUserInfoComponent(u) + ":" + escapeUserInfoComponent(p)
	}
	return escapeUserInfoComponent(s)
}

func formatHost(addr string) string {
	if strings.Contains(addr, ":") && !strings.HasPrefix(addr, "[") {
		return "[" + addr + "]"
	}
	return addr
}
