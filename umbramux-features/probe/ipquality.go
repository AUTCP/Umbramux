package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
)

type ProviderStatus struct {
	Provider string `json:"provider"`
	OK       bool   `json:"ok"`
	Detail   string `json:"detail"`
}

type BGPInfo struct {
	Prefix    string   `json:"prefix,omitempty"`
	OriginASN []string `json:"origin_asns,omitempty"`
	Visible   bool     `json:"visible"`
	Source    string   `json:"source"`
}

type IPQualityReport struct {
	IP                string           `json:"ip"`
	RegisteredCountry string           `json:"registered_country,omitempty"`
	UsageCountry      string           `json:"usage_country,omitempty"`
	UsageCity         string           `json:"usage_city,omitempty"`
	RIR               string           `json:"rir,omitempty"`
	IPOriginType      string           `json:"ip_origin_type"`
	ASN               string           `json:"asn,omitempty"`
	Organization      string           `json:"organization,omitempty"`
	CompanyType       string           `json:"company_type,omitempty"`
	ASNType           string           `json:"asn_type,omitempty"`
	ISPClassification string           `json:"isp_classification"`
	IsDatacenter      bool             `json:"is_datacenter"`
	IsProxyOrVPN      bool             `json:"is_proxy_or_vpn"`
	IsAbuser          bool             `json:"is_abuser"`
	RiskScore         int              `json:"risk_score"`
	RiskLevel         string           `json:"risk_level"`
	Verdict           string           `json:"verdict,omitempty"`
	BGP               BGPInfo          `json:"bgp"`
	Providers         []ProviderStatus `json:"providers"`
	Cached            bool             `json:"cached"`
	CachedUntil       string           `json:"cached_until,omitempty"`
	Disclaimer        string           `json:"disclaimer"`
	CheckedAt         string           `json:"checked_at"`
}

type ipQualityEndpoints struct {
	RDAPBase         string
	RDAPFallbackBase string
	RIPEStatBase     string
	IPAPIIsBase      string
	IPWhoIsBase      string
	IPInfoBase       string
	AbuseIPDBBase    string
}

func defaultIPQualityEndpoints() ipQualityEndpoints {
	return ipQualityEndpoints{
		RDAPBase:         "https://rdap.org/ip/",
		RDAPFallbackBase: "https://rdap.arin.net/registry/ip/",
		RIPEStatBase:     "https://stat.ripe.net/data/network-info/data.json?resource=",
		IPAPIIsBase:      "https://api.ipapi.is/?q=",
		IPWhoIsBase:      "https://ipwho.is/",
		IPInfoBase:       "https://ipinfo.io/",
		AbuseIPDBBase:    "https://api.abuseipdb.com/api/v2/check?maxAgeInDays=90&ipAddress=",
	}
}

const ipQualityCacheTTL = 24 * time.Hour

func EvaluateIPQuality(ctx context.Context, ip, cacheDir string, apiKeys map[string]string, forceRefresh bool, lang string) IPQualityReport {
	return evaluateIPQualityWithEndpoints(ctx, ip, cacheDir, apiKeys, forceRefresh, lang, defaultIPQualityEndpoints())
}

