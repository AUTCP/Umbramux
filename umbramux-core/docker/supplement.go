package docker

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

const (
	SupplementDomainProxy   = "proxy"
	SupplementDomainRuntime = "runtime"
	SupplementDomainAll     = "all"
)

func ModuleSupplementDomain(cat model.Category) string {
	switch cat {
	case model.CategoryProxy, model.CategoryLegacy:
		return SupplementDomainProxy
	default:
		return SupplementDomainRuntime
	}
}

func NormalizeSupplementDomain(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "proxy", "proxies", "node", "nodes":
		return SupplementDomainProxy
	case "runtime", "runtimes", "app", "apps", "site", "sites":
		return SupplementDomainRuntime
	default:
		return ""
	}
}

type SupplementModuleItem struct {
	ID                string         `json:"id"`
	Name              string         `json:"name"`
	Category          model.Category `json:"category"`
	Domain            string         `json:"domain"`
	Edition           string         `json:"edition"`
	ApproxSizeMB      int            `json:"approx_size_mb"`
	DefaultImage      string         `json:"default_image"`
	DefaultTag        string         `json:"default_tag"`
	ResolvedImage     string         `json:"resolved_image"`
	ImageSource       string         `json:"image_source"`
	CustomOverride    string         `json:"custom_override,omitempty"`
	Cached            bool           `json:"cached"`
	CachedSize        string         `json:"cached_size,omitempty"`
	InstalledCount    int            `json:"installed_count"`
	RunningCount      int            `json:"running_count"`
	InUseInstances    []string       `json:"in_use_instances,omitempty"`
	UnlockedInEdition bool           `json:"unlocked_in_edition"`
	Description       string         `json:"description"`
}

type SupplementStatusReport struct {
	CurrentEdition             string                 `json:"current_edition"`
	ProxyEdition               string                 `json:"proxy_edition"`
	RuntimeEdition             string                 `json:"runtime_edition"`
	DomainFilter               string                 `json:"domain_filter,omitempty"`
	DockerOK                   bool                   `json:"docker_ok"`
	ImageRegistryMirror        string                 `json:"image_registry_mirror,omitempty"`
	CustomCoreURLs             map[string]string      `json:"custom_core_urls,omitempty"`
	StandardTotal              int                    `json:"standard_total"`
	StandardCached             int                    `json:"standard_cached"`
	StandardMissingMB          int                    `json:"standard_missing_mb"`
	FullTotal                  int                    `json:"full_total"`
	FullCached                 int                    `json:"full_cached"`
	FullMissingMB              int                    `json:"full_missing_mb"`
	ProxyStandardTotal         int                    `json:"proxy_standard_total"`
	ProxyStandardCached        int                    `json:"proxy_standard_cached"`
	ProxyStandardMissingMB     int                    `json:"proxy_standard_missing_mb"`
	ProxyFullTotal             int                    `json:"proxy_full_total"`
	ProxyFullCached            int                    `json:"proxy_full_cached"`
	ProxyFullMissingMB         int                    `json:"proxy_full_missing_mb"`
	RuntimeStandardTotal       int                    `json:"runtime_standard_total"`
	RuntimeStandardCached      int                    `json:"runtime_standard_cached"`
	RuntimeStandardMissingMB   int                    `json:"runtime_standard_missing_mb"`
	RuntimeFullTotal           int                    `json:"runtime_full_total"`
	RuntimeFullCached          int                    `json:"runtime_full_cached"`
	RuntimeFullMissingMB       int                    `json:"runtime_full_missing_mb"`
	TotalCachedCount           int                    `json:"total_cached_count"`
	TotalModuleCount           int                    `json:"total_module_count"`
	RecommendedStandardMissing []string               `json:"recommended_standard_missing,omitempty"`
	RecommendedFullAddons      []string               `json:"recommended_full_addons"`
	RecommendedProxyAddons     []string               `json:"recommended_proxy_addons,omitempty"`
	Modules                    []SupplementModuleItem `json:"modules"`
}

type SupplementPullRequest struct {
	ModuleIDs           []string `json:"module_ids"`
	Domain              string   `json:"domain,omitempty"`
	UpgradeToFull       bool     `json:"upgrade_to_full,omitempty"`
	DowngradeToStandard bool     `json:"downgrade_to_standard,omitempty"`
}

