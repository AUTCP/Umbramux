package legacy

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

type ConversionReport struct {
	FromCore     string                     `json:"from_core"`
	ToCore       string                     `json:"to_core"`
	Converted    string                     `json:"converted"`
	Deprecations []model.DeprecationWarning `json:"deprecations"`
	Notes        []string                   `json:"notes,omitempty"`
}

type ImportResult struct {
	SourceFormat string                     `json:"source_format"`
	Nodes        []model.ProxyNode          `json:"nodes"`
	Deprecations []model.DeprecationWarning `json:"deprecations"`
	InboundsRaw  []map[string]any           `json:"inbounds_raw"`
}

func AnalyzeConfig(coreType, rawJSON string) ([]model.DeprecationWarning, error) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(rawJSON), &doc); err != nil {
		return nil, fmt.Errorf("invalid JSON config: %w", err)
	}
	var warns []model.DeprecationWarning

	inbounds, _ := doc["inbounds"].([]any)
	for idx, rawIn := range inbounds {
		inb, ok := rawIn.(map[string]any)
		if !ok {
			continue
		}
		prefix := fmt.Sprintf("inbounds[%d]", idx)
		proto := strings.ToLower(stringVal(inb["protocol"]))
		if proto == "" {
			proto = strings.ToLower(stringVal(inb["type"]))
		}

		if settings, ok := inb["settings"].(map[string]any); ok {
			if clients, ok := settings["clients"].([]any); ok {
				for cIdx, rc := range clients {
					cl, ok := rc.(map[string]any)
					if !ok {
						continue
					}
					cPath := fmt.Sprintf("%s.settings.clients[%d]", prefix, cIdx)
					flow := strings.ToLower(stringVal(cl["flow"]))
					if flow == "xtls-rprx-direct" || flow == "xtls-rprx-splice" || flow == "xtls-rprx-origin" {
						warns = append(warns, model.DeprecationWarning{
							Field:       cPath + ".flow",
							Severity:    "error",
							Message:     fmt.Sprintf("Legacy XTLS flow %q was removed in Xray 1.8+", flow),
							Replacement: "xtls-rprx-vision",
							SinceCore:   "xray-1.8.0",
						})
					}
					if alterID, ok := numVal(cl["alterId"]); ok && alterID > 0 {
						warns = append(warns, model.DeprecationWarning{
							Field:       cPath + ".alterId",
							Severity:    "warn",
							Message:     fmt.Sprintf("VMess alterId=%d uses legacy MD5 auth; AEAD (alterId=0) is required by modern cores", int(alterID)),
							Replacement: "0",
							SinceCore:   "v2ray-v4.44 / xray-1.5",
						})
					}
				}
			}
			method := strings.ToLower(stringVal(settings["method"]))
			if isWeakSSMethod(method) {
				warns = append(warns, model.DeprecationWarning{
					Field:       prefix + ".settings.method",
					Severity:    "warn",
					Message:     fmt.Sprintf("Legacy Shadowsocks stream cipher %q is insecure/deprecated", method),
					Replacement: "2022-blake3-aes-128-gcm or aes-256-gcm",
					SinceCore:   "sing-box-1.0 / xray-1.8",
				})
			}
		}

		if ss, ok := inb["streamSettings"].(map[string]any); ok {
			sec := strings.ToLower(stringVal(ss["security"]))
			if sec == "xtls" {
				warns = append(warns, model.DeprecationWarning{
					Field:       prefix + ".streamSettings.security",
					Severity:    "error",
					Message:     "streamSettings.security=\"xtls\" is obsolete and removed in modern Xray-core",
					Replacement: "tls or reality (with flow=xtls-rprx-vision)",
					SinceCore:   "xray-1.8.0",
				})
			}
			netType := strings.ToLower(stringVal(ss["network"]))
			switch netType {
			case "kcp", "mkcp":
				warns = append(warns, model.DeprecationWarning{
					Field:       prefix + ".streamSettings.network",
					Severity:    "warn",
					Message:     "mKCP transport is not supported in Sing-box; keep in V2Ray/Xray Legacy Mode",
					Replacement: "hysteria2 or tuic (for UDP acceleration)",
					SinceCore:   "sing-box-1.0",
				})
			case "quic":
				warns = append(warns, model.DeprecationWarning{
					Field:       prefix + ".streamSettings.network",
					Severity:    "warn",
					Message:     "Legacy V2Ray QUIC transport is deprecated in Xray/Sing-box",
					Replacement: "hysteria2 or reality",
					SinceCore:   "xray-1.8.8",
				})
			case "domainsocket":
				warns = append(warns, model.DeprecationWarning{
					Field:       prefix + ".streamSettings.network",
					Severity:    "warn",
					Message:     "DomainSocket transport requires manual Unix socket mount in Docker",
					Replacement: "mount /run/umbramux/*.sock",
					SinceCore:   "docker-mode",
				})
			}
		}

		if proto == "dokodemo-door" && strings.EqualFold(coreType, "sing-box") {
			warns = append(warns, model.DeprecationWarning{
				Field:       prefix + ".protocol",
				Severity:    "warn",
				Message:     "dokodemo-door maps to Sing-box \"direct\" inbound",
				Replacement: "type: direct",
				SinceCore:   "sing-box-1.0",
			})
		}
	}
	return warns, nil
}

