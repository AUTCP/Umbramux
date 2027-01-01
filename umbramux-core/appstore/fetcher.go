package appstore

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
)

const (
	maxCatalogBytes = 1024 * 1024
	maxComposeBytes = 512 * 1024
	catalogCacheTTL = 5 * time.Minute
)

type SourceSyncStatus struct {
	SourceID   string `json:"source_id"`
	SourceName string `json:"source_name"`
	URL        string `json:"url"`
	Format     string `json:"format"`
	OK         bool   `json:"ok"`
	AppCount   int    `json:"app_count"`
	Cached     bool   `json:"cached,omitempty"`
	Error      string `json:"error,omitempty"`
}

type CatalogFetchResult struct {
	Apps           []CatalogAppEntry  `json:"apps"`
	SourceStatuses []SourceSyncStatus `json:"source_statuses"`
}

type cachedCatalogEntry struct {
	apps      []CatalogAppEntry
	fetchedAt time.Time
}

type Fetcher struct {
	client     *http.Client
	skipSSRF   bool
	mu         sync.RWMutex
	cache      map[string]cachedCatalogEntry
	userAgent  string
}

func NewFetcher(userAgent string) *Fetcher {
	if strings.TrimSpace(userAgent) == "" {
		userAgent = "umbramux/" + config.Version
	}
	return &Fetcher{
		client:    NewSafeHTTPClient(12 * time.Second),
		cache:     make(map[string]cachedCatalogEntry),
		userAgent: userAgent,
	}
}

func NewTestFetcher(client *http.Client) *Fetcher {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	return &Fetcher{
		client:    client,
		skipSSRF:  true,
		cache:     make(map[string]cachedCatalogEntry),
		userAgent: "umbramux-test",
	}
}

func NewSafeHTTPClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{
		Timeout:   6 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, fmt.Errorf("invalid dial address: %w", err)
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, fmt.Errorf("resolve %s: %w", host, err)
			}
			if len(ips) == 0 {
				return nil, fmt.Errorf("no IP addresses resolved for %s", host)
			}
			var safeIP net.IP
			for _, ipAddr := range ips {
				if isBlockedSourceIP(ipAddr.IP) {
					return nil, fmt.Errorf("blocked SSRF destination IP %s for %s", ipAddr.IP.String(), host)
				}
				if safeIP == nil {
					safeIP = ipAddr.IP
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(safeIP.String(), port))
		},
		TLSHandshakeTimeout:   6 * time.Second,
		ResponseHeaderTimeout: 8 * time.Second,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("stopped after 5 redirects")
			}
			if _, err := ValidateSourceURL(req.URL.String()); err != nil {
				return fmt.Errorf("redirect blocked: %w", err)
			}
			return nil
		},
	}
}

func NormalizeRemoteComposeURL(raw string) string {
	s := strings.TrimSpace(raw)
	u, err := url.Parse(s)
	if err != nil {
		return s
	}
	if strings.EqualFold(u.Hostname(), "github.com") {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 5 && parts[2] == "blob" {
			return fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s",
				parts[0], parts[1], parts[3], strings.Join(parts[4:], "/"))
		}
	}
	return s
}

func (f *Fetcher) FetchRemoteCompose(ctx context.Context, rawURL string) (string, error) {
	norm := NormalizeRemoteComposeURL(rawURL)
	if !f.skipSSRF {
		var err error
		norm, err = ValidateSourceURL(norm)
		if err != nil {
			return "", err
		}
	}
	candidates := []string{norm}
	if strings.Contains(norm, "raw.githubusercontent.com/") {
		if strings.HasSuffix(norm, "/compose.yaml") {
			candidates = append(candidates, strings.TrimSuffix(norm, "/compose.yaml")+"/docker-compose.yml")
		}
		if strings.Contains(norm, "/main/") {
			masterVariant := strings.Replace(norm, "/main/", "/master/", 1)
			candidates = append(candidates, masterVariant)
			if strings.HasSuffix(masterVariant, "/compose.yaml") {
				candidates = append(candidates, strings.TrimSuffix(masterVariant, "/compose.yaml")+"/docker-compose.yml")
			}
		}
	}
	var (
		body   []byte
		status int
		err    error
	)
	for _, cand := range candidates {
		body, status, err = f.httpGetBounded(ctx, cand, maxComposeBytes)
		if err == nil && status == http.StatusOK {
			break
		}
		if err != nil || status != http.StatusNotFound {
			break
		}
	}
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", fmt.Errorf("remote compose returned HTTP %d", status)
	}
	text := strings.TrimSpace(string(body))
	if text == "" {
		return "", fmt.Errorf("remote compose document is empty")
	}
	if !strings.Contains(text, "services:") {
		return "", fmt.Errorf("remote document does not look like a Docker Compose file (missing 'services:')")
	}
	return text, nil
}

