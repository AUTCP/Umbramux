package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/backup"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/escapehatch"
	"github.com/umbramux/umbramux/umbramux-core/exporter"
	"github.com/umbramux/umbramux/umbramux-core/ingress"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
	"github.com/umbramux/umbramux/umbramux-core/qrcode"
	"github.com/umbramux/umbramux/umbramux-core/spec"
	"github.com/umbramux/umbramux/umbramux-core/traffic"
)

func (s *Server) dispatchSystemAPI(w http.ResponseWriter, r *http.Request, rel string, parts []string, authMode string) (handled bool) {
	handled = true
	switch {
	case len(parts) == 2 && parts[0] == "sub" && r.Method == http.MethodGet:
		ct, body, err := exporter.RenderSubscription(parts[1], s.store.ListNodes())
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		w.Header().Set("Content-Type", ct)
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, body)
	case rel == "auth/me" && r.Method == http.MethodGet:
		snap := s.cfg.Snapshot()
		writeJSON(w, http.StatusOK, map[string]any{
			"username":                snap.Username,
			"auth_type":               authMode,
			"api_key_mask":            snap.GetAPIKeyMask(),
			"panel_path":              snap.EffectivePanelPath(),
			"sub_path":                snap.EffectiveSubPath(),
			"sub_token":               snap.SubToken,
			"allowed_hosts":           snap.AllowedHosts,
			"decoy_mode":              snap.DecoyMode,
			"node_role":               snap.NodeRole,
			"node_id":                 snap.NodeID,
			"node_region":             snap.NodeRegion,
			"master_endpoint":         snap.MasterEndpoint,
			"version":                 config.Version,
			"edition":                 snap.Edition,
			"proxy_edition":           s.cfg.GetProxyEdition(),
			"runtime_edition":         s.cfg.GetRuntimeEdition(),
			"language":                snap.Language,
			"ui_language":             snap.GetUILanguage(),
			"cli_language":            snap.GetCLILanguage(),
			"dir":                     contract.LocaleDir(snap.GetUILanguage()),
			"custom_locale":           contract.InspectCustomLocale(s.cfg.DataDir),
			"panel_mode":              snap.PanelMode,
			"sub_base":                snap.SubBaseURL,
			"totp_enabled":            snap.TOTPEnabled && strings.TrimSpace(snap.TOTPSecret) != "",
			"totp_recovery_remaining": len(snap.TOTPRecoveryHashes),
		})

	case rel == "backup/export" && r.Method == http.MethodGet:
		tmpFile := filepath.Join(os.TempDir(), fmt.Sprintf("umbramux-backup-%s.tar.gz", config.RandomHex(4)))
		defer os.Remove(tmpFile)
		if _, err := backup.ExportBackup(s.cfg.DataDir, tmpFile); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		f, err := os.Open(tmpFile)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("Content-Disposition", `attachment; filename="umbramux-backup.tar.gz"`)
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, f)

	case rel == "console/commands" && r.Method == http.MethodGet:
		s.handleConsoleCommands(w, r)
	case rel == "console/exec" && r.Method == http.MethodPost:
		s.handleConsoleExec(w, r)
	case rel == "notices/dev-status" && r.Method == http.MethodGet:
		s.handleNoticesDevStatus(w, r)
	case rel == "notices/announcement" && r.Method == http.MethodGet:
		s.handleNoticesAnnouncement(w, r)
	case rel == "notices/announcement/settings" && r.Method == http.MethodPost:
		s.handleNoticesAnnouncementSettings(w, r)
	case rel == "notices/announcement/ack" && r.Method == http.MethodPost:
		s.handleNoticesAnnouncementAck(w, r)

	case rel == "ai/bundle" && r.Method == http.MethodGet:
		q := strings.TrimSpace(r.URL.Query().Get("redact"))
		redact := q != "0" && !strings.EqualFold(q, "false")
		if authMode == "scoped_token" {
			redact = true
		}
		writeJSON(w, http.StatusOK, spec.BuildAIBundle(s.cfg, s.store, s.portMgr, s.monitor, redact))
	case rel == "ai/kickoff" && r.Method == http.MethodGet:
		s.handleAIKickoff(w, r)
	case rel == "ai/guide" && r.Method == http.MethodGet:
		if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("format")), "text") {
			w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, spec.AIGuideText)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"version": config.Version,
			"guide":   spec.AIGuideText,
		})

	case rel == "spec/schema" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, spec.JSONSchema())
	case rel == "spec/export" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, spec.Export(s.cfg, s.store))
	case rel == "spec/validate" && r.Method == http.MethodPost:
		strict := strings.EqualFold(r.URL.Query().Get("strict"), "true")
		raw, rErr := io.ReadAll(io.LimitReader(r.Body, 4*1024*1024))
		_ = r.Body.Close()
		if rErr != nil {
			writeErr(w, http.StatusBadRequest, rErr)
			return
		}
		var doc spec.Document
		if strict {
			d, dErr := spec.DecodeStrictDocument(raw)
			if dErr != nil {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
					"error":      dErr.Error(),
					"error_code": "SCHEMA_OUT_OF_BOUNDS",
					"warning":    escapehatch.MandatoryOutOfBoundsWarning,
				})
				return
			}
			doc = d
		} else {
			if err := json.Unmarshal(raw, &doc); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
		}
		rep := spec.ValidateWithOptions(doc, spec.ValidateOptions{Strict: strict})
		if strict && !rep.Valid {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"error":      strings.Join(rep.Errors, "; "),
				"error_code": "SCHEMA_OUT_OF_BOUNDS",
				"warning":    escapehatch.MandatoryOutOfBoundsWarning,
				"report":     rep,
			})
			return
		}
		writeJSON(w, http.StatusOK, rep)
	case rel == "spec/diff" && r.Method == http.MethodPost:
		doc, opts, err := decodeSpecApplyRequest(r)
		if err != nil {
			if isStrictSpecDecodeErr(err) {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
					"error":      err.Error(),
					"error_code": "SCHEMA_OUT_OF_BOUNDS",
					"warning":    escapehatch.MandatoryOutOfBoundsWarning,
				})
				return
			}
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, spec.Diff(spec.Export(s.cfg, s.store), doc, opts.PrunePorts, opts.PruneDomains))
	case rel == "spec/apply" && r.Method == http.MethodPost:
		doc, opts, err := decodeSpecApplyRequest(r)
		if err != nil {
			if isStrictSpecDecodeErr(err) {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
					"error":      err.Error(),
					"error_code": "SCHEMA_OUT_OF_BOUNDS",
					"warning":    escapehatch.MandatoryOutOfBoundsWarning,
				})
				return
			}
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		opts.Orchestrator = s.orch
		rep, err := spec.Apply(r.Context(), s.cfg, s.store, s.portMgr, doc, opts)
		if err != nil {
			if !rep.Validation.Valid {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
					"error":      err.Error(),
					"error_code": "SCHEMA_OUT_OF_BOUNDS",
					"warning":    escapehatch.MandatoryOutOfBoundsWarning,
					"report":     rep,
				})
				return
			}
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "report": rep})
			return
		}
		writeJSON(w, http.StatusOK, rep)
	case rel == "spec/history" && r.Method == http.MethodGet:
		list, err := spec.ListSnapshots(s.cfg.DataDir)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	case rel == "spec/rollback" && r.Method == http.MethodPost:
		var body struct {
			SnapshotID string `json:"snapshot_id"`
			Reload     *bool  `json:"reload"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		reload := true
		if body.Reload != nil {
			reload = *body.Reload
		}
		sum, err := spec.Rollback(r.Context(), s.cfg, s.store, s.portMgr, body.SnapshotID, reload)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"rolled_back": true, "snapshot": sum})
	case rel == "version" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, contract.GetManifest())
	case rel == "components" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.loader.VerifyAll())
	case rel == "rescue/paths" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, backup.ScanDiskLayout(s.cfg.DataDir))
	case rel == "health" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{
			"version":          config.Version,
			"build_date":       contract.BuildDate,
			"contract_version": contract.ContractVersion,
			"components":       contract.Components(),
			"docker_ok":        s.orch.CheckDocker(r.Context()),
			"instances":        len(s.store.ListInstances()),
			"nodes":            len(s.store.ListNodes()),
			"outer_router":     s.portMgr.OuterStatus(),
		})
	case rel == "metrics" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.monitor.Collect(r.Context()))

	case rel == "languages" && r.Method == http.MethodGet:
		snap := s.cfg.Snapshot()
		uiLang := snap.GetUILanguage()
		cliLang := snap.GetCLILanguage()
		customMsgs := map[string]string{}
		var customSt contract.CustomLocaleStatus
		if _, isCustom := contract.ParseCustomLocaleCode(uiLang); isCustom {
			customTarget := contract.CanonicalLocaleCode(uiLang)
			loadedMsgs, st := contract.LoadCustomLocaleMessagesByCode(s.cfg.DataDir, customTarget)
			customSt = st
			if loadedMsgs != nil {
				customMsgs = loadedMsgs
			}
		} else {
			customSt = contract.InspectCustomLocale(s.cfg.DataDir)
		}
		customCat := contract.ScanCustomLocales(s.cfg.DataDir)
		repoSlug := s.cfg.EffectiveRepoSlug()
		resp := map[string]any{
			"current":         snap.Language,
			"ui_language":     uiLang,
			"cli_language":    cliLang,
			"dir":             effectiveLocaleDir(s.cfg.DataDir, uiLang),
			"repo_slug":       repoSlug,
			"repo_url":        config.RepoURL(repoSlug),
			"fallback_chain":  contract.FallbackChain(uiLang),
			"locales_dir":     s.cfg.LocalesDir(),
			"active_scopes":   contract.ActiveScopeVersions(),
			"custom_locale":   customSt,
			"custom_messages": customMsgs,
			"custom_catalog":  customCat,
			"languages":       contract.AnnotatedLocales(s.cfg.DataDir),
			"hebrew_greeting": contract.HebrewGreeting,
			"aether_poem":     ingress.RenderAetherPoemTerminal(),
		}
		if extDoc, extSt := contract.LoadExternalLocalePack(s.cfg.DataDir, uiLang); extSt.Loaded {
			resp["external_status"] = extSt
			resp["external_pack"] = extDoc
		}
		writeJSON(w, http.StatusOK, resp)
	case rel == "languages/template" && r.Method == http.MethodGet:
		raw, err := json.MarshalIndent(contract.DefaultCustomTemplateDocument(), "", "  ")
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		raw = append(raw, '\n')
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="custom.json"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
	case rel == "languages/template/reset" && r.Method == http.MethodPost:
		p, err := contract.ResetCustomLocaleTemplate(s.cfg.DataDir)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":             true,
			"path":           filepath.ToSlash(p),
			"custom_catalog": contract.ScanCustomLocales(s.cfg.DataDir),
		})
	case rel == "languages/download" && r.Method == http.MethodPost:
		s.handleLocaleDownload(w, r)
	case rel == "theme" && r.Method == http.MethodGet:
		s.handleGetTheme(w, r)
	case rel == "theme" && r.Method == http.MethodPut:
		s.handlePutTheme(w, r)
	case rel == "theme/reset" && r.Method == http.MethodPost:
		s.handleResetTheme(w, r)
	case rel == "theme/wallpaper" && r.Method == http.MethodGet:
		s.handleGetWallpaper(w, r)
	case rel == "theme/wallpaper" && r.Method == http.MethodPost:
		s.handleUploadWallpaper(w, r)
	case rel == "theme/wallpaper" && r.Method == http.MethodDelete:
		s.handleDeleteWallpaper(w, r)
	case rel == "panel-config" && r.Method == http.MethodGet:
		snap := s.cfg.Snapshot()
		uiLang := snap.GetUILanguage()
		writeJSON(w, http.StatusOK, map[string]any{
			"language":                      snap.Language,
			"ui_language":                   uiLang,
			"cli_language":                  snap.GetCLILanguage(),
			"dir":                           effectiveLocaleDir(s.cfg.DataDir, uiLang),
			"custom_locale":                 contract.InspectCustomLocale(s.cfg.DataDir),
			"custom_catalog":                contract.ScanCustomLocales(s.cfg.DataDir),
			"edition":                       snap.Edition,
			"proxy_edition":                 s.cfg.GetProxyEdition(),
			"runtime_edition":               s.cfg.GetRuntimeEdition(),
			"image_registry_mirror":         snap.ImageRegistryMirror,
			"custom_core_urls":              snap.CustomCoreURLs,
			"app_store_disclaimer_accepted": snap.AppStore.DisclaimerAccepted,
			"node_role":                     snap.NodeRole,
			"node_id":                       snap.NodeID,
			"node_region":                   snap.NodeRegion,
			"master_endpoint":               snap.MasterEndpoint,
			"panel_mode":                    snap.PanelMode,
			"panel_tls_tier":                snap.PanelTLSTier,
			"panel_tls_domain":              snap.PanelTLSDomain,
			"panel_path":                    snap.EffectivePanelPath(),
			"sub_path":                      snap.EffectiveSubPath(),
			"sub_token":                     snap.SubToken,
			"sub_base":                      snap.SubBaseURL,
			"api_key_mask":                  snap.GetAPIKeyMask(),
			"allowed_hosts":                 snap.AllowedHosts,
			"decoy_mode":                    snap.DecoyMode,
			"listen_addr":                   snap.ListenAddr,
			"effective_listen":              s.cfg.EffectiveListenAddr(),
			"uses_tls":                      s.cfg.UsesTLS(),
			"initialized":                   snap.Initialized,
			"repo_slug":                     s.cfg.EffectiveRepoSlug(),
			"repo_url":                      config.RepoURL(s.cfg.EffectiveRepoSlug()),
			"default_repo_slug":             config.EffectiveDefaultRepoSlug(),
		})
	case rel == "panel-config" && r.Method == http.MethodPut:
		var body struct {
			Language       string  `json:"language"`
			UILanguage     string  `json:"ui_language"`
			CLILanguage    string  `json:"cli_language"`
			Edition        string  `json:"edition"`
			ProxyEdition   string  `json:"proxy_edition"`
			RuntimeEdition string  `json:"runtime_edition"`
			NodeRole       string  `json:"node_role"`
			NodeID         *string `json:"node_id"`
			NodeRegion     *string `json:"node_region"`
			MasterEndpoint *string `json:"master_endpoint"`
			PanelMode      string  `json:"panel_mode"`
			PanelTLSTier   string  `json:"panel_tls_tier"`
			PanelTLSDomain *string `json:"panel_tls_domain"`
			RepoSlug       *string `json:"repo_slug"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		for _, candidate := range []string{body.Language, body.UILanguage, body.CLILanguage} {
			if err := validateRequestedLang(candidate); err != nil {
				writeErrCode(w, http.StatusBadRequest, "INVALID_LOCALE", err)
				return
			}
		}
		if body.NodeRole != "" {
			if _, ok := config.NormalizeNodeRole(body.NodeRole); !ok {
				writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid node_role %q", body.NodeRole))
				return
			}
		}
		if body.PanelMode != "" {
			switch body.PanelMode {
			case config.PanelModeRandomHighPort, config.PanelModePort443Sync, config.PanelModeLocalhostOnly, config.PanelModeHeadlessCLI:
			default:
				writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid panel_mode %q", body.PanelMode))
				return
			}
		}
		if body.PanelTLSTier != "" {
			switch body.PanelTLSTier {
			case config.TLSTierSelfSigned, config.TLSTierIPCert, config.TLSTierDomainACME, config.TLSTierNone:
			default:
				writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid panel_tls_tier %q", body.PanelTLSTier))
				return
			}
		}
		var nextRepoSlug string
		hasRepoUpdate := false
		if body.RepoSlug != nil {
			rawSlug := strings.TrimSpace(*body.RepoSlug)
			if rawSlug == "" || strings.EqualFold(rawSlug, "reset") || strings.EqualFold(rawSlug, "default") {
				nextRepoSlug = config.EffectiveDefaultRepoSlug()
				hasRepoUpdate = true
			} else {
				cleanSlug, err := config.ValidateRepoSlug(rawSlug)
				if err != nil {
					writeErrCode(w, http.StatusBadRequest, "INVALID_REPO_SLUG", err)
					return
				}
				nextRepoSlug = cleanSlug
				hasRepoUpdate = true
			}
		}

		var prevMode, prevAddr, prevDom, newMode, newTier, newDomain, newRole string
		var restartRequired bool
		if err := s.cfg.Update(func(c *config.Config) error {
			prevMode = c.PanelMode
			prevAddr = c.EffectiveListenAddr()
			prevDom = c.PanelTLSDomain
			prevTier := c.PanelTLSTier

			if body.Language != "" {
				c.Language = normalizeLang(body.Language)
			}
			if body.UILanguage != "" {
				if strings.EqualFold(body.UILanguage, "clear") || strings.EqualFold(body.UILanguage, "default") {
					c.UILanguage = ""
				} else {
					c.UILanguage = normalizeLang(body.UILanguage)
				}
			}
			if body.CLILanguage != "" {
				if strings.EqualFold(body.CLILanguage, "clear") || strings.EqualFold(body.CLILanguage, "default") {
					c.CLILanguage = ""
				} else {
					c.CLILanguage = normalizeLang(body.CLILanguage)
				}
			}
			if body.ProxyEdition == config.EditionStandard || body.ProxyEdition == config.EditionFull {
				c.ProxyEdition = body.ProxyEdition
			}
			if body.RuntimeEdition == config.EditionStandard || body.RuntimeEdition == config.EditionFull {
				c.RuntimeEdition = body.RuntimeEdition
			}
			if body.ProxyEdition != "" || body.RuntimeEdition != "" {
				c.SyncAggregateEdition()
			} else if body.Edition == config.EditionStandard || body.Edition == config.EditionFull {
				c.Edition = body.Edition
				c.ProxyEdition = body.Edition
				c.RuntimeEdition = body.Edition
			}
			if body.NodeRole != "" {
				if rNorm, ok := config.NormalizeNodeRole(body.NodeRole); ok {
					c.NodeRole = rNorm
				}
			}
			if body.NodeID != nil && strings.TrimSpace(*body.NodeID) != "" {
				c.NodeID = strings.TrimSpace(*body.NodeID)
			}
			if body.NodeRegion != nil {
				c.NodeRegion = strings.TrimSpace(*body.NodeRegion)
			}
			if body.MasterEndpoint != nil {
				c.MasterEndpoint = strings.TrimRight(strings.TrimSpace(*body.MasterEndpoint), "/")
			}
			if body.PanelMode != "" {
				c.PanelMode = body.PanelMode
			}
			if body.PanelTLSTier != "" {
				c.PanelTLSTier = body.PanelTLSTier
			}
			if body.PanelTLSDomain != nil {
				c.PanelTLSDomain = strings.TrimSpace(*body.PanelTLSDomain)
			}
			if hasRepoUpdate {
				c.RepoSlug = nextRepoSlug
			}
			c.ReconcilePanelMode()
			if c.PanelTLSDomain != prevDom || c.PanelTLSTier != prevTier {
				c.PanelTLSCert = ""
				c.PanelTLSKey = ""
			}
			newMode = c.PanelMode
			newTier = c.PanelTLSTier
			newDomain = c.PanelTLSDomain
			newRole = c.NodeRole
			return nil
		}); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}

		if s.portMgr != nil {
			if newMode == config.PanelModePort443Sync && newDomain != "" {
				_, _ = s.portMgr.EnsureManagedPortRule(r.Context(), 443, "tcp", model.PortRule{
					ID:         "pr-panel-443",
					Name:       "umbramux-panel-443",
					Enabled:    true,
					SNI:        newDomain,
					CertDomain: newDomain,
					TargetType: "panel_backend",
					Target:     "panel",
				}, true)
				if prevDom != newDomain {
					if _, hasMid := s.store.GetInstance(portmgr.MidNginxInstanceID); hasMid {
						_, _ = s.portMgr.ApplyMidNginx(r.Context(), true)
					}
				}
			} else if prevMode == config.PanelModePort443Sync && (newMode != config.PanelModePort443Sync || newDomain == "") {
				_, _ = s.portMgr.DeleteRule(443, "tcp", "pr-panel-443")
				_ = s.portMgr.SyncOuterRouter(r.Context())
				if _, hasMid := s.store.GetInstance(portmgr.MidNginxInstanceID); hasMid {
					_, _ = s.portMgr.ApplyMidNginx(r.Context(), true)
				}
			}
		}
		snapOut := s.cfg.Snapshot()
		restartRequired = (prevMode != newMode || prevAddr != s.cfg.EffectiveListenAddr())
		writeJSON(w, http.StatusOK, map[string]any{
			"updated":          true,
			"language":         snapOut.Language,
			"ui_language":      snapOut.GetUILanguage(),
			"cli_language":     snapOut.GetCLILanguage(),
			"dir":              effectiveLocaleDir(s.cfg.DataDir, snapOut.GetUILanguage()),
			"node_role":        newRole,
			"panel_mode":       newMode,
			"panel_tls_tier":    newTier,
			"panel_tls_domain":  newDomain,
			"repo_slug":         s.cfg.EffectiveRepoSlug(),
			"repo_url":          config.RepoURL(s.cfg.EffectiveRepoSlug()),
			"default_repo_slug": config.EffectiveDefaultRepoSlug(),
			"restart_required":  restartRequired,
		})
	case rel == "modules" && r.Method == http.MethodGet:
		cat := model.Category(r.URL.Query().Get("category"))
		ed := r.URL.Query().Get("edition")
		writeJSON(w, http.StatusOK, s.reg.ListByEdition(cat, ed))
	case len(parts) == 3 && parts[0] == "modules" && parts[2] == "tags" && r.Method == http.MethodGet:
		tags, err := s.reg.FetchUpstreamTags(r.Context(), parts[1])
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		spec, _ := s.reg.Get(parts[1])
		writeJSON(w, http.StatusOK, map[string]any{"module_id": parts[1], "default_tag": spec.DefaultTag, "tags": tags, "notes": spec.VersionNotes})

	case rel == "diagnostics/keys" && r.Method == http.MethodGet:
		configured := map[string]bool{}
		for k, v := range s.cfg.GetProbeAPIKeys() {
			configured[k] = strings.TrimSpace(v) != ""
		}
		writeJSON(w, http.StatusOK, map[string]any{"configured": configured})
	case rel == "diagnostics/keys" && r.Method == http.MethodPut:
		var body map[string]string
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := s.cfg.Update(func(c *config.Config) error {
			if c.ProbeAPIKeys == nil {
				c.ProbeAPIKeys = map[string]string{}
			}
			for _, allowed := range []string{"ipapi_is", "abuseipdb", "globalping", "ipinfo"} {
				if v, exists := body[allowed]; exists {
					v = strings.TrimSpace(v)
					if v == "" {
						delete(c.ProbeAPIKeys, allowed)
					} else {
						c.ProbeAPIKeys[allowed] = v
					}
				}
			}
			return nil
		}); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"updated": true})

	case IsFeatureRoute(rel):
		if s.features == nil || !s.features.HandleFeature(w, r, rel) {
			writeJSON(w, http.StatusNotImplemented, map[string]any{
				"error":     "optional component umbramux-features is not installed (umbramux-core operates normally)",
				"component": contract.CompUmbramuxFeatures,
				"installed": false,
				"action":    rel,
			})
		}

	case rel == "fleet/info" && r.Method == http.MethodGet:
		s.handleFleetInfo(w, r)
	case rel == "servers/topology" && r.Method == http.MethodGet:
		s.handleServersTopology(w, r)
	case len(parts) == 3 && parts[0] == "servers" && parts[2] == "policy" && r.Method == http.MethodPut:
		s.handleUpdateServerPolicy(w, r, parts[1])
	case len(parts) == 3 && parts[0] == "fleet" && parts[1] == "sub" && r.Method == http.MethodGet:
		s.handleFleetSubscription(w, r, parts[2])
	case rel == "fleet/batch-apply" && r.Method == http.MethodPost:
		s.handleFleetBatchApply(w, r)
	case rel == "fleet/certs/distribute" && r.Method == http.MethodPost:
		s.handleFleetCertDistribute(w, r)

	case rel == "servers" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, sanitizeServers(s.store.ListServers()))
	case rel == "servers" && r.Method == http.MethodPost:
		var srv model.ServerNode
		if err := decodeJSON(r, &srv); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if srv.ID == "" {
			srv.ID = "vps-" + config.RandomHex(3)
		}
		if srv.ID == "local" {
			srv.IsLocal = true
		} else {
			srv.IsLocal = false
			srv.Role = model.NormalizeServerRole(srv.Role)
			srv.DisclosureLevel = model.NormalizeDisclosureLevel(srv.DisclosureLevel)
			srv.ReverseControlScope = model.NormalizeReverseControlScope(srv.ReverseControlScope)
			srv.AllowReverseControl = srv.ReverseControlScope != model.ReverseScopeNone
			if sc, ok := config.NormalizeTokenScope(srv.TokenScope); ok {
				srv.TokenScope = sc
			}
			normURL, err := normalizeRemoteAPIURL(srv.APIURL)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			srv.APIURL = normURL
			if srv.Host == "" {
				srv.Host = srv.APIURL
			}
			if srv.DockerHost == "" {
				srv.DockerHost = "remote-api"
			}
		}
		if err := s.store.UpsertServer(srv); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		saved, _ := s.store.GetServer(srv.ID)
		writeJSON(w, http.StatusCreated, sanitizeServers([]model.ServerNode{saved})[0])
	case len(parts) == 2 && parts[0] == "servers" && r.Method == http.MethodDelete:
		if err := s.store.DeleteServer(parts[1]); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"deleted": parts[1]})
	case len(parts) == 3 && parts[0] == "servers" && parts[2] == "ping" && r.Method == http.MethodPost:
		res, err := s.pingRemoteServer(r.Context(), parts[1])
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)

	case rel == "identities" && r.Method == http.MethodGet:
		q := r.URL.Query()
		if q.Get("paginated") == "1" || q.Get("page") != "" || q.Get("page_size") != "" || q.Get("search") != "" || q.Get("status") != "" || q.Get("tag") != "" {
			pageNum, _ := strconv.Atoi(q.Get("page"))
			pageSz, _ := strconv.Atoi(q.Get("page_size"))
			writeJSON(w, http.StatusOK, s.traffic.QueryIdentities(traffic.IdentityQuery{
				InstanceID: q.Get("instance_id"),
				Search:     q.Get("search"),
				Status:     q.Get("status"),
				Protocol:   q.Get("protocol"),
				Tag:        q.Get("tag"),
				Page:       pageNum,
				PageSize:   pageSz,
				SortBy:     q.Get("sort_by"),
				SortDesc:   q.Get("sort_desc") == "1" || strings.EqualFold(q.Get("sort_desc"), "true"),
			}))
			return
		}
		writeJSON(w, http.StatusOK, s.store.ListIdentities(q.Get("instance_id")))
	case rel == "identities/query" && r.Method == http.MethodGet:
		q := r.URL.Query()
		pageNum, _ := strconv.Atoi(q.Get("page"))
		pageSz, _ := strconv.Atoi(q.Get("page_size"))
		writeJSON(w, http.StatusOK, s.traffic.QueryIdentities(traffic.IdentityQuery{
			InstanceID: q.Get("instance_id"),
			Search:     q.Get("search"),
			Status:     q.Get("status"),
			Protocol:   q.Get("protocol"),
			Tag:        q.Get("tag"),
			Page:       pageNum,
			PageSize:   pageSz,
			SortBy:     q.Get("sort_by"),
			SortDesc:   q.Get("sort_desc") == "1" || strings.EqualFold(q.Get("sort_desc"), "true"),
		}))
	case rel == "identities/stats" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.traffic.IdentityRepoStats())
	case rel == "identities/delta" && r.Method == http.MethodGet:
		q := r.URL.Query()
		sinceRev, _ := strconv.ParseInt(q.Get("since_revision"), 10, 64)
		lim, _ := strconv.Atoi(q.Get("limit"))
		writeJSON(w, http.StatusOK, s.traffic.DeltaChangesSince(sinceRev, lim))
	case rel == "identities/delta-sync" && r.Method == http.MethodPost:
		var req traffic.DeltaSyncRequest
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, s.traffic.ApplyDeltaSync(r.Context(), req))
	case rel == "identities" && r.Method == http.MethodPost:
		var req traffic.CreateIdentityRequest
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		ident, err := s.traffic.CreateIdentity(r.Context(), req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, ident)
	case rel == "identities/poll" && r.Method == http.MethodPost:
		writeJSON(w, http.StatusOK, s.traffic.PollTraffic(r.Context()))
	case len(parts) == 2 && parts[0] == "identities" && r.Method == http.MethodPut:
		var req traffic.UpdateIdentityRequest
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		ident, err := s.traffic.UpdateIdentity(r.Context(), parts[1], req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, ident)
	case len(parts) == 2 && parts[0] == "identities" && r.Method == http.MethodDelete:
		if err := s.traffic.DeleteIdentity(r.Context(), parts[1]); err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"deleted": parts[1]})
	case len(parts) == 3 && parts[0] == "identities" && parts[2] == "reset" && r.Method == http.MethodPost:
		ident, err := s.traffic.ResetTraffic(r.Context(), parts[1], "")
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, ident)
	case len(parts) == 3 && parts[0] == "identities" && parts[2] == "usage" && r.Method == http.MethodPost:
		var body struct {
			UpBytes   int64 `json:"up_bytes"`
			DownBytes int64 `json:"down_bytes"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		ident, autoDis, err := s.traffic.RecordUsage(r.Context(), parts[1], body.UpBytes, body.DownBytes)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"identity": ident, "auto_disabled": autoDis})
	case len(parts) == 3 && parts[0] == "identities" && parts[2] == "link" && r.Method == http.MethodGet:
		uri, err := s.traffic.IdentityShareLink(parts[1])
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"id": parts[1], "uri": uri})
	case len(parts) == 3 && parts[0] == "identities" && parts[2] == "qr" && r.Method == http.MethodGet:
		uri, err := s.traffic.IdentityShareLink(parts[1])
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		qr, err := qrcode.Encode(uri)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if r.URL.Query().Get("format") == "svg" {
			w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, qr.ToSVG(6))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":  parts[1],
			"uri": uri,
			"svg": qr.ToSVG(6),
		})

	default:
		return false
	}
	return true
}