func Convert(fromCore, toCore, rawJSON string) (ConversionReport, error) {
	from := normalizeCore(fromCore)
	to := normalizeCore(toCore)
	report := ConversionReport{FromCore: from, ToCore: to}

	var doc map[string]any
	if err := json.Unmarshal([]byte(rawJSON), &doc); err != nil {
		return report, fmt.Errorf("parse input JSON: %w", err)
	}
	warns, _ := AnalyzeConfig(to, rawJSON)
	report.Deprecations = warns

	if from == to {
		pretty, _ := json.MarshalIndent(doc, "", "  ")
		report.Converted = string(pretty)
		report.Notes = append(report.Notes, "Source and target cores match; formatted JSON only.")
		return report, nil
	}

	switch {
	case (from == "v2ray-v4" || from == "xray") && to == "sing-box":
		out, notes := v2rayOrXrayToSingBox(doc)
		raw, _ := json.MarshalIndent(out, "", "  ")
		report.Converted = string(raw)
		report.Notes = notes
		return report, nil

	case from == "sing-box" && (to == "xray" || to == "v2ray-v4"):
		out, notes := singBoxToXrayOrV2Ray(doc, to)
		raw, _ := json.MarshalIndent(out, "", "  ")
		report.Converted = string(raw)
		report.Notes = notes
		return report, nil

	case from == "v2ray-v4" && to == "xray":
		out, notes := v2rayV4ToXray(doc)
		raw, _ := json.MarshalIndent(out, "", "  ")
		report.Converted = string(raw)
		report.Notes = notes
		return report, nil

	case from == "xray" && to == "v2ray-v4":
		out, notes := xrayToV2RayV4(doc)
		raw, _ := json.MarshalIndent(out, "", "  ")
		report.Converted = string(raw)
		report.Notes = notes
		return report, nil

	default:
		return report, fmt.Errorf("unsupported conversion route %q -> %q (supported: v2ray-v4, xray, sing-box)", fromCore, toCore)
	}
}

func ImportLegacyInbounds(sourceFormat, rawJSON, defaultAddress string) (ImportResult, error) {
	if defaultAddress == "" {
		defaultAddress = "YOUR_SERVER_IP"
	}
	res := ImportResult{SourceFormat: sourceFormat}

	var rows []map[string]any
	trimmed := strings.TrimSpace(rawJSON)
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &rows); err != nil {
			return res, fmt.Errorf("parse legacy inbound array: %w", err)
		}
	} else {
		var obj map[string]any
		if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
			return res, fmt.Errorf("parse legacy JSON object: %w", err)
		}
		if inbs, ok := obj["inbounds"].([]any); ok {
			for _, item := range inbs {
				if m, ok := item.(map[string]any); ok {
					rows = append(rows, m)
				}
			}
		} else {
			rows = append(rows, obj)
		}
	}

	normalizedInbounds := make([]any, 0, len(rows))
	for _, r := range rows {
		norm := cloneMap(r)
		if sStr, ok := norm["settings"].(string); ok && sStr != "" {
			var parsed map[string]any
			if json.Unmarshal([]byte(sStr), &parsed) == nil {
				norm["settings"] = parsed
			}
		}
		if ssStr, ok := norm["streamSettings"].(string); ok && ssStr != "" {
			var parsed map[string]any
			if json.Unmarshal([]byte(ssStr), &parsed) == nil {
				norm["streamSettings"] = parsed
			}
		}
		res.InboundsRaw = append(res.InboundsRaw, norm)
		normalizedInbounds = append(normalizedInbounds, norm)

		if node, ok := inboundToProxyNode(norm, defaultAddress); ok {
			res.Nodes = append(res.Nodes, node)
		}
	}

	wrapped, _ := json.Marshal(map[string]any{"inbounds": normalizedInbounds})
	warns, _ := AnalyzeConfig("xray", string(wrapped))
	res.Deprecations = warns
	return res, nil
}