func evaluateIPQualityWithEndpoints(ctx context.Context, ip, cacheDir string, apiKeys map[string]string, forceRefresh bool, lang string, ep ipQualityEndpoints) IPQualityReport {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		ip = netutil.DetectPublicIP(ctx)
	}
	if ip == "" {
		return IPQualityReport{
			IPOriginType:      "unknown",
			ISPClassification: "unknown",
			RiskScore:         -1,
			RiskLevel:         "unknown",
			Verdict:           "unknown",
			Disclaimer:        Disclaimer(lang),
			CheckedAt:         time.Now().UTC().Format(time.RFC3339),
			Providers:         []ProviderStatus{{Provider: "public-ip", OK: false, Detail: "unable to detect public IP"}},
		}
	}
	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return IPQualityReport{
			IP:                ip,
			IPOriginType:      "unknown",
			ISPClassification: "unknown",
			RiskScore:         -1,
			RiskLevel:         "unknown",
			Verdict:           "unknown",
			Disclaimer:        Disclaimer(lang),
			CheckedAt:         time.Now().UTC().Format(time.RFC3339),
			Providers:         []ProviderStatus{{Provider: "input-validation", OK: false, Detail: fmt.Sprintf("invalid IP address %q", ip)}},
		}
	}
	ip = parsedIP.String()

	cachePath := ""
	if cacheDir != "" {
		cachePath = filepath.Join(cacheDir, "ip-quality-"+netutil.SanitizeHostDir(ip)+".json")
		if !forceRefresh {
			if cached, ok := readCachedIPQuality(cachePath, lang); ok {
				return cached
			}
		}
	}

	rep := IPQualityReport{
		IP:                ip,
		IPOriginType:      "unknown",
		ISPClassification: "unknown",
		RiskScore:         -1,
		RiskLevel:         "unknown",
		BGP:               BGPInfo{Source: "stat.ripe.net"},
		Disclaimer:        Disclaimer(lang),
		CheckedAt:         time.Now().UTC().Format(time.RFC3339),
	}

	client := &http.Client{Timeout: 5 * time.Second}
	rdapClient := &http.Client{Timeout: 8 * time.Second}
	var (
		mu            sync.Mutex
		wg            sync.WaitGroup
		rdapCountry   string
		rdapRIR       string
		ipapiCountry  string
		ipapiCity     string
		ipapiASN      string
		ipapiOrg      string
		ipapiCompType string
		ipapiASNType  string
		ipapiDC       bool
		ipapiProxy    bool
		ipapiAbuser   bool
		ipapiScore    = -1
		whoCountry    string
		whoCity       string
		whoASN        string
		whoOrg        string
		infoCountry   string
		infoCity      string
		infoASN       string
		infoOrg       string
		abuseScore    = -1
	)

	addStatus := func(name string, ok bool, detail string) {
		mu.Lock()
		rep.Providers = append(rep.Providers, ProviderStatus{Provider: name, OK: ok, Detail: detail})
		mu.Unlock()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		c, rir, err := fetchRDAP(ctx, rdapClient, ep.RDAPBase+ip)
		usedFallback := false
		if err != nil && strings.TrimSpace(ep.RDAPFallbackBase) != "" {
			if c2, rir2, err2 := fetchRDAP(ctx, rdapClient, ep.RDAPFallbackBase+ip); err2 == nil {
				c, rir, err = c2, rir2, nil
				usedFallback = true
			}
		}
		if err != nil {
			addStatus("rdap.org", false, "unavailable ("+err.Error()+")")
			return
		}
		mu.Lock()
		rdapCountry, rdapRIR = c, rir
		mu.Unlock()
		detail := fmt.Sprintf("country=%s rir=%s", c, rir)
		if usedFallback {
			detail += " (arin fallback)"
		}
		addStatus("rdap.org", true, detail)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		bgp, err := fetchRIPEStatBGP(ctx, client, ep.RIPEStatBase+ip)
		if err != nil {
			addStatus("stat.ripe.net", false, "unavailable ("+err.Error()+")")
			return
		}
		mu.Lock()
		rep.BGP = bgp
		mu.Unlock()
		addStatus("stat.ripe.net", true, fmt.Sprintf("prefix=%s asns=%s", bgp.Prefix, strings.Join(bgp.OriginASN, ",")))
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		u := ep.IPAPIIsBase + ip
		if k := strings.TrimSpace(apiKeys["ipapi_is"]); k != "" {
			u += "&key=" + url.QueryEscape(k)
		}
		d, err := fetchIPAPIIs(ctx, client, u)
		if err != nil {
			addStatus("ipapi.is", false, "unavailable ("+err.Error()+")")
			return
		}
		mu.Lock()
		ipapiCountry, ipapiCity = d.Country, d.City
		ipapiASN, ipapiOrg = d.ASN, d.Org
		ipapiCompType, ipapiASNType = d.CompanyType, d.ASNType
		ipapiDC, ipapiProxy, ipapiAbuser = d.IsDatacenter, d.IsProxyOrVPN, d.IsAbuser
		ipapiScore = d.RiskScore
		mu.Unlock()
		addStatus("ipapi.is", true, fmt.Sprintf("country=%s company=%s asn=%s dc=%v", d.Country, d.CompanyType, d.ASNType, d.IsDatacenter))
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		c, city, asn, org, err := fetchIPWhoIsBasic(ctx, client, ep.IPWhoIsBase+ip)
		if err != nil {
			addStatus("ipwho.is", false, "unavailable ("+err.Error()+")")
			return
		}
		mu.Lock()
		whoCountry, whoCity, whoASN, whoOrg = c, city, asn, org
		mu.Unlock()
		addStatus("ipwho.is", true, fmt.Sprintf("country=%s asn=%s", c, asn))
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		u := ep.IPInfoBase + ip + "/json"
		if k := strings.TrimSpace(apiKeys["ipinfo"]); k != "" {
			u += "?token=" + url.QueryEscape(k)
		}
		c, city, asn, org, err := fetchIPInfoBasic(ctx, client, u)
		if err != nil {
			addStatus("ipinfo.io", false, "unavailable ("+err.Error()+")")
			return
		}
		mu.Lock()
		infoCountry, infoCity, infoASN, infoOrg = c, city, asn, org
		mu.Unlock()
		addStatus("ipinfo.io", true, fmt.Sprintf("country=%s org=%s", c, org))
	}()

	if k := strings.TrimSpace(apiKeys["abuseipdb"]); k != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sc, err := fetchAbuseIPDB(ctx, client, ep.AbuseIPDBBase+ip, k)
			if err != nil {
				addStatus("abuseipdb", false, "unavailable ("+err.Error()+")")
				return
			}
			mu.Lock()
			abuseScore = sc
			mu.Unlock()
			addStatus("abuseipdb", true, fmt.Sprintf("abuse_confidence=%d", sc))
		}()
	}

	wg.Wait()

	rep.RegisteredCountry = strings.ToUpper(strings.TrimSpace(rdapCountry))
	rep.RIR = rdapRIR
	rep.UsageCountry = firstNonEmptyUpper(ipapiCountry, whoCountry, infoCountry)
	rep.UsageCity = firstNonEmpty(ipapiCity, whoCity, infoCity)
	rep.ASN = firstNonEmpty(ipapiASN, whoASN, infoASN)
	if rep.ASN == "" && len(rep.BGP.OriginASN) > 0 {
		rep.ASN = rep.BGP.OriginASN[0]
	}
	rep.Organization = firstNonEmpty(ipapiOrg, whoOrg, infoOrg)

	if rep.RegisteredCountry != "" && rep.UsageCountry != "" {
		if strings.EqualFold(rep.RegisteredCountry, rep.UsageCountry) {
			rep.IPOriginType = "native"
		} else {
			rep.IPOriginType = "broadcast"
		}
	}

	rep.CompanyType = strings.ToLower(strings.TrimSpace(ipapiCompType))
	rep.ASNType = strings.ToLower(strings.TrimSpace(ipapiASNType))
	rep.IsDatacenter = ipapiDC
	rep.IsProxyOrVPN = ipapiProxy
	rep.IsAbuser = ipapiAbuser

	switch {
	case rep.CompanyType == "isp" && rep.ASNType == "isp" && !rep.IsDatacenter:
		rep.ISPClassification = "dual_isp"
	case (rep.CompanyType == "isp" || rep.ASNType == "isp") && !rep.IsDatacenter:
		rep.ISPClassification = "single_isp"
	case rep.IsDatacenter || rep.CompanyType == "hosting" || rep.ASNType == "hosting":
		rep.ISPClassification = "hosting"
	case rep.CompanyType != "" || rep.ASNType != "":
		rep.ISPClassification = firstNonEmpty(rep.CompanyType, rep.ASNType)
	default:

		orgLow := strings.ToLower(rep.Organization)
		if strings.Contains(orgLow, "vultr") || strings.Contains(orgLow, "constant company") ||
			strings.Contains(orgLow, "digitalocean") || strings.Contains(orgLow, "hetzner") ||
			strings.Contains(orgLow, "amazon") || strings.Contains(orgLow, "google") ||
			strings.Contains(orgLow, "cloud") || strings.Contains(orgLow, "hosting") ||
			strings.Contains(orgLow, "linode") || strings.Contains(orgLow, "ovh") || strings.Contains(orgLow, "oracle") {
			rep.ISPClassification = "hosting"
			rep.IsDatacenter = true
		}
	}

	if abuseScore >= 0 && ipapiScore >= 0 {
		rep.RiskScore = (abuseScore + ipapiScore) / 2
	} else if abuseScore >= 0 {
		rep.RiskScore = abuseScore
	} else if ipapiScore >= 0 {
		rep.RiskScore = ipapiScore
	} else if rep.ISPClassification != "unknown" {
		sc := 10
		if rep.IsDatacenter {
			sc += 25
		}
		if rep.IsProxyOrVPN {
			sc += 25
		}
		if rep.IsAbuser {
			sc += 35
		}
		if sc > 100 {
			sc = 100
		}
		rep.RiskScore = sc
	}
	if rep.RiskScore >= 0 {
		switch {
		case rep.RiskScore <= 25:
			rep.RiskLevel = "low"
		case rep.RiskScore <= 60:
			rep.RiskLevel = "moderate"
		default:
			rep.RiskLevel = "high"
		}
	}
	rep.Verdict = computeIPQualityVerdict(rep)

	anyOK := false
	for _, p := range rep.Providers {
		if p.OK {
			anyOK = true
			break
		}
	}
	if anyOK && cachePath != "" {
		rep.CachedUntil = time.Now().UTC().Add(ipQualityCacheTTL).Format(time.RFC3339)
		_ = writeCachedIPQuality(cachePath, rep)
	}
	return rep
}

