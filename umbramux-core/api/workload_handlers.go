package api

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/appstore"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/escapehatch"
	"github.com/umbramux/umbramux/umbramux-core/legacy"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/recipes"
)

func (s *Server) dispatchWorkloadsAPI(w http.ResponseWriter, r *http.Request, rel string, parts []string) (handled bool) {
	handled = true
	switch {
	case rel == "restart-all" && r.Method == http.MethodPost:
		writeJSON(w, http.StatusOK, s.orch.RestartAll(r.Context()))

	case rel == "instances" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.orch.ReconcileLiveStatus(r.Context()))
	case rel == "instances" && r.Method == http.MethodPost:
		var req docker.CreateInstanceRequest
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		inst, err := s.orch.CreateInstance(req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, inst)
	case len(parts) >= 2 && parts[0] == "instances":
		s.handleInstanceSubroute(w, r, parts[1], parts[2:])

	case rel == "snapshots" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.store.ListSnapshots(r.URL.Query().Get("instance_id")))
	case rel == "snapshots" && r.Method == http.MethodPost:
		var body struct {
			InstanceID string `json:"instance_id"`
			Note       string `json:"note"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		snap, err := s.escape.CreateSnapshot(body.InstanceID, body.Note)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, snap)
	case len(parts) == 3 && parts[0] == "snapshots" && parts[2] == "rollback" && r.Method == http.MethodPost:
		snap, err := s.escape.Rollback(parts[1])
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, snap)

	case (rel == "recipes" || rel == "templates") && r.Method == http.MethodGet:
		if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("scope")), "all") {
			writeJSON(w, http.StatusOK, s.recipes.Catalog())
			return
		}
		writeJSON(w, http.StatusOK, s.recipes.ProxyTemplates())
	case (rel == "recipes/preflight" || rel == "templates/preflight") && r.Method == http.MethodPost:
		var body model.RecipeDeployRequest
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, s.recipes.PreflightDeploy(body))
	case (rel == "recipes/deploy" || rel == "templates/deploy") && r.Method == http.MethodPost:
		var body struct {
			model.RecipeDeployRequest
			AutoStart bool `json:"auto_start"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		res, err := s.recipes.Apply(r.Context(), body.RecipeDeployRequest, body.AutoStart)
		if err != nil {
			var ce *recipes.DeployConflictError
			if errors.As(err, &ce) {
				writeJSON(w, http.StatusConflict, map[string]any{
					"error":      ce.Error(),
					"error_code": "DEPLOY_CONFLICT",
					"conflicts":  ce.Report,
				})
				return
			}
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, res)
	case rel == "proxy/kernels" && r.Method == http.MethodGet:
		ed := strings.TrimSpace(r.URL.Query().Get("edition"))
		if ed == "" {
			ed = s.cfg.GetProxyEdition()
		}
		writeJSON(w, http.StatusOK, s.recipes.ProxyBuilderCatalogForEdition(ed))
	case rel == "proxy/preview" && r.Method == http.MethodPost:
		var body model.ProxyBuildRequest
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		prev, err := s.recipes.PreviewProxyBuild(body)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, prev)
	case rel == "proxy/preflight" && r.Method == http.MethodPost:
		var body model.ProxyBuildRequest
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, s.recipes.PreflightProxyBuild(body))
	case strings.HasPrefix(rel, "proxy/instances/") && strings.HasSuffix(rel, "/tls-bind"):
		instID := strings.TrimSuffix(strings.TrimPrefix(rel, "proxy/instances/"), "/tls-bind")
		instID = strings.Trim(instID, "/")
		if instID == "" || strings.Contains(instID, "/") {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid instance id"))
			return
		}
		s.handleProxyTLSBind(w, r, instID)
	case strings.HasPrefix(rel, "proxy/instances/") && strings.HasSuffix(rel, "/config"):
		instID := strings.TrimSuffix(strings.TrimPrefix(rel, "proxy/instances/"), "/config")
		instID = strings.Trim(instID, "/")
		if instID == "" || strings.Contains(instID, "/") {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid instance id"))
			return
		}
		if r.Method == http.MethodGet {
			cfgReq, err := s.recipes.GetInstanceProxyConfig(instID)
			if err != nil {
				writeErr(w, http.StatusNotFound, err)
				return
			}
			writeJSON(w, http.StatusOK, cfgReq)
			return
		}
		if r.Method == http.MethodPut || r.Method == http.MethodPost {
			var body struct {
				model.ProxyBuildRequest
				AutoReload bool `json:"auto_reload"`
			}
			if err := decodeJSON(r, &body); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			res, err := s.recipes.UpdateInstanceProxyConfig(r.Context(), instID, body.ProxyBuildRequest, body.AutoReload)
			if err != nil {
				var oobErr *recipes.SchemaOutOfBoundsError
				if errors.As(err, &oobErr) {
					writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
						"error":      oobErr.Error(),
						"error_code": "SCHEMA_OUT_OF_BOUNDS",
						"warning":    escapehatch.MandatoryOutOfBoundsWarning,
						"field":      oobErr.Field,
					})
					return
				}
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			writeJSON(w, http.StatusOK, res)
			return
		}
		writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("method not allowed"))
	case rel == "proxy/build" && r.Method == http.MethodPost:
		var body struct {
			model.ProxyBuildRequest
			AutoStart bool `json:"auto_start"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		res, err := s.recipes.BuildProxy(r.Context(), body.ProxyBuildRequest, body.AutoStart)
		if err != nil {
			var ce *recipes.DeployConflictError
			if errors.As(err, &ce) {
				writeJSON(w, http.StatusConflict, map[string]any{
					"error":      ce.Error(),
					"error_code": "DEPLOY_CONFLICT",
					"conflicts":  ce.Report,
				})
				return
			}
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, res)

	case rel == "webstacks/catalog" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.recipes.WebStackCatalog())
	case rel == "webstacks" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.recipes.ListWebStacks())
	case rel == "webstacks/preview" && r.Method == http.MethodPost:
		var body model.WebStackBuildRequest
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		prev, err := s.recipes.PreviewWebStack(body)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, prev)
	case rel == "webstacks/build" && r.Method == http.MethodPost:
		var body struct {
			model.WebStackBuildRequest
			AutoStart bool `json:"auto_start"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		res, err := s.recipes.BuildWebStack(r.Context(), body.WebStackBuildRequest, body.AutoStart)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, res)
	case len(parts) == 2 && parts[0] == "webstacks" && r.Method == http.MethodDelete:
		purge := strings.EqualFold(r.URL.Query().Get("purge"), "true") || r.URL.Query().Get("purge") == "1"
		n, err := s.recipes.RemoveWebStack(r.Context(), parts[1], purge)
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"removed_stack": parts[1], "removed_instances": n})

	case rel == "runtime/supplement" && r.Method == http.MethodGet:
		dom := strings.TrimSpace(r.URL.Query().Get("domain"))
		writeJSON(w, http.StatusOK, s.orch.SupplementStatusByDomain(r.Context(), dom))
	case rel == "runtime/supplement/pull" && r.Method == http.MethodPost:
		var body docker.SupplementPullRequest
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		rep, err := s.orch.SupplementModules(r.Context(), body)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, rep)
	case rel == "runtime/supplement/remove" && r.Method == http.MethodPost:
		var body docker.SupplementRemoveRequest
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		rep, err := s.orch.RemoveSupplementModules(r.Context(), body)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if rep.RemovedCount == 0 && rep.BlockedCount > 0 {
			writeJSON(w, http.StatusConflict, map[string]any{
				"error":      "selected kernel/module image is in use by running instance(s); stop them or confirm force uninstall",
				"error_code": "MODULE_IN_USE",
				"report":     rep,
			})
			return
		}
		writeJSON(w, http.StatusOK, rep)
	case rel == "runtime/settings" && r.Method == http.MethodGet:
		snap := s.cfg.Snapshot()
		writeJSON(w, http.StatusOK, map[string]any{
			"edition":               snap.Edition,
			"proxy_edition":         s.cfg.GetProxyEdition(),
			"runtime_edition":       s.cfg.GetRuntimeEdition(),
			"image_registry_mirror": snap.ImageRegistryMirror,
			"custom_core_urls":      snap.CustomCoreURLs,
			"schema_version":        appstore.SchemaVersion,
			"disclaimer":            appstore.ThirdPartyDisclaimer(),
			"app_store": map[string]any{
				"disclaimer_accepted":    snap.AppStore.DisclaimerAccepted,
				"disclaimer_version":     snap.AppStore.DisclaimerVersion,
				"disclaimer_accepted_at": snap.AppStore.DisclaimerAcceptedAt,
				"strict_scan_mode":       snap.AppStore.IsStrictScan(),
				"sources":                appstore.MergeSources(snap.AppStore.Sources),
			},
		})
	case rel == "runtime/settings" && r.Method == http.MethodPut:
		var body struct {
			Edition             string                   `json:"edition"`
			ProxyEdition        string                   `json:"proxy_edition"`
			RuntimeEdition      string                   `json:"runtime_edition"`
			ImageRegistryMirror *string                  `json:"image_registry_mirror"`
			CustomCoreURLs      map[string]string        `json:"custom_core_urls"`
			StrictScanMode      *bool                    `json:"strict_scan_mode"`
			Sources             *[]config.AppStoreSource `json:"sources"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if body.Edition != "" && body.Edition != config.EditionStandard && body.Edition != config.EditionFull {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid edition %q (use standard or full)", body.Edition))
			return
		}
		if body.ProxyEdition != "" && body.ProxyEdition != config.EditionStandard && body.ProxyEdition != config.EditionFull {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid proxy_edition %q (use standard or full)", body.ProxyEdition))
			return
		}
		if body.RuntimeEdition != "" && body.RuntimeEdition != config.EditionStandard && body.RuntimeEdition != config.EditionFull {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid runtime_edition %q (use standard or full)", body.RuntimeEdition))
			return
		}
		var normMirror string
		if body.ImageRegistryMirror != nil {
			var mErr error
			normMirror, mErr = config.NormalizeImageMirror(*body.ImageRegistryMirror)
			if mErr != nil {
				writeErr(w, http.StatusBadRequest, mErr)
				return
			}
		}
		var normCoreURLs map[string]string
		if body.CustomCoreURLs != nil {
			normCoreURLs = make(map[string]string, len(body.CustomCoreURLs))
			for rawK, rawV := range body.CustomCoreURLs {
				k := strings.ToLower(strings.TrimSpace(rawK))
				if k == "" {
					continue
				}
				if _, ok := s.reg.Get(k); !ok {
					writeErr(w, http.StatusBadRequest, fmt.Errorf("unknown module id %q in custom_core_urls", rawK))
					return
				}
				v, vErr := config.ValidateCustomCoreURL(rawV)
				if vErr != nil {
					writeErr(w, http.StatusBadRequest, fmt.Errorf("custom_core_urls[%s]: %w", k, vErr))
					return
				}
				if v != "" {
					normCoreURLs[k] = v
				}
			}
		}
		var normSources []config.AppStoreSource
		if body.Sources != nil {
			var sErr error
			normSources, sErr = appstore.SanitizeSources(*body.Sources)
			if sErr != nil {
				writeErr(w, http.StatusBadRequest, sErr)
				return
			}
		}
		if err := s.cfg.Update(func(c *config.Config) error {
			if body.Sources != nil && appstore.HasEnabledSource(normSources) && !c.AppStore.DisclaimerAccepted {
				return fmt.Errorf("third-party security disclaimer must be accepted before enabling external app store sources")
			}
			if body.ProxyEdition != "" {
				c.ProxyEdition = body.ProxyEdition
			}
			if body.RuntimeEdition != "" {
				c.RuntimeEdition = body.RuntimeEdition
			}
			if body.ProxyEdition != "" || body.RuntimeEdition != "" {
				c.SyncAggregateEdition()
			} else if body.Edition != "" {
				c.Edition = body.Edition
				c.ProxyEdition = body.Edition
				c.RuntimeEdition = body.Edition
			}
			if body.ImageRegistryMirror != nil {
				c.ImageRegistryMirror = normMirror
			}
			if body.CustomCoreURLs != nil {
				c.CustomCoreURLs = normCoreURLs
			}
			if body.StrictScanMode != nil {
				v := *body.StrictScanMode
				c.AppStore.StrictScanMode = &v
			}
			if body.Sources != nil {
				c.AppStore.Sources = normSources
			}
			return nil
		}); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		snap := s.cfg.Snapshot()
		writeJSON(w, http.StatusOK, map[string]any{
			"updated":               true,
			"edition":               snap.Edition,
			"proxy_edition":         s.cfg.GetProxyEdition(),
			"runtime_edition":       s.cfg.GetRuntimeEdition(),
			"image_registry_mirror": snap.ImageRegistryMirror,
			"custom_core_urls":      snap.CustomCoreURLs,
			"app_store": map[string]any{
				"disclaimer_accepted":    snap.AppStore.DisclaimerAccepted,
				"disclaimer_version":     snap.AppStore.DisclaimerVersion,
				"disclaimer_accepted_at": snap.AppStore.DisclaimerAcceptedAt,
				"strict_scan_mode":       snap.AppStore.IsStrictScan(),
				"sources":                appstore.MergeSources(snap.AppStore.Sources),
			},
		})
	case rel == "appstore/sources" && r.Method == http.MethodGet:
		snap := s.cfg.Snapshot()
		writeJSON(w, http.StatusOK, map[string]any{
			"schema_version":         appstore.SchemaVersion,
			"disclaimer":             appstore.ThirdPartyDisclaimer(),
			"disclaimer_accepted":    snap.AppStore.DisclaimerAccepted,
			"disclaimer_version":     snap.AppStore.DisclaimerVersion,
			"disclaimer_accepted_at": snap.AppStore.DisclaimerAcceptedAt,
			"strict_scan_mode":       snap.AppStore.IsStrictScan(),
			"sources":                appstore.MergeSources(snap.AppStore.Sources),
		})
	case rel == "appstore/sources" && r.Method == http.MethodPut:
		var body struct {
			Sources        []config.AppStoreSource `json:"sources"`
			StrictScanMode *bool                   `json:"strict_scan_mode"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		cleanSources, err := appstore.SanitizeSources(body.Sources)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := s.cfg.Update(func(c *config.Config) error {
			if appstore.HasEnabledSource(cleanSources) && !c.AppStore.DisclaimerAccepted {
				return fmt.Errorf("third-party security disclaimer must be accepted before enabling external app store sources")
			}
			c.AppStore.Sources = cleanSources
			if body.StrictScanMode != nil {
				v := *body.StrictScanMode
				c.AppStore.StrictScanMode = &v
			}
			return nil
		}); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		snap := s.cfg.Snapshot()
		writeJSON(w, http.StatusOK, map[string]any{
			"updated":             true,
			"disclaimer_accepted": snap.AppStore.DisclaimerAccepted,
			"strict_scan_mode":    snap.AppStore.IsStrictScan(),
			"sources":             appstore.MergeSources(snap.AppStore.Sources),
		})
	case rel == "appstore/disclaimer/accept" && r.Method == http.MethodPost:
		var body struct {
			Accept *bool `json:"accept"`
		}
		if err := decodeJSON(r, &body); err != nil && !errors.Is(err, io.EOF) {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		accept := true
		if body.Accept != nil {
			accept = *body.Accept
		}
		if err := s.cfg.Update(func(c *config.Config) error {
			if accept {
				c.AppStore.DisclaimerAccepted = true
				c.AppStore.DisclaimerVersion = appstore.CurrentDisclaimerVersion
				c.AppStore.DisclaimerAcceptedAt = time.Now().UTC().Format(time.RFC3339)
			} else {
				c.AppStore.DisclaimerAccepted = false
				c.AppStore.DisclaimerVersion = ""
				c.AppStore.DisclaimerAcceptedAt = ""
				merged := appstore.MergeSources(c.AppStore.Sources)
				for i := range merged {
					merged[i].Enabled = false
				}
				c.AppStore.Sources = merged
			}
			return nil
		}); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		snap := s.cfg.Snapshot()
		writeJSON(w, http.StatusOK, map[string]any{
			"disclaimer_accepted":    snap.AppStore.DisclaimerAccepted,
			"disclaimer_version":     snap.AppStore.DisclaimerVersion,
			"disclaimer_accepted_at": snap.AppStore.DisclaimerAcceptedAt,
			"sources":                appstore.MergeSources(snap.AppStore.Sources),
		})
	case rel == "appstore/scan-compose" && r.Method == http.MethodPost:
		var body struct {
			ComposeYAML string `json:"compose_yaml"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if len(body.ComposeYAML) > 512*1024 {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("compose_yaml exceeds 512 KiB limit"))
			return
		}
		rep := appstore.ScanComposeYAML(body.ComposeYAML)
		strict := s.cfg.Snapshot().AppStore.IsStrictScan()
		rep.StrictScanBlocked = rep.HasCritical && strict
		writeJSON(w, http.StatusOK, map[string]any{
			"strict_scan_mode": strict,
			"report":           rep,
		})
	case rel == "appstore/templates" && r.Method == http.MethodGet:
		s.handleAppStoreTemplatesList(w, r)
	case rel == "appstore/templates/deploy" && r.Method == http.MethodPost:
		s.handleAppStoreTemplateDeploy(w, r)
	case rel == "appstore/catalog" && r.Method == http.MethodGet:
		s.handleAppStoreCatalog(w, r)
	case rel == "appstore/fetch-compose" && r.Method == http.MethodPost:
		s.handleAppStoreFetchCompose(w, r)
	case rel == "appstore/deploy" && r.Method == http.MethodPost:
		s.handleAppStoreDeploy(w, r)

	case rel == "legacy/analyze" && r.Method == http.MethodPost:
		var body struct {
			CoreType string `json:"core_type"`
			Config   string `json:"config"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		warns, err := legacy.AnalyzeConfig(body.CoreType, body.Config)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"deprecations": warns})
	case rel == "legacy/convert" && r.Method == http.MethodPost:
		var body struct {
			FromCore string `json:"from_core"`
			ToCore   string `json:"to_core"`
			Config   string `json:"config"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		rep, err := legacy.Convert(body.FromCore, body.ToCore, body.Config)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, rep)
	case rel == "legacy/import" && r.Method == http.MethodPost:
		var body struct {
			SourceFormat   string `json:"source_format"`
			RawJSON        string `json:"raw_json"`
			DefaultAddress string `json:"default_address"`
			SaveNodes      bool   `json:"save_nodes"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		res, err := legacy.ImportLegacyInbounds(body.SourceFormat, body.RawJSON, body.DefaultAddress)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if body.SaveNodes {
			for _, n := range res.Nodes {
				_ = s.store.UpsertNode(n)
			}
		}
		writeJSON(w, http.StatusOK, res)
	case rel == "legacy/import-sqlite" && r.Method == http.MethodPost:
		var body struct {
			DBPath         string `json:"db_path"`
			DefaultAddress string `json:"default_address"`
			SaveNodes      bool   `json:"save_nodes"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		res, err := legacy.ImportSQLiteDB(r.Context(), s.orch.Runner(), s.cfg.GetDockerBin(), body.DBPath, body.DefaultAddress)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if body.SaveNodes {
			for _, n := range res.Nodes {
				_ = s.store.UpsertNode(n)
			}
		}
		writeJSON(w, http.StatusOK, res)

	default:
		return false
	}
	return true
}