type SupplementPullItemResult struct {
	ModuleID      string `json:"module_id"`
	ResolvedImage string `json:"resolved_image"`
	Success       bool   `json:"success"`
	AlreadyCached bool   `json:"already_cached,omitempty"`
	Output        string `json:"output,omitempty"`
	Error         string `json:"error,omitempty"`
}

type SupplementPullReport struct {
	Edition        string                     `json:"edition"`
	ProxyEdition   string                     `json:"proxy_edition"`
	RuntimeEdition string                     `json:"runtime_edition"`
	Domain         string                     `json:"domain,omitempty"`
	UpgradedToFull bool                       `json:"upgraded_to_full"`
	PulledCount    int                        `json:"pulled_count"`
	FailedCount    int                        `json:"failed_count"`
	Results        []SupplementPullItemResult `json:"results"`
}

type SupplementRemoveRequest struct {
	ModuleIDs []string `json:"module_ids"`
	Domain    string   `json:"domain,omitempty"`
	Force     bool     `json:"force,omitempty"`
}

type SupplementRemoveItemResult struct {
	ModuleID       string   `json:"module_id"`
	ResolvedImage  string   `json:"resolved_image"`
	Success        bool     `json:"success"`
	Blocked        bool     `json:"blocked,omitempty"`
	InUseInstances []string `json:"in_use_instances,omitempty"`
	Output         string   `json:"output,omitempty"`
	Error          string   `json:"error,omitempty"`
}

type SupplementRemoveReport struct {
	Domain       string                       `json:"domain,omitempty"`
	RemovedCount int                          `json:"removed_count"`
	BlockedCount int                          `json:"blocked_count"`
	FailedCount  int                          `json:"failed_count"`
	Results      []SupplementRemoveItemResult `json:"results"`
}

func (o *Orchestrator) ResolveImageRef(moduleID, image, tag string) (string, string, bool) {
	baseImg := strings.TrimSpace(image)
	baseTag := strings.TrimSpace(tag)
	defaultRef := baseImg
	if baseTag != "" && !strings.Contains(baseImg, "@") && !hasExplicitTag(baseImg) {
		defaultRef = baseImg + ":" + baseTag
	}
	if o == nil || o.cfg == nil {
		return defaultRef, "default", false
	}
	snap := o.cfg.Snapshot()
	if modID := strings.TrimSpace(moduleID); modID != "" && len(snap.CustomCoreURLs) > 0 {
		if raw := strings.TrimSpace(snap.CustomCoreURLs[modID]); raw != "" {
			low := strings.ToLower(raw)
			if !strings.HasPrefix(low, "https://") && !strings.HasPrefix(low, "http://") {
				clean := strings.TrimPrefix(raw, "docker://")
				if baseTag != "" && !strings.Contains(clean, "@") && !hasExplicitTag(clean) {
					clean = clean + ":" + baseTag
				}
				return clean, "custom_override", true
			}
		}
	}
	if mirror := strings.TrimSpace(snap.ImageRegistryMirror); mirror != "" {
		if rewritten, ok := applyRegistryMirror(defaultRef, mirror); ok {
			return rewritten, "registry_mirror", true
		}
	}
	return defaultRef, "default", false
}

func hasExplicitTag(ref string) bool {
	lastSlash := strings.LastIndex(ref, "/")
	lastColon := strings.LastIndex(ref, ":")
	return lastColon > lastSlash
}

func applyRegistryMirror(imageRef, mirror string) (string, bool) {
	ref := strings.TrimSpace(imageRef)
	m := strings.TrimRight(strings.TrimSpace(mirror), "/")
	if ref == "" || m == "" {
		return ref, false
	}
	if strings.HasPrefix(ref, m+"/") {
		return ref, false
	}
	firstSeg, rest, hasSlash := strings.Cut(ref, "/")
	if !hasSlash {
		return m + "/library/" + ref, true
	}
	if firstSeg == "docker.io" {
		if !strings.Contains(rest, "/") {
			return m + "/library/" + rest, true
		}
		return m + "/" + rest, true
	}
	if strings.Contains(firstSeg, ".") || strings.Contains(firstSeg, ":") || firstSeg == "localhost" {
		return ref, false
	}
	return m + "/" + ref, true
}