func v2rayOrXrayToSingBox(doc map[string]any) (map[string]any, []string) {
	var notes []string
	var sbInbounds []map[string]any

	inbs, _ := doc["inbounds"].([]any)
	for idx, rawIn := range inbs {
		inb, ok := rawIn.(map[string]any)
		if !ok {
			continue
		}
		proto := strings.ToLower(stringVal(inb["protocol"]))
		tag := stringVal(inb["tag"])
		if tag == "" {
			tag = fmt.Sprintf("%s-in-%d", proto, idx)
		}
		portF, _ := numVal(inb["port"])
		port := int(portF)
		listen := stringVal(inb["listen"])
		if listen == "" {
			listen = "::"
		}

		sb := map[string]any{
			"tag":         tag,
			"listen":      listen,
			"listen_port": port,
		}

		settings, _ := inb["settings"].(map[string]any)
		switch proto {
		case "vless", "vmess":
			sb["type"] = proto
			var users []map[string]any
			if clients, ok := settings["clients"].([]any); ok {
				for _, rc := range clients {
					if cl, ok := rc.(map[string]any); ok {
						u := map[string]any{"uuid": stringVal(cl["id"])}
						if flow := stringVal(cl["flow"]); flow != "" {
							if strings.Contains(flow, "direct") || strings.Contains(flow, "splice") {
								u["flow"] = "xtls-rprx-vision"
								notes = append(notes, fmt.Sprintf("%s: upgraded legacy flow %q -> xtls-rprx-vision", tag, flow))
							} else {
								u["flow"] = flow
							}
						}
						if proto == "vmess" {
							if aid, ok := numVal(cl["alterId"]); ok {
								u["alterId"] = int(aid)
							}
						}
						users = append(users, u)
					}
				}
			}
			sb["users"] = users
		case "trojan":
			sb["type"] = "trojan"
			var users []map[string]any
			if clients, ok := settings["clients"].([]any); ok {
				for _, rc := range clients {
					if cl, ok := rc.(map[string]any); ok {
						users = append(users, map[string]any{"password": stringVal(cl["password"])})
					}
				}
			}
			sb["users"] = users
		case "shadowsocks":
			sb["type"] = "shadowsocks"
			sb["method"] = stringVal(settings["method"])
			sb["password"] = stringVal(settings["password"])
		case "dokodemo-door":
			sb["type"] = "direct"
			sb["override_address"] = stringVal(settings["address"])
			if p, ok := numVal(settings["port"]); ok {
				sb["override_port"] = int(p)
			}
			notes = append(notes, fmt.Sprintf("%s: mapped dokodemo-door -> sing-box direct inbound", tag))
		default:
			sb["type"] = proto
		}

		if ss, ok := inb["streamSettings"].(map[string]any); ok {
			netType := strings.ToLower(stringVal(ss["network"]))
			switch netType {
			case "ws":
				ws := map[string]any{"type": "ws"}
				if wsCfg, ok := ss["wsSettings"].(map[string]any); ok {
					ws["path"] = stringVal(wsCfg["path"])
				}
				sb["transport"] = ws
			case "grpc":
				gr := map[string]any{"type": "grpc"}
				if gCfg, ok := ss["grpcSettings"].(map[string]any); ok {
					gr["service_name"] = stringVal(gCfg["serviceName"])
				}
				sb["transport"] = gr
			case "h2", "http":
				sb["transport"] = map[string]any{"type": "http"}
			}
			sec := strings.ToLower(stringVal(ss["security"]))
			if sec == "reality" {
				if rCfg, ok := ss["realitySettings"].(map[string]any); ok {
					dest := stringVal(rCfg["dest"])
					host, portStr, _ := strings.Cut(dest, ":")
					hsPort := 443
					if p, err := strconv.Atoi(strings.TrimSpace(portStr)); err == nil && p > 0 {
						hsPort = p
					}
					serverName := host
					if sNames, ok := rCfg["serverNames"].([]any); ok && len(sNames) > 0 {
						if first := stringVal(sNames[0]); first != "" {
							serverName = first
						}
					}
					sb["tls"] = map[string]any{
						"enabled":     true,
						"server_name": serverName,
						"reality": map[string]any{
							"enabled":     true,
							"handshake":   map[string]any{"server": host, "server_port": hsPort},
							"private_key": stringVal(rCfg["privateKey"]),
							"short_id":    rCfg["shortIds"],
						},
					}
				}
			} else if sec == "tls" || sec == "xtls" {
				tlsObj := map[string]any{"enabled": true}
				if tCfg, ok := ss["tlsSettings"].(map[string]any); ok {
					if sn := stringVal(tCfg["serverName"]); sn != "" {
						tlsObj["server_name"] = sn
					}
					if certs, ok := tCfg["certificates"].([]any); ok && len(certs) > 0 {
						if c0, ok := certs[0].(map[string]any); ok {
							if cf := stringVal(c0["certificateFile"]); cf != "" {
								tlsObj["certificate_path"] = cf
							}
							if kf := stringVal(c0["keyFile"]); kf != "" {
								tlsObj["key_path"] = kf
							}
						}
					}
				}
				sb["tls"] = tlsObj
				if sec == "xtls" {
					notes = append(notes, fmt.Sprintf("%s: replaced obsolete security=xtls with tls.enabled=true", tag))
				}
			}
		}
		sbInbounds = append(sbInbounds, sb)
	}

	return map[string]any{
		"log":       map[string]any{"level": "info", "timestamp": true},
		"inbounds":  sbInbounds,
		"outbounds": []map[string]any{{"type": "direct", "tag": "direct"}},
	}, notes
}

