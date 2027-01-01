package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/umbramux/umbramux/notices"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/appstore"
	"github.com/umbramux/umbramux/umbramux-core/config"
)

type announcementCacheEntry struct {
	Markdown      string                 `json:"markdown"`
	SourceURL     string                 `json:"source_url"`
	FetchedAt     string                 `json:"fetched_at"`
	NextRefreshAt string                 `json:"next_refresh_at,omitempty"`
	AlertState    announcementAlertState `json:"alert_state,omitempty"`
}

func (s *Server) SetAnnouncementClientForTest(client *http.Client, rawURL string) {
	s.noticeMu.Lock()
	defer s.noticeMu.Unlock()
	s.noticeHTTPClient = client
	s.noticeURL = strings.TrimSpace(rawURL)
	s.noticeCached = nil
}

func (s *Server) resolveAnnouncementURL() (string, *http.Client, bool) {
	s.noticeMu.RLock()
	testClient := s.noticeHTTPClient
	testURL := s.noticeURL
	s.noticeMu.RUnlock()

	if testURL != "" {
		return testURL, testClient, testClient != nil
	}
	if envURL := strings.TrimSpace(os.Getenv("UMBRAMUX_ANNOUNCEMENT_URL")); envURL != "" {
		return envURL, testClient, testClient != nil
	}
	repoSlug := s.cfg.EffectiveRepoSlug()
	return config.RepoURL(repoSlug) + "/raw/main/notices/announcement.md", testClient, testClient != nil
}

func (s *Server) announcementVaultPath() string {
	return filepath.Join(s.cfg.CacheDir(), "announcement.vault")
}

func (s *Server) announcementVaultSecret() string {
	snap := s.cfg.Snapshot()
	return snap.APIToken + "|" + s.cfg.DataDir
}

func cloneAnnouncementCacheEntry(src *announcementCacheEntry) *announcementCacheEntry {
	if src == nil {
		return nil
	}
	cp := *src
	cp.AlertState.DismissedIDs = append([]string(nil), src.AlertState.DismissedIDs...)
	cp.AlertState.UnreadQueue = append([]StoredUnreadNotice(nil), src.AlertState.UnreadQueue...)
	return &cp
}

func (s *Server) loadAnnouncementCache() *announcementCacheEntry {
	s.noticeMu.RLock()
	if s.noticeCached != nil {
		cp := cloneAnnouncementCacheEntry(s.noticeCached)
		s.noticeMu.RUnlock()
		return cp
	}
	s.noticeMu.RUnlock()

	raw, err := os.ReadFile(s.announcementVaultPath())
	if err != nil {
		return nil
	}
	var entry announcementCacheEntry
	if err := openNoticeVault(raw, s.announcementVaultSecret(), &entry); err != nil {
		return nil
	}
	s.noticeMu.Lock()
	s.noticeCached = cloneAnnouncementCacheEntry(&entry)
	s.noticeMu.Unlock()
	return cloneAnnouncementCacheEntry(&entry)
}

func (s *Server) saveAnnouncementCache(entry announcementCacheEntry) {
	s.noticeMu.Lock()
	s.noticeCached = cloneAnnouncementCacheEntry(&entry)
	s.noticeMu.Unlock()

	vaultPath := s.announcementVaultPath()
	_ = os.MkdirAll(filepath.Dir(vaultPath), 0o755)
	if sealed, err := sealNoticeVault(entry, s.announcementVaultSecret()); err == nil {
		_ = os.WriteFile(vaultPath, sealed, 0o600)
	}
}

func (s *Server) handleNoticesDevStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"version":    config.Version,
		"build_date": contract.BuildDate,
		"markdown":   notices.EmbeddedDevStatus(),
		"source":     "embedded",
		"file":       "notices/dev-status.md",
	})
}