func (f *Fetcher) FetchCatalog(ctx context.Context, sources []config.AppStoreSource, forceRefresh bool) CatalogFetchResult {
	var enabled []config.AppStoreSource
	for _, s := range sources {
		if s.Enabled {
			enabled = append(enabled, s)
		}
	}
	res := CatalogFetchResult{
		Apps:           []CatalogAppEntry{},
		SourceStatuses: make([]SourceSyncStatus, len(enabled)),
	}
	if len(enabled) == 0 {
		return res
	}

	type perSrc struct {
		idx    int
		apps   []CatalogAppEntry
		status SourceSyncStatus
	}
	ch := make(chan perSrc, len(enabled))
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, src := range enabled {
		wg.Add(1)
		go func(idx int, s config.AppStoreSource) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			apps, cached, err := f.fetchOneSource(ctx, s, forceRefresh)
			st := SourceSyncStatus{
				SourceID:   s.ID,
				SourceName: s.Name,
				URL:        s.URL,
				Format:     s.Format,
				OK:         err == nil,
				AppCount:   len(apps),
				Cached:     cached,
			}
			if err != nil {
				st.Error = err.Error()
			}
			ch <- perSrc{idx: idx, apps: apps, status: st}
		}(i, src)
	}
	wg.Wait()
	close(ch)

	allApps := make([]CatalogAppEntry, 0, 64)
	for item := range ch {
		res.SourceStatuses[item.idx] = item.status
		allApps = append(allApps, item.apps...)
	}
	sort.Slice(allApps, func(i, j int) bool {
		if strings.ToLower(allApps[i].Name) != strings.ToLower(allApps[j].Name) {
			return strings.ToLower(allApps[i].Name) < strings.ToLower(allApps[j].Name)
		}
		return allApps[i].SourceID < allApps[j].SourceID
	})
	res.Apps = allApps
	return res
}

func (f *Fetcher) fetchOneSource(ctx context.Context, src config.AppStoreSource, forceRefresh bool) ([]CatalogAppEntry, bool, error) {
	if !f.skipSSRF {
		if _, err := ValidateSourceURL(src.URL); err != nil {
			return nil, false, err
		}
	}
	cacheKey := src.ID + "|" + src.URL
	if !forceRefresh {
		f.mu.RLock()
		ent, ok := f.cache[cacheKey]
		f.mu.RUnlock()
		if ok && time.Since(ent.fetchedAt) < catalogCacheTTL {
			out := make([]CatalogAppEntry, len(ent.apps))
			copy(out, ent.apps)
			return out, true, nil
		}
	}

	var (
		apps []CatalogAppEntry
		err  error
	)
	lowURL := strings.ToLower(src.URL)
	if strings.HasSuffix(lowURL, ".yml") || strings.HasSuffix(lowURL, ".yaml") {
		norm := NormalizeRemoteComposeURL(src.URL)
		apps = []CatalogAppEntry{
			{
				ID:         normalizeSourceID(src.ID),
				Name:       src.Name,
				Category:   "Direct Compose",
				Summary:    src.Description,
				SourceID:   src.ID,
				SourceName: src.Name,
				Format:     FormatComposeURL,
				ComposeURL: norm,
			},
		}
	} else if owner, repo, isGH := parseGitHubRepoURL(src.URL); isGH {
		apps, err = f.fetchGitHubStore(ctx, owner, repo, src)
	} else {
		var body []byte
		var status int
		body, status, err = f.httpGetBounded(ctx, src.URL, maxCatalogBytes)
		if err == nil && status != http.StatusOK {
			err = fmt.Errorf("catalog endpoint returned HTTP %d", status)
		}
		if err == nil {
			apps, err = ParseCatalogJSON(body, src)
		}
	}
	if err != nil {
		return nil, false, err
	}

	f.mu.Lock()
	f.cache[cacheKey] = cachedCatalogEntry{
		apps:      append([]CatalogAppEntry(nil), apps...),
		fetchedAt: time.Now(),
	}
	f.mu.Unlock()
	return apps, false, nil
}