func normalizeDockerImageKey(repo, tag string) string {
	r := strings.TrimSpace(repo)
	t := strings.TrimSpace(tag)
	r = strings.TrimPrefix(r, "docker.io/")
	r = strings.TrimPrefix(r, "library/")
	if t == "" || t == "<none>" {
		return r
	}
	return r + ":" + t
}

func (o *Orchestrator) SupplementStatus(ctx context.Context) SupplementStatusReport {
	return o.SupplementStatusByDomain(ctx, "")
}

func (o *Orchestrator) SupplementStatusByDomain(ctx context.Context, domain string) SupplementStatusReport {
	snap := o.cfg.Snapshot()
	curEd := snap.Edition
	if curEd != config.EditionFull {
		curEd = config.EditionStandard
	}
	proxyEd := o.cfg.GetProxyEdition()
	runtimeEd := o.cfg.GetRuntimeEdition()
	domFilter := NormalizeSupplementDomain(domain)

	rep := SupplementStatusReport{
		CurrentEdition:         curEd,
		ProxyEdition:           proxyEd,
		RuntimeEdition:         runtimeEd,
		DomainFilter:           domFilter,
		ImageRegistryMirror:    snap.ImageRegistryMirror,
		CustomCoreURLs:         snap.CustomCoreURLs,
		RecommendedFullAddons:  []string{"mariadb", "postgres", "mysql", "php", "cpp", "rust"},
		RecommendedProxyAddons: []string{"tuic", "mihomo", "openvpn", "shadowsocks-rust"},
	}

	cachedSizes := map[string]string{}
	if imgs, err := o.ListImages(ctx); err == nil {
		rep.DockerOK = true
		for _, img := range imgs {
			key := normalizeDockerImageKey(img.Repository, img.Tag)
			if key != "" {
				cachedSizes[key] = img.Size
			}
			fullKey := strings.TrimSpace(img.Repository)
			if img.Tag != "" && img.Tag != "<none>" {
				fullKey += ":" + strings.TrimSpace(img.Tag)
			}
			if fullKey != "" {
				cachedSizes[fullKey] = img.Size
			}
		}
	}

	instCounts := map[string]int{}
	runCounts := map[string]int{}
	inUseByMod := map[string][]string{}
	for _, inst := range o.store.ListInstances() {
		instCounts[inst.ModuleID]++
		if inst.Status == model.StatusRunning {
			runCounts[inst.ModuleID]++
			inUseByMod[inst.ModuleID] = append(inUseByMod[inst.ModuleID], inst.ID)
		}
	}
	for k := range inUseByMod {
		sort.Strings(inUseByMod[k])
	}

	allSpecs := o.reg.List("")
	rep.Modules = make([]SupplementModuleItem, 0, len(allSpecs))
	for _, spec := range allSpecs {
		modDom := ModuleSupplementDomain(spec.Category)
		resolved, source, _ := o.ResolveImageRef(spec.ID, spec.DefaultImage, spec.DefaultTag)
		defaultKey := normalizeDockerImageKey(spec.DefaultImage, spec.DefaultTag)
		resolvedRepo, resolvedTag := splitImageRef(resolved, spec.DefaultTag)
		resolvedKey := normalizeDockerImageKey(resolvedRepo, resolvedTag)

		cached := false
		cachedSize := ""
		if sz, ok := cachedSizes[resolved]; ok {
			cached = true
			cachedSize = sz
		} else if sz, ok := cachedSizes[resolvedKey]; ok {
			cached = true
			cachedSize = sz
		} else if sz, ok := cachedSizes[defaultKey]; ok {
			cached = true
			cachedSize = sz
		}

		isStandard := strings.EqualFold(spec.Edition, config.EditionStandard)
		if modDom == SupplementDomainProxy {
			if isStandard {
				rep.ProxyStandardTotal++
				if cached {
					rep.ProxyStandardCached++
				} else {
					rep.ProxyStandardMissingMB += spec.ApproxSizeMB
				}
			} else {
				rep.ProxyFullTotal++
				if cached {
					rep.ProxyFullCached++
				} else {
					rep.ProxyFullMissingMB += spec.ApproxSizeMB
				}
			}
		} else {
			if isStandard {
				rep.RuntimeStandardTotal++
				if cached {
					rep.RuntimeStandardCached++
				} else {
					rep.RuntimeStandardMissingMB += spec.ApproxSizeMB
				}
			} else {
				rep.RuntimeFullTotal++
				if cached {
					rep.RuntimeFullCached++
				} else {
					rep.RuntimeFullMissingMB += spec.ApproxSizeMB
				}
			}
		}

		if domFilter != "" && modDom != domFilter {
			continue
		}

		unlocked := isStandard
		if modDom == SupplementDomainProxy && proxyEd == config.EditionFull {
			unlocked = true
		} else if modDom == SupplementDomainRuntime && runtimeEd == config.EditionFull {
			unlocked = true
		}
		item := SupplementModuleItem{
			ID:                spec.ID,
			Name:              spec.Name,
			Category:          spec.Category,
			Domain:            modDom,
			Edition:           spec.Edition,
			ApproxSizeMB:      spec.ApproxSizeMB,
			DefaultImage:      spec.DefaultImage,
			DefaultTag:        spec.DefaultTag,
			ResolvedImage:     resolved,
			ImageSource:       source,
			CustomOverride:    strings.TrimSpace(snap.CustomCoreURLs[spec.ID]),
			Cached:            cached,
			CachedSize:        cachedSize,
			InstalledCount:    instCounts[spec.ID],
			RunningCount:      runCounts[spec.ID],
			InUseInstances:    inUseByMod[spec.ID],
			UnlockedInEdition: unlocked,
			Description:       spec.Description,
		}
		rep.Modules = append(rep.Modules, item)
		rep.TotalModuleCount++
		if cached {
			rep.TotalCachedCount++
		}
		if isStandard {
			rep.StandardTotal++
			if cached {
				rep.StandardCached++
			} else {
				rep.StandardMissingMB += spec.ApproxSizeMB
				if spec.ApproxSizeMB > 0 {
					rep.RecommendedStandardMissing = append(rep.RecommendedStandardMissing, spec.ID)
				}
			}
		} else {
			rep.FullTotal++
			if cached {
				rep.FullCached++
			} else {
				rep.FullMissingMB += spec.ApproxSizeMB
			}
		}
	}
	sort.Strings(rep.RecommendedStandardMissing)
	return rep
}