func (s *Server) buildAnnouncementPayload(ctx context.Context, force bool) map[string]any {
	snap := s.cfg.Snapshot()
	enabled := snap.AnnouncementsEnabled
	popupLevel := NormalizeAnnouncementLevel(snap.AnnouncementPopupLevel)
	cooldownHours := NormalizeAnnouncementCooldownHours(snap.AnnouncementCooldownHours)
	repoSlug := s.cfg.EffectiveRepoSlug()
	srcURL, testClient, usingTestClient := s.resolveAnnouncementURL()
	cached := s.loadAnnouncementCache()
	now := time.Now().UTC()

	var alertState announcementAlertState
	if cached != nil {
		alertState = cached.AlertState
	}

	resp := map[string]any{
		"enabled":             enabled,
		"popup_level":         popupLevel,
		"cooldown_hours":      cooldownHours,
		"poll_interval_hours": "3-4",
		"max_bytes":           maxAnnouncementBytes,
		"max_unread":          maxUnreadAnnouncements,
		"storage_encrypted":   true,
		"repo_slug":           repoSlug,
		"source_url":          srcURL,
		"markdown":            "",
		"cached":              false,
	}

	currentRaw := ""
	if cached != nil {
		currentRaw = cached.Markdown
		resp["fetched_at"] = cached.FetchedAt
		resp["cached"] = true
		if cached.NextRefreshAt != "" {
			resp["next_refresh_at"] = cached.NextRefreshAt
		} else if t, err := time.Parse(time.RFC3339, cached.FetchedAt); err == nil {
			resp["next_refresh_at"] = t.Add(announcementMinPoll).UTC().Format(time.RFC3339)
		}
	}

	needFetch := false
	if force {
		needFetch = true
		if !usingTestClient && cached != nil && cached.FetchedAt != "" {
			if t, err := time.Parse(time.RFC3339, cached.FetchedAt); err == nil && now.Sub(t) < 10*time.Second {
				needFetch = false
			}
		}
	} else if enabled {
		if cached == nil {
			needFetch = true
		} else if cached.NextRefreshAt != "" {
			if nextAt, err := time.Parse(time.RFC3339, cached.NextRefreshAt); err != nil || !now.Before(nextAt) {
				needFetch = true
			}
		} else if t, err := time.Parse(time.RFC3339, cached.FetchedAt); err != nil || now.Sub(t) >= announcementMinPoll {
			needFetch = true
		}
	}

	if needFetch && !usingTestClient {
		if _, err := appstore.ValidateSourceURL(srcURL); err != nil {
			resp["error"] = err.Error()
			needFetch = false
		} else if err := validateAnnouncementURL(srcURL); err != nil {
			resp["error"] = err.Error()
			needFetch = false
		}
	}

	if needFetch {
		client := testClient
		if client == nil {
			client = appstore.NewSafeHTTPClient(15 * time.Second)
			baseCheck := client.CheckRedirect
			client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
				if baseCheck != nil {
					if err := baseCheck(req, via); err != nil {
						return err
					}
				}
				if err := validateAnnouncementURL(req.URL.String()); err != nil {
					return fmt.Errorf("announcement redirect blocked: %w", err)
				}
				return nil
			}
		}
		md, err := fetchAnnouncementMarkdown(ctx, client, srcURL)
		if err != nil {
			resp["error"] = err.Error()
		} else {
			parsedNew := ParseAnnouncement(md, config.Version, contract.BuildDate)
			alertState.UnreadQueue = upsertUnreadQueue(alertState.UnreadQueue, alertState.DismissedIDs, parsedNew, now)
			nextAt := now.Add(randomAnnouncementPollInterval()).UTC().Format(time.RFC3339)
			entry := announcementCacheEntry{
				Markdown:      md,
				SourceURL:     srcURL,
				FetchedAt:     now.Format(time.RFC3339),
				NextRefreshAt: nextAt,
				AlertState:    alertState,
			}
			s.saveAnnouncementCache(entry)
			currentRaw = md
			resp["fetched_at"] = entry.FetchedAt
			resp["next_refresh_at"] = nextAt
			resp["cached"] = false
			delete(resp, "error")
		}
	}

	meta := ParseAnnouncement(currentRaw, config.Version, contract.BuildDate)
	decision := EvaluateAnnouncementAlert(meta, enabled, popupLevel, cooldownHours, alertState, now)

	unread := alertState.UnreadQueue
	if unread == nil {
		unread = []StoredUnreadNotice{}
	}
	resp["markdown"] = meta.Body
	resp["meta"] = meta
	resp["unread"] = unread
	resp["alert"] = decision
	resp["local_version"] = config.Version
	resp["local_build_date"] = contract.BuildDate
	return resp
}