func singBoxToXrayOrV2Ray(doc map[string]any, target string) (map[string]any, []string) {
	var notes []string
	var xInbounds []map[string]any

	inbs, _ := doc["inbounds"].([]any)
	for idx, rawIn := range inbs {
		inb, ok := rawIn.(map[string]any)
		if !ok {
			continue
		}
		typ := strings.ToLower(stringVal(inb["type"]))
		tag := stringVal(inb["tag"])
		if tag == "" {
			tag = fmt.Sprintf("%s-in-%d", typ, idx)
		}
		portF, _ := numVal(inb["listen_port"])

		xi := map[string]any{
			"tag":      tag,
			"port":     int(portF),
			"protocol": typ,
		}
		settings := map[string]any{}
		switch typ {
		case "vless", "vmess":
			var clients []map[string]any
			if users, ok := inb["users"].([]any); ok {
				for _, ru := range users {
					if u, ok := ru.(map[string]any); ok {
						cl := map[string]any{"id": stringVal(u["uuid"])}
						if typ == "vless" && target == "xray" {
							if f := stringVal(u["flow"]); f != "" {
								cl["flow"] = f
							}
						}
						if typ == "vmess" {
							cl["alterId"] = 0
						}
						clients = append(clients, cl)
					}
				}
			}
			settings["clients"] = clients
			if typ == "vless" {
				settings["decryption"] = "none"
			}
		case "trojan":
			var clients []map[string]any
			if users, ok := inb["users"].([]any); ok {
				for _, ru := range users {
					if u, ok := ru.(map[string]any); ok {
						clients = append(clients, map[string]any{"password": stringVal(u["password"])})
					}
				}
			}
			settings["clients"] = clients
		case "shadowsocks":
			settings["method"] = stringVal(inb["method"])
			settings["password"] = stringVal(inb["password"])
		case "direct":
			xi["protocol"] = "dokodemo-door"
			settings["address"] = stringVal(inb["override_address"])
			settings["port"] = inb["override_port"]
			settings["network"] = "tcp,udp"
			notes = append(notes, fmt.Sprintf("%s: mapped sing-box direct -> dokodemo-door", tag))
		}
		xi["settings"] = settings

		ss := map[string]any{"network": "tcp"}
		if tr, ok := inb["transport"].(map[string]any); ok {
			tType := strings.ToLower(stringVal(tr["type"]))
			switch tType {
			case "ws":
				ss["network"] = "ws"
				ss["wsSettings"] = map[string]any{"path": stringVal(tr["path"])}
			case "grpc":
				ss["network"] = "grpc"
				ss["grpcSettings"] = map[string]any{"serviceName": stringVal(tr["service_name"])}
			case "http":
				ss["network"] = "h2"
			}
		}

		if tlsObj, ok := inb["tls"].(map[string]any); ok {
			if enabled, _ := tlsObj["enabled"].(bool); enabled {
				if rObj, hasReal := tlsObj["reality"].(map[string]any); hasReal {
					if rEnabled, _ := rObj["enabled"].(bool); rEnabled {
						if target == "xray" {
							dest := ""
							if hs, ok := rObj["handshake"].(map[string]any); ok {
								h := stringVal(hs["server"])
								p := 443
								if pf, ok := numVal(hs["server_port"]); ok && int(pf) > 0 {
									p = int(pf)
								}
								if h != "" {
									dest = fmt.Sprintf("%s:%d", h, p)
								}
							}
							var sNames []string
							if sn := stringVal(tlsObj["server_name"]); sn != "" {
								sNames = []string{sn}
							} else if dest != "" {
								h, _, _ := strings.Cut(dest, ":")
								sNames = []string{h}
							}
							ss["security"] = "reality"
							ss["realitySettings"] = map[string]any{
								"show":        false,
								"dest":        dest,
								"xver":        0,
								"serverNames": sNames,
								"privateKey":  stringVal(rObj["private_key"]),
								"shortIds":    rObj["short_id"],
							}
						} else {
							ss["security"] = "tls"
							notes = append(notes, fmt.Sprintf("%s: V2Ray v4 does not support REALITY; converted sing-box reality to tls", tag))
						}
					}
				}
				if ss["security"] == nil {
					ss["security"] = "tls"
					tSettings := map[string]any{}
					if sn := stringVal(tlsObj["server_name"]); sn != "" {
						tSettings["serverName"] = sn
					}
					cf := stringVal(tlsObj["certificate_path"])
					kf := stringVal(tlsObj["key_path"])
					if cf != "" || kf != "" {
						tSettings["certificates"] = []map[string]any{{"certificateFile": cf, "keyFile": kf}}
					}
					ss["tlsSettings"] = tSettings
				}
			}
		}
		xi["streamSettings"] = ss
		xInbounds = append(xInbounds, xi)
	}

	return map[string]any{
		"log":       map[string]any{"loglevel": "warning"},
		"inbounds":  xInbounds,
		"outbounds": []map[string]any{{"protocol": "freedom", "tag": "direct"}},
	}, notes
}