func (o *Orchestrator) SupplementModules(ctx context.Context, req SupplementPullRequest) (SupplementPullReport, error) {
	seen := map[string]bool{}
	var targets []model.ModuleSpec
	for _, rawID := range req.ModuleIDs {
		id := strings.ToLower(strings.TrimSpace(rawID))
		if id == "" || seen[id] {
			continue
		}
		spec, ok := o.reg.Get(id)
		if !ok {
			return SupplementPullReport{}, fmt.Errorf("unknown module %q", rawID)
		}
		seen[id] = true
		targets = append(targets, spec)
	}
	if len(targets) == 0 && !req.UpgradeToFull && !req.DowngradeToStandard {
		return SupplementPullReport{}, fmt.Errorf("select at least one module_id or set upgrade_to_full=true")
	}

	dom := NormalizeSupplementDomain(req.Domain)
	upgraded := false
	if req.UpgradeToFull {
		if err := o.cfg.Update(func(c *config.Config) error {
			switch dom {
			case SupplementDomainProxy:
				if c.ProxyEdition != config.EditionFull {
					c.ProxyEdition = config.EditionFull
					upgraded = true
				}
				c.SyncAggregateEdition()
			case SupplementDomainRuntime:
				if c.RuntimeEdition != config.EditionFull {
					c.RuntimeEdition = config.EditionFull
					upgraded = true
				}
				c.SyncAggregateEdition()
			default:
				if c.Edition != config.EditionFull || c.ProxyEdition != config.EditionFull || c.RuntimeEdition != config.EditionFull {
					c.Edition = config.EditionFull
					c.ProxyEdition = config.EditionFull
					c.RuntimeEdition = config.EditionFull
					upgraded = true
				}
			}
			return nil
		}); err != nil {
			return SupplementPullReport{}, fmt.Errorf("upgrade edition to full: %w", err)
		}
	} else if req.DowngradeToStandard {
		if err := o.cfg.Update(func(c *config.Config) error {
			switch dom {
			case SupplementDomainProxy:
				c.ProxyEdition = config.EditionStandard
				c.SyncAggregateEdition()
			case SupplementDomainRuntime:
				c.RuntimeEdition = config.EditionStandard
				c.SyncAggregateEdition()
			default:
				c.Edition = config.EditionStandard
				c.ProxyEdition = config.EditionStandard
				c.RuntimeEdition = config.EditionStandard
			}
			return nil
		}); err != nil {
			return SupplementPullReport{}, fmt.Errorf("switch edition to standard: %w", err)
		}
	}

	snap := o.cfg.Snapshot()
	rep := SupplementPullReport{
		Edition:        snap.Edition,
		ProxyEdition:   o.cfg.GetProxyEdition(),
		RuntimeEdition: o.cfg.GetRuntimeEdition(),
		Domain:         dom,
		UpgradedToFull: upgraded,
		Results:        make([]SupplementPullItemResult, 0, len(targets)),
	}
	for _, spec := range targets {
		resolved, _, _ := o.ResolveImageRef(spec.ID, spec.DefaultImage, spec.DefaultTag)
		out, err := o.PullImage(ctx, resolved)
		item := SupplementPullItemResult{
			ModuleID:      spec.ID,
			ResolvedImage: resolved,
			Output:        strings.TrimSpace(out),
		}
		if err != nil {
			item.Success = false
			item.Error = err.Error()
			rep.FailedCount++
		} else {
			item.Success = true
			rep.PulledCount++
		}
		rep.Results = append(rep.Results, item)
	}
	return rep, nil
}