func (s *Server) handleNoticesAnnouncement(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("force") == "1" || strings.EqualFold(r.URL.Query().Get("force"), "true")
	writeJSON(w, http.StatusOK, s.buildAnnouncementPayload(r.Context(), force))
}

func (s *Server) handleNoticesAnnouncementSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled       *bool `json:"enabled"`
		PopupLevel    *int  `json:"popup_level"`
		CooldownHours *int  `json:"cooldown_hours"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var triggerFetch bool
	if err := s.cfg.Update(func(c *config.Config) error {
		if body.Enabled != nil {
			wasEnabled := c.AnnouncementsEnabled
			c.AnnouncementsEnabled = *body.Enabled
			if !wasEnabled && *body.Enabled {
				triggerFetch = true
			}
		}
		if body.PopupLevel != nil {
			c.AnnouncementPopupLevel = NormalizeAnnouncementLevel(*body.PopupLevel)
		}
		if body.CooldownHours != nil {
			c.AnnouncementCooldownHours = NormalizeAnnouncementCooldownHours(*body.CooldownHours)
		}
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, s.buildAnnouncementPayload(r.Context(), triggerFetch))
}

func (s *Server) handleNoticesAnnouncementAck(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID     string `json:"id"`
		Tier   string `json:"tier"`
		Action string `json:"action"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	id := strings.TrimSpace(body.ID)
	if id != "" && !isValidNoticeID(id) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid announcement id"))
		return
	}
	tier := strings.ToLower(strings.TrimSpace(body.Tier))
	if tier != "security" {
		tier = "general"
	}
	action := strings.ToLower(strings.TrimSpace(body.Action))
	if action != "shown" && action != "dismiss" && action != "dismiss_all" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid action"))
		return
	}

	now := time.Now().UTC().Format(time.RFC3339)
	entry := s.loadAnnouncementCache()
	if entry == nil {
		entry = &announcementCacheEntry{}
	}
	if action == "shown" || action == "dismiss" {
		if tier == "security" {
			entry.AlertState.LastSecurityPopupAt = now
		} else {
			entry.AlertState.LastGeneralPopupAt = now
		}
	}
	if action == "dismiss" && id != "" {
		entry.AlertState.DismissedIDs = appendDismissedNoticeID(entry.AlertState.DismissedIDs, id)
		entry.AlertState.UnreadQueue = removeFromUnreadQueue(entry.AlertState.UnreadQueue, id)
	}
	if action == "dismiss_all" {
		for _, item := range entry.AlertState.UnreadQueue {
			entry.AlertState.DismissedIDs = appendDismissedNoticeID(entry.AlertState.DismissedIDs, item.ID)
		}
		entry.AlertState.UnreadQueue = nil
	}
	s.saveAnnouncementCache(*entry)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"action":       action,
		"tier":         tier,
		"id":           id,
		"unread_count": len(entry.AlertState.UnreadQueue),
		"recorded_at":  now,
	})
}

func fetchAnnouncementMarkdown(ctx context.Context, client *http.Client, rawURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Umbramux/"+config.Version)
	req.Header.Set("Accept", "text/plain, text/markdown;q=0.9, */*;q=0.5")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnnouncementBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxAnnouncementBytes {
		return "", fmt.Errorf("announcement exceeds %d byte safety limit", maxAnnouncementBytes)
	}
	if err := validateAnnouncementUTF8(data); err != nil {
		return "", err
	}
	return sanitizeAnnouncementText(string(data)), nil
}