func computeIPQualityVerdict(rep IPQualityReport) string {
	switch {
	case rep.RiskLevel == "high" || rep.IsAbuser:
		return "bad"
	case rep.RiskLevel == "moderate" || rep.IsProxyOrVPN:
		return "warn"
	case rep.RiskLevel == "low":
		return "good"
	default:
		return "unknown"
	}
}

func readCachedIPQuality(path, lang string) (IPQualityReport, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return IPQualityReport{}, false
	}
	var rep IPQualityReport
	if err := json.Unmarshal(raw, &rep); err != nil {
		return IPQualityReport{}, false
	}
	if rep.CachedUntil == "" {
		return IPQualityReport{}, false
	}
	exp, err := time.Parse(time.RFC3339, rep.CachedUntil)
	if err != nil || time.Now().UTC().After(exp) {
		return IPQualityReport{}, false
	}
	rep.Cached = true
	if rep.Verdict == "" {
		rep.Verdict = computeIPQualityVerdict(rep)
	}
	rep.Disclaimer = Disclaimer(lang)
	return rep, true
}

func writeCachedIPQuality(path string, rep IPQualityReport) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

func fetchRDAP(ctx context.Context, client *http.Client, targetURL string) (country, rir string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Accept", "application/rdap+json, application/json")
	req.Header.Set("User-Agent", "umbramux/"+config.Version)
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Country string `json:"country"`
		Port43  string `json:"port43"`
		Links   []struct {
			Href string `json:"href"`
		} `json:"links"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", "", err
	}
	rir = inferRIR(payload.Port43, resp.Request.URL.Host)
	return strings.ToUpper(strings.TrimSpace(payload.Country)), rir, nil
}

func inferRIR(port43, host string) string {
	joined := strings.ToLower(port43 + " " + host)
	switch {
	case strings.Contains(joined, "arin"):
		return "ARIN"
	case strings.Contains(joined, "ripe"):
		return "RIPE"
	case strings.Contains(joined, "apnic"):
		return "APNIC"
	case strings.Contains(joined, "lacnic"):
		return "LACNIC"
	case strings.Contains(joined, "afrinic"):
		return "AFRINIC"
	default:
		return "RIR"
	}
}

func fetchRIPEStatBGP(ctx context.Context, client *http.Client, targetURL string) (BGPInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return BGPInfo{}, err
	}
	req.Header.Set("User-Agent", "umbramux/"+config.Version)
	resp, err := client.Do(req)
	if err != nil {
		return BGPInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return BGPInfo{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Status string `json:"status"`
		Data   struct {
			ASNs   []string `json:"asns"`
			Prefix string   `json:"prefix"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return BGPInfo{}, err
	}
	var asns []string
	for _, a := range payload.Data.ASNs {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		if !strings.HasPrefix(strings.ToUpper(a), "AS") {
			a = "AS" + a
		}
		asns = append(asns, a)
	}
	return BGPInfo{
		Prefix:    payload.Data.Prefix,
		OriginASN: asns,
		Visible:   payload.Data.Prefix != "" && len(asns) > 0,
		Source:    "stat.ripe.net",
	}, nil
}