func (f *Fetcher) fetchGitHubStore(ctx context.Context, owner, repo string, src config.AppStoreSource) ([]CatalogAppEntry, error) {
	type ghEntry struct {
		Name    string `json:"name"`
		Type    string `json:"type"`
		HTMLURL string `json:"html_url"`
	}
	apiBase := fmt.Sprintf("https://api.github.com/repos/%s/%s/contents", owner, repo)
	var (
		entries   []ghEntry
		subPath   string
		composeFn string
	)

	tryPaths := []struct {
		sub  string
		file string
	}{
		{"Apps", "docker-compose.yml"},
		{"apps", "docker-compose.yml"},
		{"", "compose.yaml"},
	}
	if src.Format == FormatComposeURL {
		tryPaths = []struct {
			sub  string
			file string
		}{
			{"", "compose.yaml"},
			{"Apps", "docker-compose.yml"},
		}
	}

	var lastErr error
	for _, cand := range tryPaths {
		endpoint := apiBase
		if cand.sub != "" {
			endpoint += "/" + cand.sub
		}
		body, status, err := f.httpGetBounded(ctx, endpoint, maxCatalogBytes)
		if err != nil {
			lastErr = err
			continue
		}
		if status != http.StatusOK {
			lastErr = fmt.Errorf("GitHub API returned HTTP %d for %s/%s", status, owner, repo)
			continue
		}
		var list []ghEntry
		if uErr := json.Unmarshal(body, &list); uErr != nil {
			lastErr = uErr
			continue
		}
		entries = list
		subPath = cand.sub
		composeFn = cand.file
		break
	}
	if len(entries) == 0 {
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, fmt.Errorf("no application directories found in %s/%s", owner, repo)
	}

	rawApps := make([]CatalogAppEntry, 0, len(entries))
	for _, e := range entries {
		if e.Type != "dir" || strings.HasPrefix(e.Name, ".") || strings.EqualFold(e.Name, "docs") || strings.EqualFold(e.Name, "scripts") {
			continue
		}
		relDir := e.Name
		if subPath != "" {
			relDir = subPath + "/" + e.Name
		}
		rawCompose := fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/main/%s/%s", owner, repo, relDir, composeFn)
		rawIcon := ""
		if subPath == "Apps" || subPath == "apps" {
			rawIcon = fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/main/%s/icon.png", owner, repo, relDir)
		}
		rawApps = append(rawApps, CatalogAppEntry{
			ID:         normalizeSourceID(e.Name),
			Name:       e.Name,
			Category:   "Community",
			Summary:    fmt.Sprintf("External Compose template from %s/%s", owner, repo),
			Icon:       rawIcon,
			SourceID:   src.ID,
			SourceName: src.Name,
			Format:     src.Format,
			ComposeURL: rawCompose,
			Homepage:   e.HTMLURL,
		})
	}
	return normalizeCatalogEntries(rawApps, src), nil
}

func parseGitHubRepoURL(raw string) (string, string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Hostname(), "github.com") {
		return "", "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	repo := strings.TrimSuffix(parts[1], ".git")
	return parts[0], repo, true
}

func (f *Fetcher) httpGetBounded(ctx context.Context, targetURL string, maxBytes int64) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", f.userAgent)
	req.Header.Set("Accept", "application/json, application/vnd.github+json, text/plain, */*")
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if int64(len(body)) > maxBytes {
		return nil, resp.StatusCode, fmt.Errorf("remote response exceeded %d bytes limit", maxBytes)
	}
	return body, resp.StatusCode, nil
}