func v2rayV4ToXray(doc map[string]any) (map[string]any, []string) {
	cp := cloneMap(doc)
	var notes []string
	if inbs, ok := cp["inbounds"].([]any); ok {
		for idx, raw := range inbs {
			inb, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if settings, ok := inb["settings"].(map[string]any); ok {
				if clients, ok := settings["clients"].([]any); ok {
					for _, rc := range clients {
						if cl, ok := rc.(map[string]any); ok {
							if aid, ok := numVal(cl["alterId"]); ok && aid > 0 {
								cl["alterId"] = 0
								notes = append(notes, fmt.Sprintf("inbounds[%d]: modernized VMess alterId %d -> 0 (AEAD)", idx, int(aid)))
							}
						}
					}
				}
			}
		}
	}
	return cp, notes
}

func xrayToV2RayV4(doc map[string]any) (map[string]any, []string) {
	cp := cloneMap(doc)
	var notes []string
	if inbs, ok := cp["inbounds"].([]any); ok {
		for idx, raw := range inbs {
			inb, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if ss, ok := inb["streamSettings"].(map[string]any); ok {
				if strings.EqualFold(stringVal(ss["security"]), "reality") {
					ss["security"] = "tls"
					delete(ss, "realitySettings")
					notes = append(notes, fmt.Sprintf("inbounds[%d]: V2Ray v4 does not support REALITY; downgraded security to tls", idx))
				}
			}
		}
	}
	return cp, notes
}

