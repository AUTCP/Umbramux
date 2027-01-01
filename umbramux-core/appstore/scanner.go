package appstore

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

type ComposeRiskFinding struct {
	Severity    string `json:"severity"`
	Code        string `json:"code"`
	Service     string `json:"service,omitempty"`
	Field       string `json:"field"`
	Detail      string `json:"detail"`
	Remediation string `json:"remediation,omitempty"`
}

type ComposeRiskReport struct {
	Valid               bool                 `json:"valid"`
	RiskScore           int                  `json:"risk_score"`
	RiskLevel           string               `json:"risk_level"`
	HasCritical         bool                 `json:"has_critical"`
	RequiresExplicitAck bool                 `json:"requires_explicit_ack"`
	StrictScanBlocked   bool                 `json:"strict_scan_blocked,omitempty"`
	HasCasaOSMeta       bool                 `json:"has_casaos_meta"`
	Services            []string             `json:"services,omitempty"`
	Images              []string             `json:"images,omitempty"`
	ExposedPorts        []string             `json:"exposed_ports,omitempty"`
	EnvVars             []string             `json:"env_vars,omitempty"`
	Findings            []ComposeRiskFinding `json:"findings,omitempty"`
	Summary             string               `json:"summary"`
}

var (
	envPlaceholderRe = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?:[:?+-][^}]*)?\}`)
	dangerousCaps    = map[string]bool{
		"ALL":          true,
		"SYS_ADMIN":    true,
		"SYS_PTRACE":   true,
		"SYS_MODULE":   true,
		"NET_ADMIN":    true,
		"SYS_RAWIO":    true,
		"DAC_OVERRIDE": true,
		"SYS_CHROOT":   true,
		"MKNOD":        true,
	}
	criticalHostPrefixes = []string{
		"/etc", "/root", "/proc", "/sys", "/boot", "/dev", "/lib/modules", "/usr/bin", "/bin", "/sbin",
	}
	broadHostPrefixes = []string{
		"/var", "/usr", "/home", "/run",
	}
)

func ScanComposeYAML(rawYAML string) ComposeRiskReport {
	text := strings.ReplaceAll(rawYAML, "\r\n", "\n")
	if strings.TrimSpace(text) == "" {
		return ComposeRiskReport{
			Valid:     false,
			RiskLevel: "invalid",
			Summary:   "Compose YAML is empty.",
		}
	}

	rep := ComposeRiskReport{
		Valid: true,
	}
	seenServices := map[string]bool{}
	seenImages := map[string]bool{}
	seenPorts := map[string]bool{}
	seenEnv := map[string]bool{}
	seenFinding := map[string]bool{}

	score := 0
	criticalCount := 0
	highCount := 0
	mediumCount := 0

	addFinding := func(sev, code, svc, field, detail, remediation string, weight int) {
		dedup := code + "|" + svc + "|" + detail
		if seenFinding[dedup] {
			return
		}
		seenFinding[dedup] = true
		rep.Findings = append(rep.Findings, ComposeRiskFinding{
			Severity:    sev,
			Code:        code,
			Service:     svc,
			Field:       field,
			Detail:      detail,
			Remediation: remediation,
		})
		score += weight
		switch sev {
		case "critical":
			criticalCount++
		case "high":
			highCount++
		case "medium":
			mediumCount++
		}
	}

	var (
		topSection   string
		curService   string
		svcIndent    = -1
		curSubKey    string
		subKeyIndent = -1
	)

	for _, rawLine := range strings.Split(text, "\n") {
		lineNoComment := stripYAMLComment(rawLine)
		trimmed := strings.TrimSpace(lineNoComment)
		if trimmed == "" {
			continue
		}

		for _, m := range envPlaceholderRe.FindAllStringSubmatch(lineNoComment, -1) {
			if len(m) > 1 && m[1] != "" {
				seenEnv[m[1]] = true
			}
		}

		indent := countLeadingSpaces(rawLine)

		if indent == 0 {
			curService = ""
			svcIndent = -1
			curSubKey = ""
			subKeyIndent = -1
			key := extractYAMLKey(trimmed)
			topSection = key
			if key == "x-casaos" {
				rep.HasCasaOSMeta = true
			}
			continue
		}

		if topSection != "services" {
			continue
		}

		if svcIndent == -1 || indent == svcIndent {
			if !strings.HasPrefix(trimmed, "-") && strings.Contains(trimmed, ":") {
				k := extractYAMLKey(trimmed)
				if k != "" && k != "x-casaos" {
					svcIndent = indent
					curService = k
					curSubKey = ""
					subKeyIndent = -1
					if !seenServices[k] {
						seenServices[k] = true
						rep.Services = append(rep.Services, k)
					}
					continue
				}
			}
		}

		if curService == "" {
			continue
		}

		if indent <= svcIndent {
			curSubKey = ""
			subKeyIndent = -1
		}

		if curSubKey != "" && indent <= subKeyIndent && !strings.HasPrefix(trimmed, "-") {
			curSubKey = ""
			subKeyIndent = -1
		}

		if curSubKey != "" && (indent > subKeyIndent || (indent == subKeyIndent && strings.HasPrefix(trimmed, "-"))) {
			switch curSubKey {
			case "volumes":
				if strings.HasPrefix(trimmed, "-") {
					item := strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
					if strings.HasPrefix(strings.ToLower(item), "source:") {
						val := cleanYAMLScalar(item[len("source:"):])
						inspectHostPath(val, curService, "volumes.source", addFinding)
					} else {
						inspectVolumeMount(cleanYAMLScalar(item), curService, addFinding)
					}
				} else if strings.HasPrefix(strings.ToLower(trimmed), "source:") {
					val := cleanYAMLScalar(trimmed[len("source:"):])
					inspectHostPath(val, curService, "volumes.source", addFinding)
				}
			case "ports":
				if strings.HasPrefix(trimmed, "-") {
					item := strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
					if strings.HasPrefix(strings.ToLower(item), "published:") {
						val := cleanYAMLScalar(item[len("published:"):])
						if val != "" && !seenPorts[val] {
							seenPorts[val] = true
							rep.ExposedPorts = append(rep.ExposedPorts, val)
						}
						inspectPortBinding(val+":0", curService, addFinding)
					} else {
						val := cleanYAMLScalar(item)
						if val != "" && !seenPorts[val] {
							seenPorts[val] = true
							rep.ExposedPorts = append(rep.ExposedPorts, val)
						}
						inspectPortBinding(val, curService, addFinding)
					}
				} else if strings.HasPrefix(strings.ToLower(trimmed), "published:") {
					val := cleanYAMLScalar(trimmed[len("published:"):])
					if val != "" && !seenPorts[val] {
						seenPorts[val] = true
						rep.ExposedPorts = append(rep.ExposedPorts, val)
					}
					inspectPortBinding(val+":0", curService, addFinding)
				}
			case "cap_add":
				if strings.HasPrefix(trimmed, "-") {
					capName := strings.ToUpper(cleanYAMLScalar(strings.TrimPrefix(trimmed, "-")))
					inspectCapability(capName, curService, addFinding)
				}
			case "devices":
				if strings.HasPrefix(trimmed, "-") {
					dev := cleanYAMLScalar(strings.TrimPrefix(trimmed, "-"))
					if dev != "" {
						addFinding("medium", "RAW_DEVICE_ACCESS", curService, "devices",
							fmt.Sprintf("Maps raw host device %q into container.", dev),
							"Remove device mappings unless hardware passthrough is strictly required.", 15)
					}
				}
			case "security_opt":
				if strings.HasPrefix(trimmed, "-") {
					opt := strings.ToLower(cleanYAMLScalar(strings.TrimPrefix(trimmed, "-")))
					inspectSecurityOpt(opt, curService, addFinding)
				}
			case "environment":
				if strings.HasPrefix(trimmed, "-") {
					item := cleanYAMLScalar(strings.TrimPrefix(trimmed, "-"))
					k, _, _ := strings.Cut(item, "=")
					k = strings.TrimSpace(k)
					if isValidEnvKey(k) {
						seenEnv[k] = true
					}
				} else if k := extractYAMLKey(trimmed); isValidEnvKey(k) {
					seenEnv[k] = true
				}
			case "x-casaos":
				rep.HasCasaOSMeta = true
			}
			continue
		}

		if strings.HasPrefix(trimmed, "-") {
			continue
		}

		key, val, hasColon := strings.Cut(trimmed, ":")
		if !hasColon {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		valClean := cleanYAMLScalar(val)

		if key == "x-casaos" {
			rep.HasCasaOSMeta = true
			curSubKey = "x-casaos"
			subKeyIndent = indent
			continue
		}

		switch key {
		case "volumes", "ports", "cap_add", "devices", "security_opt", "environment":
			if valClean == "" {
				curSubKey = key
				subKeyIndent = indent
			} else if strings.HasPrefix(valClean, "[") && strings.HasSuffix(valClean, "]") {
				inner := strings.TrimSpace(valClean[1 : len(valClean)-1])
				for _, part := range strings.Split(inner, ",") {
					item := cleanYAMLScalar(part)
					if item == "" {
						continue
					}
					switch key {
					case "cap_add":
						inspectCapability(strings.ToUpper(item), curService, addFinding)
					case "security_opt":
						inspectSecurityOpt(strings.ToLower(item), curService, addFinding)
					case "volumes":
						inspectVolumeMount(item, curService, addFinding)
					case "ports":
						if !seenPorts[item] {
							seenPorts[item] = true
							rep.ExposedPorts = append(rep.ExposedPorts, item)
						}
						inspectPortBinding(item, curService, addFinding)
					case "devices":
						addFinding("medium", "RAW_DEVICE_ACCESS", curService, "devices",
							fmt.Sprintf("Maps raw host device %q into container.", item),
							"Remove device mappings unless hardware passthrough is strictly required.", 15)
					}
				}
			}
		case "privileged":
			if strings.EqualFold(valClean, "true") {
				addFinding("critical", "PRIVILEGED_MODE", curService, "privileged",
					"Container requests full host privileged mode (root escape equivalent).",
					"Avoid privileged containers from unreviewed sources or isolate in a dedicated VM.", 45)
			}
		case "network_mode":
			if strings.EqualFold(valClean, "host") {
				addFinding("high", "HOST_NETWORK_MODE", curService, "network_mode",
					"Uses host network stack, bypassing umbramux-net isolation and Outer Port Manager.",
					"Use umbramux-net bridge networking and bind public domains through Tab 04.", 25)
			}
		case "pid", "ipc", "uts", "userns_mode", "cgroup":
			if strings.EqualFold(valClean, "host") {
				addFinding("high", "HOST_NAMESPACE_SHARE", curService, key,
					fmt.Sprintf("Shares host %s namespace (%s: host).", key, key),
					"Remove host namespace sharing unless specifically required for low-level monitoring.", 25)
			}
		case "image":
			if valClean != "" {
				if !seenImages[valClean] {
					seenImages[valClean] = true
					rep.Images = append(rep.Images, valClean)
				}
				if !strings.Contains(valClean, "@sha256:") {
					lastSlash := strings.LastIndex(valClean, "/")
					lastColon := strings.LastIndex(valClean, ":")
					if lastColon <= lastSlash || strings.HasSuffix(strings.ToLower(valClean), ":latest") {
						addFinding("info", "UNPINNED_LATEST_IMAGE", curService, "image",
							fmt.Sprintf("Image %q uses an unpinned or :latest tag.", valClean),
							"Pin a specific image tag for reproducible deployments.", 2)
					}
				}
			}
		}
	}

	if len(rep.Services) == 0 {
		rep.Valid = false
		rep.RiskLevel = "invalid"
		rep.Summary = "No services detected under a top-level 'services:' block."
		return rep
	}

	for k := range seenEnv {
		rep.EnvVars = append(rep.EnvVars, k)
	}
	sort.Strings(rep.EnvVars)

	if score > 100 {
		score = 100
	}
	rep.RiskScore = score
	rep.HasCritical = criticalCount > 0
	switch {
	case criticalCount > 0 || score >= 75:
		rep.RiskLevel = "critical"
	case highCount > 0 || score >= 45:
		rep.RiskLevel = "high"
	case mediumCount > 0 || score >= 20:
		rep.RiskLevel = "medium"
	default:
		rep.RiskLevel = "low"
	}
	rep.RequiresExplicitAck = rep.RiskLevel == "high" || rep.RiskLevel == "critical"
	rep.Summary = fmt.Sprintf("Scanned %d service(s): %s risk (score %d/100; %d critical, %d high, %d medium finding(s)).",
		len(rep.Services), rep.RiskLevel, rep.RiskScore, criticalCount, highCount, mediumCount)
	return rep
}

func inspectVolumeMount(spec, svc string, addFinding func(string, string, string, string, string, string, int)) {
	if spec == "" {
		return
	}
	hostPart := spec
	if idx := strings.Index(spec, ":"); idx > 0 {
		hostPart = spec[:idx]
	}
	inspectHostPath(hostPart, svc, "volumes", addFinding)
}

func inspectHostPath(rawHostPath, svc, field string, addFinding func(string, string, string, string, string, string, int)) {
	p := strings.TrimSpace(rawHostPath)
	if p == "" {
		return
	}
	low := strings.ToLower(p)
	if strings.Contains(low, "docker.sock") || strings.Contains(low, "podman.sock") {
		addFinding("critical", "DOCKER_SOCK_MOUNT", svc, field,
			fmt.Sprintf("Mounts container runtime socket %q (grants full host root control).", p),
			"Never grant docker.sock access to unreviewed third-party applications.", 45)
		return
	}
	if low == "/opt/umbramux" || strings.HasPrefix(low, "/opt/umbramux/") || strings.Contains(low, "/opt/umbramux") ||
		low == "/etc/umbramux" || strings.HasPrefix(low, "/etc/umbramux/") {
		addFinding("critical", "UMBRAMUX_DATA_MOUNT", svc, field,
			fmt.Sprintf("Mounts Umbramux control-plane directory %q (exposes panel secrets and certs).", p),
			"Remove host mounts referencing /opt/umbramux.", 40)
		return
	}
	if p == "/" {
		addFinding("critical", "SENSITIVE_HOST_MOUNT", svc, field,
			"Mounts entire host root filesystem '/' into container.",
			"Restrict mounts to an isolated application data directory.", 40)
		return
	}
	if strings.HasPrefix(low, "/data/appdata/") {
		addFinding("info", "CASAOS_DATA_RELOCATE", svc, field,
			fmt.Sprintf("CasaOS host mount %q will be automatically relocated to isolated ./data inside the instance workspace.", p),
			"No action required; Umbramux isolates /DATA/AppData paths automatically on deploy.", 0)
		return
	}
	for _, pref := range criticalHostPrefixes {
		if low == pref || strings.HasPrefix(low, pref+"/") {
			addFinding("critical", "SENSITIVE_HOST_MOUNT", svc, field,
				fmt.Sprintf("Mounts sensitive host system path %q.", p),
				"Use an isolated workspace subdirectory instead of host system directories.", 35)
			return
		}
	}
	for _, pref := range broadHostPrefixes {
		if low == pref || strings.HasPrefix(low, pref+"/") {
			addFinding("high", "BROAD_HOST_MOUNT", svc, field,
				fmt.Sprintf("Mounts broad host directory %q.", p),
				"Narrow the mount to a dedicated app data path.", 20)
			return
		}
	}
}

func inspectPortBinding(spec, svc string, addFinding func(string, string, string, string, string, string, int)) {
	s := strings.TrimSpace(spec)
	if s == "" {
		return
	}
	sNoProto, _, _ := strings.Cut(s, "/")
	parts := strings.Split(sNoProto, ":")
	hostPort := ""
	if len(parts) == 2 {
		hostPort = strings.TrimSpace(parts[0])
	} else if len(parts) >= 3 {
		hostPort = strings.TrimSpace(parts[len(parts)-2])
	}
	if hostPort == "443" || hostPort == "80" {
		addFinding("medium", "PORT_CONFLICT_443_80", svc, "ports",
			fmt.Sprintf("Directly binds host port %s (%q), which conflicts with Umbramux Outer Port Manager / mid-nginx.", hostPort, spec),
			"Remove direct 80/443 host binding and expose the container through Tab 04 443 subdomain routing.", 15)
		return
	}
	addFinding("info", "DIRECT_HOST_PORT", svc, "ports",
		fmt.Sprintf("Publishes host port mapping %q directly on the host firewall.", spec),
		"Prefer internal umbramux-net with Tab 04 HTTPS routing when exposing web UIs.", 5)
}

func inspectCapability(capName, svc string, addFinding func(string, string, string, string, string, string, int)) {
	c := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(capName)), "CAP_")
	if c == "" {
		return
	}
	if dangerousCaps[c] {
		addFinding("high", "DANGEROUS_CAPABILITY", svc, "cap_add",
			fmt.Sprintf("Requests elevated Linux capability %s.", c),
			"Verify why this application requires elevated kernel capabilities before deploying.", 20)
		return
	}
	addFinding("medium", "EXTRA_CAPABILITY", svc, "cap_add",
		fmt.Sprintf("Requests additional Linux capability %s.", c),
		"Ensure this capability is expected for the application.", 8)
}

func inspectSecurityOpt(opt, svc string, addFinding func(string, string, string, string, string, string, int)) {
	if strings.Contains(opt, "seccomp:unconfined") || strings.Contains(opt, "seccomp=unconfined") ||
		strings.Contains(opt, "apparmor:unconfined") || strings.Contains(opt, "apparmor=unconfined") ||
		strings.Contains(opt, "label:disable") || strings.Contains(opt, "label=disable") {
		addFinding("high", "SECURITY_OPT_DISABLED", svc, "security_opt",
			fmt.Sprintf("Weakens container sandbox via security_opt %q.", opt),
			"Avoid disabling seccomp/AppArmor profiles on untrusted apps.", 25)
	}
}

func stripYAMLComment(line string) string {
	inSingle := false
	inDouble := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
		} else if ch == '"' && !inSingle {
			inDouble = !inDouble
		} else if ch == '#' && !inSingle && !inDouble {
			if i == 0 || line[i-1] == ' ' || line[i-1] == '\t' {
				return line[:i]
			}
		}
	}
	return line
}

func countLeadingSpaces(s string) int {
	n := 0
	for _, r := range s {
		if r == ' ' {
			n++
		} else if r == '\t' {
			n += 2
		} else {
			break
		}
	}
	return n
}

func extractYAMLKey(trimmed string) string {
	k, _, ok := strings.Cut(trimmed, ":")
	if !ok {
		return ""
	}
	return strings.Trim(strings.TrimSpace(k), "\"'")
}

func cleanYAMLScalar(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func isValidEnvKey(k string) bool {
	if k == "" || len(k) > 96 {
		return false
	}
	for i, r := range k {
		if i == 0 {
			if !((r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || r == '_') {
				return false
			}
		} else {
			if !((r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_') {
				return false
			}
		}
	}
	return true
}
