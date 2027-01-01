package appstore

import (
	"encoding/json"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/config"
)

type CatalogAppEntry struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Category    string   `json:"category,omitempty"`
	Summary     string   `json:"summary,omitempty"`
	Icon        string   `json:"icon,omitempty"`
	SourceID    string   `json:"source_id"`
	SourceName  string   `json:"source_name,omitempty"`
	Format      string   `json:"format,omitempty"`
	ComposeURL  string   `json:"compose_url,omitempty"`
	ComposeYAML string   `json:"compose_yaml,omitempty"`
	Homepage    string   `json:"homepage,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

var (
	envDefaultRe     = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::-([^}]*))?\}`)
	unbracedEnvRe    = regexp.MustCompile(`\$(AppID|PUID|PGID|TZ)\b`)
	casaAppDataRelRe = regexp.MustCompile(`/DATA/AppData/(?:\$\{?AppID\}?|[A-Za-z0-9_.-]+)`)
	dbServiceNames   = map[string]bool{
		"db": true, "database": true, "mysql": true, "mariadb": true,
		"postgres": true, "postgresql": true, "pg": true, "redis": true,
		"valkey": true, "memcached": true, "mongo": true, "mongodb": true,
	}
	nonHTTPPorts = map[int]bool{
		22: true, 53: true, 1688: true, 3306: true, 5432: true, 6379: true, 27017: true,
	}
)