func (o *Orchestrator) RemoveSupplementModules(ctx context.Context, req SupplementRemoveRequest) (SupplementRemoveReport, error) {
	seen := map[string]bool{}
	var targets []model.ModuleSpec
	for _, rawID := range req.ModuleIDs {
		id := strings.ToLower(strings.TrimSpace(rawID))
		if id == "" || seen[id] {
			continue
		}
		spec, ok := o.reg.Get(id)
		if !ok {
			return SupplementRemoveReport{}, fmt.Errorf("unknown module %q", rawID)
		}
		seen[id] = true
		targets = append(targets, spec)
	}
	if len(targets) == 0 {
		return SupplementRemoveReport{}, fmt.Errorf("select at least one module_id to uninstall")
	}

	runningByMod := map[string][]string{}
	for _, inst := range o.store.ListInstances() {
		if inst.Status == model.StatusRunning {
			runningByMod[inst.ModuleID] = append(runningByMod[inst.ModuleID], inst.ID)
		}
	}
	for k := range runningByMod {
		sort.Strings(runningByMod[k])
	}

	rep := SupplementRemoveReport{
		Domain:  NormalizeSupplementDomain(req.Domain),
		Results: make([]SupplementRemoveItemResult, 0, len(targets)),
	}
	for _, spec := range targets {
		resolved, _, _ := o.ResolveImageRef(spec.ID, spec.DefaultImage, spec.DefaultTag)
		inUse := runningByMod[spec.ID]
		item := SupplementRemoveItemResult{
			ModuleID:       spec.ID,
			ResolvedImage:  resolved,
			InUseInstances: inUse,
		}
		if len(inUse) > 0 && !req.Force {
			item.Blocked = true
			item.Success = false
			item.Error = fmt.Sprintf("kernel/module %q is referenced by running instance(s): %s (stop them first or confirm force uninstall)", spec.ID, strings.Join(inUse, ", "))
			rep.BlockedCount++
			rep.Results = append(rep.Results, item)
			continue
		}
		out, err := o.RemoveImage(ctx, resolved, req.Force)
		if err != nil {
			defaultRef := spec.DefaultImage
			if spec.DefaultTag != "" && !hasExplicitTag(defaultRef) {
				defaultRef += ":" + spec.DefaultTag
			}
			if defaultRef != resolved {
				if out2, err2 := o.RemoveImage(ctx, defaultRef, req.Force); err2 == nil {
					out = out2
					err = nil
					item.ResolvedImage = defaultRef
				}
			}
		}
		item.Output = strings.TrimSpace(out)
		if err != nil {
			item.Success = false
			item.Error = err.Error()
			rep.FailedCount++
		} else {
			item.Success = true
			rep.RemovedCount++
		}
		rep.Results = append(rep.Results, item)
	}
	return rep, nil
}