type ipapiIsData struct {
	Country      string
	City         string
	ASN          string
	Org          string
	CompanyType  string
	ASNType      string
	IsDatacenter bool
	IsProxyOrVPN bool
	IsAbuser     bool
	RiskScore    int
}

func fetchIPAPIIs(ctx context.Context, client *http.Client, targetURL string) (ipapiIsData, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return ipapiIsData{}, err
	}
	req.Header.Set("User-Agent", "umbramux/"+config.Version)
	resp, err := client.Do(req)
	if err != nil {
		return ipapiIsData{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ipapiIsData{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Error        string          `json:"error"`
		IsDatacenter bool            `json:"is_datacenter"`
		IsProxy      bool            `json:"is_proxy"`
		IsVPN        bool            `json:"is_vpn"`
		IsTor        bool            `json:"is_tor"`
		IsAbuser     bool            `json:"is_abuser"`
		Company      json.RawMessage `json:"company"`
		ASN          json.RawMessage `json:"asn"`
		Location     struct {
			CountryCode string `json:"country_code"`
			City        string `json:"city"`
		} `json:"location"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return ipapiIsData{}, err
	}
	if strings.TrimSpace(payload.Error) != "" {
		return ipapiIsData{}, fmt.Errorf("%s", strings.TrimSpace(payload.Error))
	}

	var companyName, companyType string
	if len(payload.Company) > 0 && string(payload.Company) != "null" {
		var compObj struct {
			Name        string `json:"name"`
			Type        string `json:"type"`
			AbuserScore string `json:"abuser_score"`
		}
		if err := json.Unmarshal(payload.Company, &compObj); err == nil {
			companyName = compObj.Name
			companyType = compObj.Type
		} else {
			var compStr string
			if err := json.Unmarshal(payload.Company, &compStr); err == nil {
				companyName = strings.TrimSpace(compStr)
			}
		}
	}

	var asn, asnOrg, asnType string
	if len(payload.ASN) > 0 && string(payload.ASN) != "null" {
		var asnObj struct {
			ASN  int    `json:"asn"`
			Org  string `json:"org"`
			Type string `json:"type"`
		}
		if err := json.Unmarshal(payload.ASN, &asnObj); err == nil {
			if asnObj.ASN > 0 {
				asn = fmt.Sprintf("AS%d", asnObj.ASN)
			}
			asnOrg = asnObj.Org
			asnType = asnObj.Type
		} else {
			var asnStr string
			if err := json.Unmarshal(payload.ASN, &asnStr); err == nil {
				asnStr = strings.TrimSpace(asnStr)
				if strings.HasPrefix(strings.ToUpper(asnStr), "AS") {
					asn = strings.ToUpper(asnStr)
				} else {
					asnOrg = asnStr
				}
			} else {
				var asnNum int
				if err := json.Unmarshal(payload.ASN, &asnNum); err == nil && asnNum > 0 {
					asn = fmt.Sprintf("AS%d", asnNum)
				}
			}
		}
	}

	score := 5
	if payload.IsDatacenter {
		score += 20
	}
	if payload.IsProxy || payload.IsVPN {
		score += 25
	}
	if payload.IsTor {
		score += 35
	}
	if payload.IsAbuser {
		score += 35
	}
	if score > 100 {
		score = 100
	}
	return ipapiIsData{
		Country:      strings.ToUpper(strings.TrimSpace(payload.Location.CountryCode)),
		City:         strings.TrimSpace(payload.Location.City),
		ASN:          asn,
		Org:          firstNonEmpty(companyName, asnOrg),
		CompanyType:  strings.ToLower(strings.TrimSpace(companyType)),
		ASNType:      strings.ToLower(strings.TrimSpace(asnType)),
		IsDatacenter: payload.IsDatacenter,
		IsProxyOrVPN: payload.IsProxy || payload.IsVPN || payload.IsTor,
		IsAbuser:     payload.IsAbuser,
		RiskScore:    score,
	}, nil
}

func fetchIPWhoIsBasic(ctx context.Context, client *http.Client, targetURL string) (country, city, asn, org string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", "", "", "", err
	}
	req.Header.Set("User-Agent", "umbramux/"+config.Version)
	resp, err := client.Do(req)
	if err != nil {
		return "", "", "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", "", "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Success     bool   `json:"success"`
		CountryCode string `json:"country_code"`
		City        string `json:"city"`
		Connection  struct {
			ASN int    `json:"asn"`
			Org string `json:"org"`
			ISP string `json:"isp"`
		} `json:"connection"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", "", "", "", err
	}
	if !payload.Success {
		return "", "", "", "", fmt.Errorf("unsuccessful response")
	}
	if payload.Connection.ASN > 0 {
		asn = fmt.Sprintf("AS%d", payload.Connection.ASN)
	}
	return strings.ToUpper(payload.CountryCode), payload.City, asn, firstNonEmpty(payload.Connection.Org, payload.Connection.ISP), nil
}

func fetchIPInfoBasic(ctx context.Context, client *http.Client, targetURL string) (country, city, asn, org string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", "", "", "", err
	}
	req.Header.Set("User-Agent", "umbramux/"+config.Version)
	resp, err := client.Do(req)
	if err != nil {
		return "", "", "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", "", "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Country string `json:"country"`
		City    string `json:"city"`
		Org     string `json:"org"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", "", "", "", err
	}
	parts := strings.SplitN(strings.TrimSpace(payload.Org), " ", 2)
	if len(parts) == 2 && strings.HasPrefix(strings.ToUpper(parts[0]), "AS") {
		asn = strings.ToUpper(parts[0])
		org = strings.TrimSpace(parts[1])
	} else {
		org = strings.TrimSpace(payload.Org)
	}
	return strings.ToUpper(payload.Country), payload.City, asn, org, nil
}

func fetchAbuseIPDB(ctx context.Context, client *http.Client, targetURL, key string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return -1, err
	}
	req.Header.Set("Key", key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "umbramux/"+config.Version)
	resp, err := client.Do(req)
	if err != nil {
		return -1, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return -1, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Data struct {
			AbuseConfidenceScore int `json:"abuseConfidenceScore"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return -1, err
	}
	return payload.Data.AbuseConfidenceScore, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func firstNonEmptyUpper(vals ...string) string {
	return strings.ToUpper(firstNonEmpty(vals...))
}
