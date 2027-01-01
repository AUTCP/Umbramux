package recipes

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
	"github.com/umbramux/umbramux/umbramux-core/store"
)

type StageReport struct {
	Stage   string `json:"stage"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

type DeployResult struct {
	RecipeID     string                  `json:"recipe_id"`
	Instances    []model.Instance        `json:"instances"`
	Nodes        []model.ProxyNode       `json:"nodes,omitempty"`
	SNIRoutes    []model.SNIRoute        `json:"sni_routes,omitempty"`
	PortRules    []model.PortRule        `json:"port_rules,omitempty"`
	HoppingRules []model.PortHoppingRule `json:"hopping_rules,omitempty"`
	Stages       []StageReport           `json:"stages"`
	DeployedAt   time.Time               `json:"deployed_at"`
}

type Engine struct {
	store        *store.Store
	orch         *docker.Orchestrator
	portMgr      *portmgr.Manager
	adapterMu    sync.RWMutex
	adapters     map[string]ProxyKernelAdapter
	adapterOrder []string
}

func NewEngine(st *store.Store, orch *docker.Orchestrator) *Engine {
	return &Engine{store: st, orch: orch}
}

func (e *Engine) SetPortManager(pm *portmgr.Manager) {
	e.portMgr = pm
}

func (e *Engine) ProxyTemplates() []model.RecipeSpec {
	return []model.RecipeSpec{
		{
			ID:           "vvr",
			Name:         "VVR (VLESS + Vision + REALITY)",
			Category:     "proxy",
			Summary:      "No domain or certificate required. Xray-core TCP 443 auto-generates X25519 keys with CN return traffic blocked by default.",
			Modules:      []string{"xray"},
			Protocols:    []string{"vless"},
			NeedsDomain:  false,
			Primary:      true,
			StepsSummary: []string{"Generate UUID and REALITY X25519 keypair", "Create Xray TCP 443 container (coexists with 443 mux)", "Export vless:// share link and QR code"},
		},
		{
			ID:               "vvt",
			Name:             "VVT (VLESS + Vision + TLS + Camouflage Fallback)",
			Category:         "proxy",
			Summary:          "Standard Xray VLESS + Vision + TLS falling back to standalone umbramux-mid-nginx:80; coexists safely with VVR on port 443.",
			Modules:          []string{"xray", "nginx"},
			Protocols:        []string{"vless"},
			NeedsDomain:      true,
			CreatesPortRules: true,
			Primary:          true,
			StepsSummary:     []string{"Bind CA or self-signed TLS certificate from Certificate Center", "Create Xray VLESS+Vision+TLS with fallback to umbramux-mid-nginx:80", "Lock SNI routing via Host Outer Port Manager"},
		},
		{
			ID:           "hy2",
			Name:         "Hysteria 2 - Standard Port 443",
			Category:     "proxy",
			Summary:      "Single UDP 443 high-throughput QUIC proxy with custom SNI, shared certificate, and optional Salamander obfuscation.",
			Modules:      []string{"hysteria2"},
			Protocols:    []string{"hysteria2"},
			NeedsDomain:  false,
			Primary:      true,
			StepsSummary: []string{"Reuse Certificate Center X.509 cert or generate self-signed SNI cert", "Create Hysteria 2 UDP 443 container with CN block ACL", "Export hy2:// share link and QR code"},
		},
		{
			ID:             "hy2-hop",
			Name:           "Hysteria 2 - Port Hopping (UDP NAT)",
			Category:       "proxy",
			Summary:        "Single-protocol Hysteria 2 (UDP 443) paired with Kernel NAT multi-port hopping (default 20000-50000) to mitigate UDP QoS throttling.",
			Modules:        []string{"hysteria2"},
			Protocols:      []string{"hysteria2"},
			NeedsDomain:    false,
			CreatesHopping: true,
			Primary:        true,
			StepsSummary:   []string{"Create Hysteria 2 UDP 443 container with TLS cert", "Register and apply UDP 20000-50000 -> 443 Kernel NAT hopping", "Export hy2:// share link with mport parameter and QR code"},
		},
		{
			ID:           "wireguard-vpn",
			Name:         "WireGuard Native Tunnel (L3 VPN)",
			Category:     "vpn",
			Summary:      "Native WireGuard UDP 51820 container generating 3 peer configs and client QR codes automatically.",
			Modules:      []string{"wireguard"},
			Protocols:    []string{"wireguard"},
			NeedsDomain:  false,
			Primary:      true,
			StepsSummary: []string{"Create WireGuard container (NET_ADMIN and ip_forward)", "Generate 3 peer configs and QR codes under ./config/"},
		},
		{
			ID:           "naiveproxy",
			Name:         "NaiveProxy (Caddy HTTP/2 + HTTP/3 ForwardProxy)",
			Category:     "proxy",
			Summary:      "Chromium-stack HTTP/2 & HTTP/3 forward proxy built on Caddy with probe_resistance, padding, and static/reverse-proxy camouflage.",
			Modules:      []string{"naiveproxy"},
			Protocols:    []string{"naive"},
			NeedsDomain:  true,
			Primary:      true,
			StepsSummary: []string{"Bind CA or self-signed TLS certificate from Certificate Center", "Create Caddy forward_proxy container with probe_resistance", "Export naive+https:// share link and QR code"},
		},
		{
			ID:           "anytls",
			Name:         "AnyTLS (Sing-box 1.12+ Padded TLS)",
			Category:     "proxy",
			Summary:      "Sing-box 1.12+ AnyTLS protocol mitigating TLS-in-TLS length fingerprinting with configurable padding schemes.",
			Modules:      []string{"sing-box"},
			Protocols:    []string{"anytls"},
			NeedsDomain:  false,
			Primary:      true,
			StepsSummary: []string{"Bind Certificate Center TLS cert or self-signed SNI cert", "Create Sing-box 1.12+ AnyTLS container with padding scheme", "Export anytls:// share link and QR code"},
		},
	}
}

func (e *Engine) Catalog() []model.RecipeSpec {
	out := e.ProxyTemplates()
	out = append(out,
		model.RecipeSpec{
			ID:             "vvr-hy2-hop",
			Name:           "VVR + Hysteria 2 + UDP Port Hopping (Legacy Composite)",
			Category:       "hybrid",
			Summary:        "Legacy dual-protocol blueprint: TCP 443 Xray REALITY + UDP 443 Hysteria 2 (synced SNI) + Kernel NAT UDP 20000-50000 port hopping.",
			Modules:        []string{"xray", "hysteria2"},
			Protocols:      []string{"vless", "hysteria2"},
			NeedsDomain:    false,
			CreatesHopping: true,
			Legacy:         true,
			StepsSummary:   []string{"Deploy TCP 443 VVR REALITY", "Deploy paired UDP 443 Hysteria 2 w/ synced SNI", "Register & apply UDP 20000-50000 -> 443 Kernel NAT hopping"},
		},
		model.RecipeSpec{
			ID:               "hybrid-443",
			Name:             "Port 443 Proxy + Custom Site Hybrid (Legacy Composite)",
			Category:         "hybrid",
			Summary:          "Legacy dual-layer blueprint: TCP 443 Xray REALITY (L4) + custom Docker web app (L7 HTTPS reverse proxy).",
			Modules:          []string{"xray", "nginx"},
			Protocols:        []string{"vless", "https"},
			NeedsDomain:      false,
			CreatesPortRules: true,
			Legacy:           true,
			StepsSummary:     []string{"Deploy internal-only Xray REALITY on umbramux-net", "Configure TCP 443 mux on Outer Port Manager", "Bind Priority-10 L4 proxy rule + Priority-20 L7 HTTPS web app rule"},
		},
		model.RecipeSpec{
			ID:           "web2",
			Name:         "Static Web2 Stack (Superseded by Tab 03 Web & Runtime Center)",
			Category:     "web2",
			Summary:      "Legacy static Web2 site + Redis blueprint (superseded by Tab 03 Web & Runtime Center).",
			Modules:      []string{"nginx", "camouflage-static", "redis"},
			Protocols:    []string{"http", "https"},
			NeedsDomain:  true,
			Legacy:       true,
			StepsSummary: []string{"Create Nginx 80/443 + Redis containers", "Seed static Web2 site in /opt/umbramux/webroot"},
		},
	)
	return out
}

func (e *Engine) Apply(ctx context.Context, req model.RecipeDeployRequest, autoStart bool) (DeployResult, error) {
	res := DeployResult{
		RecipeID:   req.RecipeID,
		DeployedAt: time.Now().UTC(),
	}
	switch strings.ToLower(strings.TrimSpace(req.RecipeID)) {
	case "vvr":
		return e.applyVVR(ctx, req, autoStart, res)
	case "hy2":
		return e.applyHY2(ctx, req, autoStart, res)
	case "hy2-hop", "hy2_hop":
		return e.applyHY2Hop(ctx, req, autoStart, res)
	case "vvr-hy2-hop":
		return e.applyVVRHy2Hop(ctx, req, autoStart, res)
	case "vvt":
		return e.applyVVT(ctx, req, autoStart, res)
	case "hybrid-443":
		return e.applyHybrid443(ctx, req, autoStart, res)
	case "wireguard-vpn", "wireguard":
		return e.applyWireGuardVPN(ctx, req, autoStart, res)
	case "naiveproxy", "naive", "naive-https":
		port := req.Port
		if port <= 0 {
			port = 443
		}
		params := map[string]any{}
		if strings.TrimSpace(req.SNI) != "" {
			params["sni"] = strings.TrimSpace(req.SNI)
		}
		if strings.TrimSpace(req.CustomPassword) != "" {
			params["custom_password"] = strings.TrimSpace(req.CustomPassword)
		}
		if strings.TrimSpace(req.CamouflageSite) != "" {
			params["camouflage_mode"] = "reverse_proxy"
			params["camouflage_site"] = strings.TrimSpace(req.CamouflageSite)
		}
		return e.BuildProxy(ctx, model.ProxyBuildRequest{
			Kernel:          "naiveproxy",
			ProtocolID:      "naive-https",
			Domain:          req.Domain,
			Port:            port,
			SNI:             req.SNI,
			CustomPassword:  req.CustomPassword,
			OverwriteDocker: req.OverwriteDocker,
			OverwritePort:   req.OverwritePort,
			Params:          params,
		}, autoStart)
	case "anytls":
		port := req.Port
		if port <= 0 {
			port = 443
		}
		params := map[string]any{}
		if strings.TrimSpace(req.SNI) != "" {
			params["sni"] = strings.TrimSpace(req.SNI)
		}
		if strings.TrimSpace(req.CustomPassword) != "" {
			params["custom_password"] = strings.TrimSpace(req.CustomPassword)
		}
		return e.BuildProxy(ctx, model.ProxyBuildRequest{
			Kernel:          "sing-box",
			ProtocolID:      "anytls",
			Domain:          req.Domain,
			Port:            port,
			SNI:             req.SNI,
			CustomPassword:  req.CustomPassword,
			OverwriteDocker: req.OverwriteDocker,
			OverwritePort:   req.OverwritePort,
			Params:          params,
		}, autoStart)
	case "web2":
		return e.applyWeb2(ctx, req, autoStart, res)
	default:
		return res, fmt.Errorf("unknown blueprint/recipe %q (supported: vvr, vvt, hy2, hy2-hop, wireguard-vpn, naiveproxy, anytls, vvr-hy2-hop, hybrid-443, web2)", req.RecipeID)
	}
}

func (e *Engine) resolveServerHost(ctx context.Context, domain string) (string, bool) {
	if d := strings.TrimSpace(domain); d != "" {
		return d, false
	}
	if ip := netutil.DetectPublicIP(ctx); ip != "" {
		return ip, true
	}
	return "YOUR_SERVER_IP", false
}

func (e *Engine) applyVVR(ctx context.Context, req model.RecipeDeployRequest, autoStart bool, res DeployResult) (DeployResult, error) {
	sni := strings.TrimSpace(req.SNI)
	if sni == "" {
		sni = strings.TrimSpace(req.CamouflageSite)
	}
	if sni == "" {
		sni = "www.microsoft.com"
	}
	port := req.Port
	if port <= 0 {
		port = 443
	}
	serverHost, autoDetected := e.resolveServerHost(ctx, req.Domain)
	if autoDetected {
		res.Stages = append(res.Stages, StageReport{
			Stage:   "detect-ip",
			Status:  "done",
			Message: "Auto-detected public VPS IP: " + serverHost,
		})
	}

	privKey, pubKey, err := GenerateX25519KeyPair()
	if err != nil {
		return res, err
	}
	uuid := strings.TrimSpace(req.CustomUUID)
	uuidSource := "auto-generated"
	if uuid != "" {
		if !config.IsValidUUID(uuid) {
			return res, fmt.Errorf("invalid custom UUID %q: expected RFC 4122 format (xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx)", uuid)
		}
		uuidSource = "custom"
	} else {
		uuid = config.RandomUUID()
	}
	shortID := config.RandomHex(4)
	res.Stages = append(res.Stages, StageReport{
		Stage:   "keygen",
		Status:  "done",
		Message: fmt.Sprintf("Prepared %s UUID and REALITY X25519 keypair (sni=%s, shortId=%s)", uuidSource, sni, shortID),
	})

	const internalPort = 8443
	xrayCfg := map[string]any{
		"log": map[string]any{"loglevel": "warning"},
		"inbounds": []map[string]any{
			{
				"tag":      "vless-reality-in",
				"port":     internalPort,
				"protocol": "vless",
				"settings": map[string]any{
					"clients": []map[string]any{
						{"id": uuid, "flow": "xtls-rprx-vision"},
					},
					"decryption": "none",
				},
				"streamSettings": map[string]any{
					"network":  "tcp",
					"security": "reality",
					"realitySettings": map[string]any{
						"show":        false,
						"dest":        sni + ":443",
						"xver":        0,
						"serverNames": []string{sni},
						"privateKey":  privKey,
						"shortIds":    []string{shortID},
					},
				},
			},
		},
		"outbounds": []map[string]any{
			{"protocol": "freedom", "tag": "direct"},
			{"protocol": "blackhole", "tag": "block"},
		},
	}
	if blockCNEnabled(req.BlockCN) {
		xrayCfg["routing"] = xrayBlockCNRouting()
	}
	rawCfg, _ := json.MarshalIndent(xrayCfg, "", "  ")

	conflictRep := e.preflightTarget(conflictTarget{
		InstanceName: strings.TrimSpace(req.NodeName),
		Ports:        []portCheckSpec{{Port: port, Protocol: "tcp", SNI: sni, SupportsSNIMux: true}},
	})
	if err := e.resolveConflicts(ctx, conflictRep, req.OverwriteDocker, req.OverwritePort, autoStart, &res); err != nil {
		return res, err
	}
	sharedPort := e.isTCPPortSharedOrBusy(port)

	ports := []model.PortMapping{{HostPort: port, ContainerPort: internalPort, Protocol: "tcp"}}
	if sharedPort {
		ports = []model.PortMapping{}
	}

	instName := pickInstanceName(req.NodeName, "vvr-xray")
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:         instName,
		ModuleID:     "xray",
		PinnedTag:    strings.TrimSpace(req.PinnedTag),
		ServerID:     req.ServerID,
		InternalPort: internalPort,
		Ports:        ports,
		Files:        map[string]string{"config.json": string(rawCfg) + "\n"},
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, inst)
	res.Stages = append(res.Stages, StageReport{
		Stage:   "scaffold",
		Status:  "done",
		Message: "Scaffolded Docker Compose stack for " + inst.ID,
	})

	node := model.ProxyNode{
		ID:          "node-" + config.RandomHex(4),
		InstanceID:  inst.ID,
		Tag:         "UMX-VVR-" + inst.ID,
		Protocol:    "vless",
		Address:     serverHost,
		Port:        port,
		UUID:        uuid,
		Flow:        "xtls-rprx-vision",
		Network:     "tcp",
		Security:    "reality",
		SNI:         sni,
		PublicKey:   pubKey,
		ShortID:     shortID,
		Fingerprint: "chrome",
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)

	e.maybeStart(ctx, autoStart, inst.ID, &res)

	if sharedPort && e.portMgr != nil {
		pr := model.PortRule{
			Name:       "vvr-" + inst.ID,
			Enabled:    true,
			SNI:        sni,
			TargetType: "instance",
			Target:     inst.ID,
		}
		if _, err := e.portMgr.EnsureManagedPortRule(ctx, port, "tcp", pr, autoStart); err != nil {

			_ = e.orch.Remove(ctx, inst.ID, true)
			return res, fmt.Errorf("outer port binding on %d/tcp failed (rolled back %s): %w", port, inst.ID, err)
		}
		res.PortRules = append(res.PortRules, pr)
		res.Stages = append(res.Stages, StageReport{
			Stage:   "outer-port-bind",
			Status:  "done",
			Message: fmt.Sprintf("Bound SNI %s -> %s (127.0.0.1:%d) on Host Outer Port Manager %d/tcp", sni, inst.ID, inst.LoopbackPort, port),
		})
	}

	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) applyHY2(ctx context.Context, req model.RecipeDeployRequest, autoStart bool, res DeployResult) (DeployResult, error) {
	serverHost, autoDetected := e.resolveServerHost(ctx, req.Domain)
	if autoDetected {
		res.Stages = append(res.Stages, StageReport{
			Stage:   "detect-ip",
			Status:  "done",
			Message: "Auto-detected public VPS IP: " + serverHost,
		})
	}
	port := req.Port
	if port <= 0 {
		port = 443
	}
	sni := strings.TrimSpace(req.SNI)
	if sni == "" {
		if d := strings.TrimSpace(req.Domain); d != "" && net.ParseIP(d) == nil {
			sni = d
		} else {
			sni = "www.bing.com"
		}
	}
	masq := strings.TrimSpace(req.CamouflageSite)
	if masq == "" {
		if net.ParseIP(sni) == nil && !strings.EqualFold(sni, "localhost") {
			masq = "https://" + sni
		} else {
			masq = "https://www.bing.com"
		}
	} else if !strings.HasPrefix(strings.ToLower(masq), "http://") && !strings.HasPrefix(strings.ToLower(masq), "https://") {
		masq = "https://" + masq
	}
	password := strings.TrimSpace(req.CustomPassword)
	if password == "" {
		password = config.RandomHex(12)
	}
	obfsPass := strings.TrimSpace(req.ObfsPassword)
	useObfs := req.EnableObfs || obfsPass != ""
	if useObfs && obfsPass == "" {
		obfsPass = config.RandomHex(12)
	}

	conflictRep := e.preflightTarget(conflictTarget{
		InstanceName: strings.TrimSpace(req.NodeName),
		Ports:        []portCheckSpec{{Port: port, Protocol: "udp"}},
	})
	if err := e.resolveConflicts(ctx, conflictRep, req.OverwriteDocker, req.OverwritePort, autoStart, &res); err != nil {
		return res, err
	}
	udpManaged := e.isUDPPortManaged(port)

	certDirName, resolvedCertHost, insecure, certMsg, certErr := e.resolveHY2Cert(req.SharedCertHost, sni, serverHost)
	if certErr != nil {
		return res, fmt.Errorf("prepare tls cert: %w", certErr)
	}
	res.Stages = append(res.Stages, StageReport{
		Stage:   "tls-cert",
		Status:  "done",
		Message: certMsg,
	})

	obfsBlock := ""
	if useObfs {
		obfsBlock = fmt.Sprintf("\nobfs:\n  type: salamander\n  salamander:\n    password: %q\n", obfsPass)
	}

	aclBlock := `acl:
  inline:
    - reject(geoip:cn)
    - reject(geosite:cn)
    - reject(10.0.0.0/8)
    - reject(172.16.0.0/12)
    - reject(192.168.0.0/16)
    - reject(127.0.0.0/8)
    - direct(all)
`
	if !blockCNEnabled(req.BlockCN) {
		aclBlock = `acl:
  inline:
    - reject(10.0.0.0/8)
    - reject(172.16.0.0/12)
    - reject(192.168.0.0/16)
    - reject(127.0.0.0/8)
    - direct(all)
`
	}
	hy2Yaml := fmt.Sprintf(`listen: :%d

tls:
  cert: /etc/umbramux/certs/%s/fullchain.pem
  key: /etc/umbramux/certs/%s/privkey.pem

auth:
  type: password
  password: %q
%s
masquerade:
  type: proxy
  proxy:
    url: %q
    rewriteHost: true

%s`, port, certDirName, certDirName, password, obfsBlock, masq, aclBlock)

	hy2Ports := []model.PortMapping{{HostPort: port, ContainerPort: port, Protocol: "udp"}}
	if udpManaged {
		hy2Ports = []model.PortMapping{}
	}
	instName := pickInstanceName(req.NodeName, "hy2")
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:          instName,
		ModuleID:      "hysteria2",
		PinnedTag:     strings.TrimSpace(req.PinnedTag),
		ServerID:      req.ServerID,
		InternalPort:  port,
		TLSCertDomain: resolvedCertHost,
		Ports:         hy2Ports,
		Files:         map[string]string{"config.yaml": hy2Yaml},
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, inst)
	res.Stages = append(res.Stages, StageReport{
		Stage:   "scaffold",
		Status:  "done",
		Message: fmt.Sprintf("Scaffolded Hysteria 2 Docker Compose stack: %s (sni=%s, obfs=%v)", inst.ID, sni, useObfs),
	})

	extra := map[string]string{}
	if insecure {
		extra["insecure"] = "1"
	}
	if useObfs {
		extra["obfs"] = "salamander"
		extra["obfs-password"] = obfsPass
	}
	node := model.ProxyNode{
		ID:         "node-" + config.RandomHex(4),
		InstanceID: inst.ID,
		Tag:        "UMX-HY2-" + inst.ID,
		Protocol:   "hysteria2",
		Address:    serverHost,
		Port:       port,
		Password:   password,
		Security:   "tls",
		SNI:        sni,
		Extra:      extra,
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)

	e.maybeStart(ctx, autoStart, inst.ID, &res)
	if udpManaged && e.portMgr != nil {
		pr := model.PortRule{
			Name:       "hy2-" + inst.ID,
			Enabled:    true,
			TargetType: "instance",
			Target:     inst.ID,
		}
		if _, err := e.portMgr.EnsureManagedPortRule(ctx, port, "udp", pr, autoStart); err != nil {
			_ = e.orch.Remove(ctx, inst.ID, true)
			return res, fmt.Errorf("outer UDP %d rule bind failed (rolled back %s): %w", port, inst.ID, err)
		}
		res.PortRules = append(res.PortRules, pr)
	}
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) matchStoredCert(host string) (netutil.CertMatchResult, bool) {
	list := e.store.ListCertificates()
	cands := make([]netutil.CertCandidate, 0, len(list))
	for _, c := range list {
		cands = append(cands, netutil.CertCandidate{
			ID:       c.ID,
			Domain:   c.Domain,
			SANs:     c.SANs,
			Provider: c.Provider,
			CertPath: c.CertPath,
			KeyPath:  c.KeyPath,
			NotAfter: c.NotAfter,
		})
	}
	return netutil.ResolveHostCert(e.orch.Config().CertsDir(), cands, host)
}

func (e *Engine) resolveHY2Cert(sharedHost, sni, serverHost string) (certDirName, resolvedHost string, insecure bool, msg string, err error) {
	certsDir := e.orch.Config().CertsDir()
	candidates := []string{strings.TrimSpace(sharedHost), strings.TrimSpace(sni)}
	if d := strings.TrimSpace(serverHost); d != "" && net.ParseIP(d) == nil {
		candidates = append(candidates, d)
	}
	seen := map[string]bool{}
	for _, cand := range candidates {
		if cand == "" || seen[strings.ToLower(cand)] {
			continue
		}
		seen[strings.ToLower(cand)] = true
		if matched, ok := e.matchStoredCert(cand); ok {
			sans := matched.Candidate.SANs
			if len(sans) == 0 && matched.CertPath != "" {
				sans = netutil.ExtractCertSANsFile(matched.CertPath)
			}
			sniMatched := sni == ""
			if !sniMatched {
				sniMatched, _, _ = netutil.CertMatchesHost(matched.Candidate.Domain, sans, sni)
			}
			coversSNI := matched.CATrusted && sniMatched
			return matched.CertSubdir, matched.Candidate.Domain, !coversSNI, fmt.Sprintf("Reusing shared X.509 cert/key from Cert Center (%s via %s) for SNI=%s", matched.CertSubdir, matched.MatchedPattern, sni), nil
		}
		dirName := netutil.SanitizeHostDir(cand)
		cPath := filepath.Join(certsDir, dirName, "fullchain.pem")
		kPath := filepath.Join(certsDir, dirName, "privkey.pem")
		if _, e1 := os.Stat(cPath); e1 == nil {
			if _, e2 := os.Stat(kPath); e2 == nil {
				return dirName, cand, true, fmt.Sprintf("Reusing shared X.509 cert/key from Cert Center (%s) for SNI=%s", dirName, sni), nil
			}
		}
	}

	certHost := sni
	if certHost == "" {
		certHost = serverHost
	}
	certPath, keyPath, created, notAfter, certErr := netutil.EnsureSelfSignedCert(certsDir, certHost)
	if certErr != nil {
		return "", "", true, "", certErr
	}
	dirName := strings.TrimPrefix(certPath, certsDir)
	dirName = strings.Trim(strings.ReplaceAll(dirName, "\\", "/"), "/")
	dirName = strings.TrimSuffix(dirName, "/fullchain.pem")
	if created {
		_ = e.store.UpsertCertificate(model.Certificate{
			ID:        "cert-" + config.RandomHex(4),
			Domain:    certHost,
			Provider:  "self-signed",
			CertPath:  certPath,
			KeyPath:   keyPath,
			NotAfter:  notAfter,
			AutoRenew: false,
		})
	}
	return dirName, certHost, true, fmt.Sprintf("Prepared SNI-matched self-signed ECDSA X.509 cert for %s (stored in Cert Center for sharing)", certHost), nil
}

func (e *Engine) applyVVT(ctx context.Context, req model.RecipeDeployRequest, autoStart bool, res DeployResult) (DeployResult, error) {
	domain, autoDetected := e.resolveServerHost(ctx, req.Domain)
	if autoDetected {
		res.Stages = append(res.Stages, StageReport{
			Stage:   "detect-ip",
			Status:  "done",
			Message: "Auto-detected public VPS IP: " + domain,
		})
	}
	sni := strings.TrimSpace(req.SNI)
	if sni == "" {
		sni = domain
	}
	port := req.Port
	if port <= 0 {
		port = 443
	}
	uuid := strings.TrimSpace(req.CustomUUID)
	if uuid != "" {
		if !config.IsValidUUID(uuid) {
			return res, fmt.Errorf("invalid custom UUID %q: expected RFC 4122 format (xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx)", uuid)
		}
	} else {
		uuid = config.RandomUUID()
	}

	conflictRep := e.preflightTarget(conflictTarget{
		InstanceName: strings.TrimSpace(req.NodeName),
		Ports:        []portCheckSpec{{Port: port, Protocol: "tcp", SNI: sni, SupportsSNIMux: true}},
	})
	if err := e.resolveConflicts(ctx, conflictRep, req.OverwriteDocker, req.OverwritePort, autoStart, &res); err != nil {
		return res, err
	}
	sharedPort := e.isTCPPortSharedOrBusy(port)

	certHost := strings.TrimSpace(req.SharedCertHost)
	if certHost == "" {
		certHost = sni
	}
	var certDirName string
	isCAIssued := false
	if matched, ok := e.matchStoredCert(certHost); ok {
		certDirName = matched.CertSubdir
		sans := matched.Candidate.SANs
		if len(sans) == 0 && matched.CertPath != "" {
			sans = netutil.ExtractCertSANsFile(matched.CertPath)
		}
		coversSNI, _, _ := netutil.CertMatchesHost(matched.Candidate.Domain, sans, sni)
		isCAIssued = matched.CATrusted && coversSNI
		res.Stages = append(res.Stages, StageReport{
			Stage:   "tls-cert",
			Status:  "done",
			Message: fmt.Sprintf("Resolved TLS certificate %s (%s) for %s", matched.Candidate.Domain, matched.MatchedPattern, certHost),
		})
	} else {
		certPath, keyPath, createdSelfSigned, notAfter, certErr := netutil.EnsureSelfSignedCert(e.orch.Config().CertsDir(), certHost)
		if certErr != nil {
			return res, fmt.Errorf("prepare tls cert: %w", certErr)
		}
		certDirName = netutil.SanitizeHostDir(certHost)
		if createdSelfSigned {
			_ = e.store.UpsertCertificate(model.Certificate{
				ID:        "cert-" + config.RandomHex(4),
				Domain:    certHost,
				SANs:      []string{netutil.NormalizeDomain(certHost)},
				Provider:  "self-signed",
				CertPath:  certPath,
				KeyPath:   keyPath,
				NotAfter:  notAfter,
				AutoRenew: false,
			})
			res.Stages = append(res.Stages, StageReport{
				Stage:   "tls-cert",
				Status:  "done",
				Message: "Prepared self-signed ECDSA TLS certificate for VLESS+Vision+TLS (" + certHost + "); upgrade to ACME/custom cert in TLS Manager for production",
			})
		}
	}
	selfSigned := !isCAIssued

	const internalPort = 8443
	fallbackDest := "umbramux-" + portmgr.MidNginxInstanceID + ":80"
	xrayCfg := map[string]any{
		"log": map[string]any{"loglevel": "warning"},
		"inbounds": []map[string]any{
			{
				"tag":      "vvt-vless-vision-tls-in",
				"port":     internalPort,
				"protocol": "vless",
				"settings": map[string]any{
					"clients": []map[string]any{
						{"id": uuid, "flow": "xtls-rprx-vision"},
					},
					"decryption": "none",
					"fallbacks": []map[string]any{
						{"dest": fallbackDest, "xver": 0},
					},
				},
				"streamSettings": map[string]any{
					"network":  "tcp",
					"security": "tls",
					"tlsSettings": map[string]any{
						"alpn":       []string{"h2", "http/1.1"},
						"minVersion": "1.2",
						"certificates": []map[string]any{
							{
								"certificateFile": fmt.Sprintf("/etc/umbramux/certs/%s/fullchain.pem", certDirName),
								"keyFile":         fmt.Sprintf("/etc/umbramux/certs/%s/privkey.pem", certDirName),
							},
						},
					},
				},
			},
		},
		"outbounds": []map[string]any{
			{"protocol": "freedom", "tag": "direct"},
			{"protocol": "blackhole", "tag": "block"},
		},
	}
	if blockCNEnabled(req.BlockCN) {
		xrayCfg["routing"] = xrayBlockCNRouting()
	}
	rawCfg, _ := json.MarshalIndent(xrayCfg, "", "  ")

	if e.portMgr != nil {
		if _, mErr := e.portMgr.EnsureMidNginx(ctx, autoStart); mErr != nil {
			res.Stages = append(res.Stages, StageReport{
				Stage:   "mid-nginx",
				Status:  "failed",
				Message: "Could not initialize mid-nginx fallback container: " + mErr.Error(),
			})
		} else {
			res.Stages = append(res.Stages, StageReport{
				Stage:   "mid-nginx",
				Status:  "done",
				Message: "Ensured independent Middle-Layer Nginx (umbramux-mid-nginx:80) for VVT fallback",
			})
		}
	}

	ports := []model.PortMapping{{HostPort: port, ContainerPort: internalPort, Protocol: "tcp"}}
	if sharedPort {
		ports = []model.PortMapping{}
	}

	vvtInst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:           pickInstanceName(req.NodeName, "vvt-xray"),
		ModuleID:       "xray",
		PinnedTag:      strings.TrimSpace(req.PinnedTag),
		ServerID:       req.ServerID,
		InternalPort:   internalPort,
		TLSCertDomain:  certHost,
		FallbackTarget: fallbackDest,
		Ports:          ports,
		Files:          map[string]string{"config.json": string(rawCfg) + "\n"},
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, vvtInst)

	route := model.SNIRoute{
		ID:             "sni-" + config.RandomHex(4),
		Domain:         sni,
		Port:           port,
		TargetType:     "instance",
		Target:         vvtInst.ID,
		FallbackTarget: fallbackDest,
		Enabled:        true,
	}
	_ = e.store.UpsertSNIRoute(route)
	res.SNIRoutes = append(res.SNIRoutes, route)

	extra := map[string]string{}
	if selfSigned {
		extra["insecure"] = "1"
	}
	vlessNode := model.ProxyNode{
		ID:          "node-" + config.RandomHex(4),
		InstanceID:  vvtInst.ID,
		Tag:         "UMX-VVT-" + sni,
		Protocol:    "vless",
		Address:     domain,
		Port:        port,
		UUID:        uuid,
		Flow:        "xtls-rprx-vision",
		Network:     "tcp",
		Security:    "tls",
		SNI:         sni,
		Fingerprint: "chrome",
		ALPN:        []string{"h2", "http/1.1"},
		Extra:       extra,
	}
	_ = e.store.UpsertNode(vlessNode)
	res.Nodes = append(res.Nodes, vlessNode)

	res.Stages = append(res.Stages, StageReport{
		Stage:   "scaffold",
		Status:  "done",
		Message: fmt.Sprintf("Provisioned genuine VVT stack (%s: VLESS+Vision+TLS, fallback -> %s)", vvtInst.ID, fallbackDest),
	})
	e.maybeStart(ctx, autoStart, vvtInst.ID, &res)

	if sharedPort && e.portMgr != nil {
		pr := model.PortRule{
			Name:       "vvt-" + sni,
			Enabled:    true,
			SNI:        sni,
			CertDomain: certHost,
			TargetType: "instance",
			Target:     vvtInst.ID,
		}
		if _, err := e.portMgr.EnsureManagedPortRule(ctx, port, "tcp", pr, autoStart); err != nil {
			_ = e.orch.Remove(ctx, vvtInst.ID, true)
			return res, fmt.Errorf("outer port binding on %d/tcp failed (rolled back %s): %w", port, vvtInst.ID, err)
		}
		res.PortRules = append(res.PortRules, pr)
		res.Stages = append(res.Stages, StageReport{
			Stage:   "outer-port-bind",
			Status:  "done",
			Message: fmt.Sprintf("Bound SNI %s -> %s (127.0.0.1:%d) on Host Outer Port Manager %d/tcp (coexists cleanly with VVR)", sni, vvtInst.ID, vvtInst.LoopbackPort, port),
		})
	}

	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) findBypassSNIConflict(port int, sni string) string {
	sni = netutil.NormalizeDomain(sni)
	if sni == "" {
		return ""
	}
	nodes := e.store.ListNodes()
	for _, existing := range e.store.ListInstances() {
		if !existing.Enabled || existing.ID == portmgr.GatewayInstanceID {
			continue
		}
		holdsPort := false
		for _, pm := range existing.Ports {
			if pm.HostPort == port && (pm.Protocol == "" || pm.Protocol == "tcp" || pm.Protocol == "tcp+udp") {
				holdsPort = true
				break
			}
		}
		if !holdsPort {
			continue
		}
		hasNodeSNI := false
		for _, n := range nodes {
			if n.InstanceID == existing.ID && strings.TrimSpace(n.SNI) != "" {
				hasNodeSNI = true
				ns := netutil.NormalizeDomain(n.SNI)
				if ns == sni || netutil.CertPatternCoversHost(ns, sni) || netutil.CertPatternCoversHost(sni, ns) {
					return existing.ID
				}
			}
		}
		if !hasNodeSNI {
			cd := netutil.NormalizeDomain(existing.TLSCertDomain)
			if cd != "" && !netutil.IsWildcardDomain(cd) && (cd == sni || netutil.CertPatternCoversHost(sni, cd)) {
				return existing.ID
			}
		}
	}
	return ""
}

func (e *Engine) isTCPPortSharedOrBusy(port int) bool {
	if e.portMgr != nil {
		if pol, ok := e.store.GetPortPolicy(port, "tcp"); ok && !model.IsDirectPortMode(pol.Mode) {
			return true
		}
	}
	for _, inst := range e.store.ListInstances() {
		if !inst.Enabled || inst.ID == portmgr.GatewayInstanceID {
			continue
		}
		for _, pm := range inst.Ports {
			if pm.HostPort == port && (pm.Protocol == "" || pm.Protocol == "tcp" || pm.Protocol == "tcp+udp") {
				return true
			}
		}
	}
	return false
}

func (e *Engine) applyWeb2(ctx context.Context, req model.RecipeDeployRequest, autoStart bool, res DeployResult) (DeployResult, error) {
	domain := req.Domain
	if domain == "" {
		domain = "localhost"
	}
	port := req.Port
	if port <= 0 {
		port = 80
	}
	conflictRep := e.preflightTarget(conflictTarget{
		InstanceName: strings.TrimSpace(req.NodeName),
		Ports:        []portCheckSpec{{Port: port, Protocol: "tcp"}},
	})
	if err := e.resolveConflicts(ctx, conflictRep, req.OverwriteDocker, req.OverwritePort, autoStart, &res); err != nil {
		return res, err
	}
	webInst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:     "web2-site-" + config.RandomHex(2),
		ModuleID: "camouflage-static",
		ServerID: req.ServerID,
		Ports:    []model.PortMapping{{HostPort: port, ContainerPort: 80, Protocol: "tcp"}},
	})
	if err != nil {
		return res, err
	}

	redisInst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:         "web2-redis-" + config.RandomHex(2),
		ModuleID:     "redis",
		ServerID:     req.ServerID,
		InternalPort: 6379,
		Ports:        []model.PortMapping{},
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, webInst, redisInst)
	route := model.SNIRoute{
		ID:         "sni-" + config.RandomHex(4),
		Domain:     domain,
		Port:       port,
		TargetType: "instance",
		Target:     webInst.ID,
		Enabled:    true,
	}
	_ = e.store.UpsertSNIRoute(route)
	res.SNIRoutes = append(res.SNIRoutes, route)
	res.Stages = append(res.Stages, StageReport{
		Stage:   "scaffold",
		Status:  "done",
		Message: fmt.Sprintf("Provisioned Web2 stack (%s + %s) for %s", webInst.ID, redisInst.ID, domain),
	})

	e.maybeStart(ctx, autoStart, webInst.ID, &res)
	e.maybeStart(ctx, autoStart, redisInst.ID, &res)
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) refreshResultInstances(res *DeployResult) {
	for i := range res.Instances {
		if fresh, ok := e.store.GetInstance(res.Instances[i].ID); ok {
			res.Instances[i] = fresh
		}
	}
}

func (e *Engine) maybeStart(ctx context.Context, autoStart bool, instID string, res *DeployResult) {
	if !autoStart {
		res.Stages = append(res.Stages, StageReport{
			Stage:   "deploy:" + instID,
			Status:  "skipped",
			Message: "Auto-start disabled; run `umbramux stack start " + instID + "` to launch container.",
		})
		return
	}
	if _, err := e.orch.Start(ctx, instID); err != nil {
		res.Stages = append(res.Stages, StageReport{
			Stage:   "deploy:" + instID,
			Status:  "failed",
			Message: err.Error(),
		})
		return
	}
	res.Stages = append(res.Stages, StageReport{
		Stage:   "deploy:" + instID,
		Status:  "done",
		Message: "Container started via Docker Compose",
	})
}

func GenerateX25519KeyPair() (privateKey, publicKey string, err error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	privB64 := base64.RawURLEncoding.EncodeToString(priv.Bytes())
	pubB64 := base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes())
	return privB64, pubB64, nil
}