func ParseComposeAppManifest(rawYAML, fallbackID, sourceID, homepage string) (AppManifest, ComposeRiskReport) {
	rep := ScanComposeYAML(rawYAML)
	text := strings.ReplaceAll(rawYAML, "\r\n", "\n")

	id := normalizeSourceID(fallbackID)
	var (
		topSection   string
		casaKey      string
		casaIndent   = -1
		curSubKey    string
		subKeyIndent = -1
		title        string
		tagline      string
		description  string
		category     string
		icon         string
		scheme       string
		indexPath    string
		casaMain     string
		portMap      int
		projectName  string
	)
	envDefaults := map[string]string{}
	envOrder := []string{}
	svcPorts := map[string][]int{}
	var curSvc string
	svcIndent := -1
	addEnvDefault := func(k, def string) {
		k = strings.TrimSpace(k)
		if !isValidEnvKey(k) {
			return
		}
		if _, exists := envDefaults[k]; !exists {
			envOrder = append(envOrder, k)
			envDefaults[k] = def
		} else if envDefaults[k] == "" && def != "" {
			envDefaults[k] = def
		}
	}

	for _, rawLine := range strings.Split(text, "\n") {
		line := stripYAMLComment(rawLine)
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		for _, m := range envDefaultRe.FindAllStringSubmatch(line, -1) {
			if len(m) >= 2 {
				def := ""
				if len(m) >= 3 {
					def = strings.TrimSpace(m[2])
				}
				addEnvDefault(m[1], def)
			}
		}
		for _, m := range unbracedEnvRe.FindAllStringSubmatch(line, -1) {
			if len(m) >= 2 {
				switch m[1] {
				case "PUID", "PGID":
					addEnvDefault(m[1], "1000")
				case "TZ":
					addEnvDefault(m[1], "Etc/UTC")
				default:
					addEnvDefault(m[1], "")
				}
			}
		}

		indent := countLeadingSpaces(rawLine)
		if indent == 0 {
			topSection = extractYAMLKey(trimmed)
			casaKey = ""
			casaIndent = -1
			curSubKey = ""
			subKeyIndent = -1
			curSvc = ""
			svcIndent = -1
			if topSection == "name" {
				_, v, _ := strings.Cut(trimmed, ":")
				projectName = cleanYAMLScalar(v)
			}
			continue
		}

		if topSection == "services" {
			if (svcIndent == -1 || indent == svcIndent) && !strings.HasPrefix(trimmed, "-") && strings.Contains(trimmed, ":") {
				k := extractYAMLKey(trimmed)
				if k != "" && k != "x-casaos" {
					svcIndent = indent
					curSvc = k
					curSubKey = ""
					subKeyIndent = -1
					continue
				}
			}
			if curSubKey != "" && indent <= subKeyIndent && !strings.HasPrefix(trimmed, "-") {
				curSubKey = ""
				subKeyIndent = -1
			}
			if curSubKey == "ports" && (indent > subKeyIndent || (indent == subKeyIndent && strings.HasPrefix(trimmed, "-"))) {
				if strings.HasPrefix(trimmed, "-") && curSvc != "" {
					item := cleanYAMLScalar(strings.TrimPrefix(trimmed, "-"))
					base, _, _ := strings.Cut(item, "/")
					parts := strings.Split(base, ":")
					if len(parts) > 0 {
						if cp := parsePortDigits(parts[len(parts)-1]); cp > 0 {
							svcPorts[curSvc] = append(svcPorts[curSvc], cp)
						}
					}
				}
				continue
			}
			if curSubKey == "environment" && (indent > subKeyIndent || (indent == subKeyIndent && strings.HasPrefix(trimmed, "-"))) {
				if strings.HasPrefix(trimmed, "-") {
					item := cleanYAMLScalar(strings.TrimPrefix(trimmed, "-"))
					k, v, hasEq := strings.Cut(item, "=")
					k = strings.TrimSpace(k)
					if hasEq {
						addEnvDefault(k, cleanYAMLScalar(v))
					} else {
						addEnvDefault(k, "")
					}
				} else if k, v, ok := strings.Cut(trimmed, ":"); ok {
					addEnvDefault(strings.TrimSpace(k), cleanYAMLScalar(v))
				}
				continue
			}
			if !strings.HasPrefix(trimmed, "-") {
				k, v, ok := strings.Cut(trimmed, ":")
				lk := strings.ToLower(strings.TrimSpace(k))
				if ok && (lk == "environment" || lk == "ports") && cleanYAMLScalar(v) == "" {
					curSubKey = lk
					subKeyIndent = indent
				}
			}
		}

		if topSection == "x-casaos" {
			if casaKey != "" && indent <= casaIndent {
				casaKey = ""
				casaIndent = -1
			}
			if casaKey != "" && indent > casaIndent {
				k, v, ok := strings.Cut(trimmed, ":")
				if ok {
					lk := strings.ToLower(strings.TrimSpace(k))
					val := cleanYAMLScalar(v)
					if val != "" && (lk == "en_us" || lk == "en" || lk == "default") {
						switch casaKey {
						case "title":
							title = val
						case "tagline":
							tagline = val
						case "description":
							description = val
						}
					}
				}
				continue
			}
			k, v, ok := strings.Cut(trimmed, ":")
			if !ok {
				continue
			}
			lk := strings.ToLower(strings.TrimSpace(k))
			val := cleanYAMLScalar(v)
			switch lk {
			case "title":
				if val != "" {
					title = val
				} else {
					casaKey = "title"
					casaIndent = indent
				}
			case "tagline":
				if val != "" {
					tagline = val
				} else {
					casaKey = "tagline"
					casaIndent = indent
				}
			case "description":
				if val != "" {
					description = val
				} else {
					casaKey = "description"
					casaIndent = indent
				}
			case "category":
				if val != "" {
					category = val
				}
			case "icon":
				if val != "" {
					icon = val
				}
			case "scheme":
				if val != "" {
					scheme = strings.ToLower(val)
				}
			case "index":
				if val != "" {
					indexPath = val
				}
			case "main":
				if val != "" {
					casaMain = val
				}
			case "port_map":
				if p, err := strconv.Atoi(val); err == nil && p > 0 && p <= 65535 {
					portMap = p
				}
			}
		}
	}

	if id == "" {
		id = normalizeSourceID(projectName)
	}
	if id == "" && len(rep.Services) > 0 {
		id = normalizeSourceID(rep.Services[0])
	}
	if id == "" {
		id = "custom-app"
	}
	name := title
	if name == "" {
		if projectName != "" {
			name = projectName
		} else {
			name = id
		}
	}
	summary := tagline
	if summary == "" {
		summary = description
	}
	if summary == "" {
		summary = "Third-party Docker Compose application."
	}
	if category == "" {
		category = "Community"
	}
	if scheme != "http" && scheme != "https" {
		scheme = "http"
	}
	if indexPath == "" {
		indexPath = "/"
	} else if !strings.HasPrefix(indexPath, "/") {
		indexPath = "/" + indexPath
	}

	ports := extractPortSpecs(rep.ExposedPorts, portMap, indexPath, scheme)
	webPort := portMap
	if webPort == 0 {
		for _, ps := range ports {
			if ps.WebUI && ps.ContainerPort > 0 {
				webPort = ps.ContainerPort
				break
			}
		}
	}
	if webPort == 0 && len(ports) > 0 && !nonHTTPPorts[ports[0].ContainerPort] {
		webPort = ports[0].ContainerPort
	}
	supports443 := webPort > 0 && !nonHTTPPorts[webPort]

	for _, k := range rep.EnvVars {
		addEnvDefault(k, "")
	}
	sort.Strings(envOrder)
	envVars := make([]AppEnvVar, 0, len(envOrder))
	for _, k := range envOrder {
		envVars = append(envVars, AppEnvVar{
			Key:     k,
			Label:   k,
			Default: envDefaults[k],
			Secret:  looksLikeSecretKey(k),
		})
	}

	primaryImage := ""
	if len(rep.Images) > 0 {
		primaryImage = rep.Images[0]
	}

	primaryService := selectPrimaryService(rep.Services, casaMain, svcPorts)

	manifest := AppManifest{
		Schema:          SchemaVersion,
		ID:              id,
		Name:            name,
		Category:        category,
		Summary:         summary,
		Icon:            icon,
		SourceID:        strings.TrimSpace(sourceID),
		OfficialBuiltin: false,
		Edition:         config.EditionFull,
		Homepage:        sanitizeHTTPURL(homepage),
		Image:           primaryImage,
		PrimaryService:  primaryService,
		ComposeYAML:     rawYAML,
		WebUIPort:       webPort,
		WebUIPath:       indexPath,
		WebUIScheme:     scheme,
		Supports443:     supports443,
		EnvVars:         envVars,
		Ports:           ports,
	}
	return manifest, rep
}