func inboundToProxyNode(inb map[string]any, defaultAddress string) (model.ProxyNode, bool) {
	proto := strings.ToLower(stringVal(inb["protocol"]))
	if proto == "" {
		return model.ProxyNode{}, false
	}
	portF, _ := numVal(inb["port"])
	tag := stringVal(inb["remark"])
	if tag == "" {
		tag = stringVal(inb["tag"])
	}
	if tag == "" {
		tag = "imported-" + proto
	}
	node := model.ProxyNode{
		ID:       "node-" + config.RandomHex(4),
		Tag:      tag,
		Protocol: proto,
		Address:  defaultAddress,
		Port:     int(portF),
		Network:  "tcp",
		Security: "none",
	}
	if settings, ok := inb["settings"].(map[string]any); ok {
		if clients, ok := settings["clients"].([]any); ok && len(clients) > 0 {
			if cl, ok := clients[0].(map[string]any); ok {
				node.UUID = stringVal(cl["id"])
				node.Password = stringVal(cl["password"])
				node.Flow = stringVal(cl["flow"])
				if aid, ok := numVal(cl["alterId"]); ok {
					node.AlterID = int(aid)
				}
			}
		}
		if node.Password == "" {
			node.Password = stringVal(settings["password"])
		}
		if node.Method == "" {
			node.Method = stringVal(settings["method"])
		}
	}
	if ss, ok := inb["streamSettings"].(map[string]any); ok {
		if netType := stringVal(ss["network"]); netType != "" {
			node.Network = netType
		}
		if sec := stringVal(ss["security"]); sec != "" {
			node.Security = sec
		}
		if ws, ok := ss["wsSettings"].(map[string]any); ok {
			node.Path = stringVal(ws["path"])
		}
		if gr, ok := ss["grpcSettings"].(map[string]any); ok {
			node.ServiceName = stringVal(gr["serviceName"])
		}
		if tlsCfg, ok := ss["tlsSettings"].(map[string]any); ok {
			node.SNI = stringVal(tlsCfg["serverName"])
		}
		if realCfg, ok := ss["realitySettings"].(map[string]any); ok {
			if sNames, ok := realCfg["serverNames"].([]any); ok && len(sNames) > 0 && node.SNI == "" {
				node.SNI = stringVal(sNames[0])
			}
			if sids, ok := realCfg["shortIds"].([]any); ok && len(sids) > 0 {
				node.ShortID = stringVal(sids[0])
			}
			if settings, ok := realCfg["settings"].(map[string]any); ok {
				if pbk := stringVal(settings["publicKey"]); pbk != "" {
					node.PublicKey = pbk
				}
				if fp := stringVal(settings["fingerprint"]); fp != "" {
					node.Fingerprint = fp
				}
			}
			if node.PublicKey == "" {
				node.PublicKey = stringVal(realCfg["publicKey"])
			}
			if node.Fingerprint == "" {
				node.Fingerprint = "chrome"
			}
		}
	}
	return node, true
}

func normalizeCore(c string) string {
	switch strings.ToLower(strings.TrimSpace(c)) {
	case "v2ray", "v2ray-v4", "v4", "v2-ui":
		return "v2ray-v4"
	case "xray", "xray-1x", "xray-core", "x-ui", "3x-ui":
		return "xray"
	case "sing-box", "singbox", "sb":
		return "sing-box"
	default:
		return strings.ToLower(strings.TrimSpace(c))
	}
}

func isWeakSSMethod(m string) bool {
	switch m {
	case "aes-256-cfb", "aes-128-cfb", "rc4-md5", "chacha20", "bf-cfb", "none", "plain":
		return true
	default:
		return false
	}
}

func stringVal(v any) string {
	s, _ := v.(string)
	return s
}

func numVal(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok
}

func cloneMap(in map[string]any) map[string]any {
	raw, _ := json.Marshal(in)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}