func selectPrimaryService(services []string, casaMain string, svcPorts map[string][]int) string {
	if len(services) == 0 {
		return ""
	}
	if casaMain != "" {
		for _, s := range services {
			if strings.EqualFold(s, casaMain) {
				return s
			}
		}
	}
	for _, s := range services {
		if dbServiceNames[strings.ToLower(s)] {
			continue
		}
		for _, p := range svcPorts[s] {
			if p > 0 && !nonHTTPPorts[p] {
				return s
			}
		}
	}
	for _, s := range services {
		if !dbServiceNames[strings.ToLower(s)] {
			return s
		}
	}
	return services[0]
}

func RelocateCasaOSAppData(rawYAML string) (string, bool) {
	if !strings.Contains(rawYAML, "/DATA/AppData/") {
		return rawYAML, false
	}
	updated := casaAppDataRelRe.ReplaceAllString(rawYAML, "./data")
	return updated, updated != rawYAML
}

func extractPortSpecs(exposed []string, portMap int, indexPath, scheme string) []AppPortSpec {
	out := make([]AppPortSpec, 0, len(exposed))
	seen := map[int]bool{}
	for _, item := range exposed {
		base, proto, _ := strings.Cut(strings.TrimSpace(item), "/")
		proto = strings.ToLower(strings.TrimSpace(proto))
		if proto == "" {
			proto = "tcp"
		}
		parts := strings.Split(base, ":")
		var hostP, contP int
		switch len(parts) {
		case 1:
			contP = parsePortDigits(parts[0])
		case 2:
			hostP = parsePortDigits(parts[0])
			contP = parsePortDigits(parts[1])
		default:
			hostP = parsePortDigits(parts[len(parts)-2])
			contP = parsePortDigits(parts[len(parts)-1])
		}
		if contP <= 0 || contP > 65535 || seen[contP] {
			continue
		}
		seen[contP] = true
		isWeb := (portMap > 0 && (hostP == portMap || contP == portMap)) || (portMap == 0 && proto == "tcp" && !nonHTTPPorts[contP] && len(out) == 0)
		out = append(out, AppPortSpec{
			ContainerPort:   contP,
			DefaultHostPort: hostP,
			Protocol:        proto,
			WebUI:           isWeb,
			Path:            indexPath,
			Scheme:          scheme,
		})
	}
	return out
}

func parsePortDigits(s string) int {
	clean := strings.TrimSpace(s)
	if idx := strings.Index(clean, "-"); idx > 0 {
		clean = clean[:idx]
	}
	n, err := strconv.Atoi(clean)
	if err != nil || n < 1 || n > 65535 {
		return 0
	}
	return n
}

func looksLikeSecretKey(k string) bool {
	u := strings.ToUpper(k)
	for _, sub := range []string{"PASS", "SECRET", "TOKEN", "API_KEY", "PRIVATE_KEY", "JWT"} {
		if strings.Contains(u, sub) {
			return true
		}
	}
	return false
}

func ParseCatalogJSON(raw []byte, src config.AppStoreSource) ([]CatalogAppEntry, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil, nil
	}
	var wrapped struct {
		Schema string            `json:"schema"`
		Apps   []CatalogAppEntry `json:"apps"`
	}
	if err := json.Unmarshal([]byte(trimmed), &wrapped); err == nil && len(wrapped.Apps) > 0 {
		return normalizeCatalogEntries(wrapped.Apps, src), nil
	}
	var list []CatalogAppEntry
	if err := json.Unmarshal([]byte(trimmed), &list); err != nil {
		return nil, err
	}
	return normalizeCatalogEntries(list, src), nil
}

func normalizeCatalogEntries(in []CatalogAppEntry, src config.AppStoreSource) []CatalogAppEntry {
	out := make([]CatalogAppEntry, 0, len(in))
	seen := map[string]bool{}
	for _, item := range in {
		id := normalizeSourceID(item.ID)
		if id == "" {
			id = normalizeSourceID(item.Name)
		}
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		item.ID = id
		if strings.TrimSpace(item.Name) == "" {
			item.Name = id
		}
		if strings.TrimSpace(item.Category) == "" {
			item.Category = "Community"
		}
		item.SourceID = src.ID
		item.SourceName = src.Name
		item.Homepage = sanitizeHTTPURL(item.Homepage)
		if item.Format == "" {
			item.Format = src.Format
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func sanitizeHTTPURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	if (scheme != "http" && scheme != "https") || strings.TrimSpace(u.Host) == "" {
		return ""
	}
	return u.String()
}
