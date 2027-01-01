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

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/appstore"
	"github.com/umbramux/umbramux/umbramux-core/config"
)

const maxLocaleDownloadBytes = 2 << 20

func (s *Server) SetLocaleDownloaderForTest(client *http.Client, baseURL string) {
	s.localeMu.Lock()
	defer s.localeMu.Unlock()
	s.localeHTTPClient = client
	s.localeBaseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
}

func (s *Server) handleLocaleDownload(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code      string `json:"code"`
		SourceURL string `json:"source_url"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	rawCode := strings.TrimSpace(body.Code)
	if rawCode == "" {
		writeErrCode(w, http.StatusBadRequest, "INVALID_LOCALE", fmt.Errorf("code is required"))
		return
	}
	canon := contract.CanonicalLocaleCode(rawCode)
	if strings.HasPrefix(canon, "custom") {
		writeErrCode(w, http.StatusBadRequest, "INVALID_LOCALE", fmt.Errorf("custom locale packs must be placed directly under %s", filepath.ToSlash(contract.NewLayout(s.cfg.DataDir).CustomLocalesDir())))
		return
	}

	s.localeMu.RLock()
	testClient := s.localeHTTPClient
	testBaseURL := s.localeBaseURL
	s.localeMu.RUnlock()

	var candidates []string
	usingTestClient := testClient != nil
	if customURL := strings.TrimSpace(body.SourceURL); customURL != "" {
		if !usingTestClient {
			if _, err := appstore.ValidateSourceURL(customURL); err != nil {
				writeErrCode(w, http.StatusBadRequest, "INVALID_SOURCE_URL", err)
				return
			}
		}
		candidates = []string{customURL}
	} else if testBaseURL != "" {
		candidates = []string{
			testBaseURL + "/umbramux-locale-" + canon + ".json",
			testBaseURL + "/" + canon + ".json",
		}
	} else if envBase := strings.TrimRight(strings.TrimSpace(os.Getenv("UMBRAMUX_LOCALE_BASE_URL")), "/"); envBase != "" {
		if !usingTestClient {
			if _, err := appstore.ValidateSourceURL(envBase); err != nil {
				writeErrCode(w, http.StatusBadRequest, "INVALID_SOURCE_URL", err)
				return
			}
		}
		candidates = []string{
			envBase + "/umbramux-locale-" + canon + ".json",
			envBase + "/" + canon + ".json",
		}
	} else {
		repoSlug := s.cfg.EffectiveRepoSlug()
		candidates = []string{
			"https://github.com/" + repoSlug + "/releases/latest/download/umbramux-locale-" + canon + ".json",
			"https://raw.githubusercontent.com/" + repoSlug + "/main/locales/" + canon + ".json",
		}
	}

	client := testClient
	if client == nil {
		client = appstore.NewSafeHTTPClient(15 * time.Second)
	}

	var rawBytes []byte
	var fetchedURL string
	var lastErr error
	for _, u := range candidates {
		b, err := fetchLocalePackBytes(r.Context(), client, u)
		if err == nil {
			rawBytes = b
			fetchedURL = u
			lastErr = nil
			break
		}
		lastErr = err
	}
	if lastErr != nil {
		writeErrCode(w, http.StatusBadGateway, "LOCALE_DOWNLOAD_FAILED", lastErr)
		return
	}

	defaultFB := "en-US"
	if canon == "zh-TW" {
		defaultFB = "zh-CN"
	} else if canon == "ms-MY" {
		defaultFB = "id-ID"
	}
	destPath := filepath.Join(contract.NewLayout(s.cfg.DataDir).LocalesDir(), canon+".json")
	_, guardSt := contract.ValidateLocalePackBytes(rawBytes, destPath, contract.LocaleDir(canon), defaultFB)
	if guardSt.Status == "invalid" || !guardSt.Loaded {
		errMsg := guardSt.Error
		if errMsg == "" {
			errMsg = "downloaded locale pack contained no active valid keys"
		}
		writeErrCode(w, http.StatusUnprocessableEntity, "INVALID_LOCALE_PACK", fmt.Errorf("%s", errMsg))
		return
	}

	s.localeMu.Lock()
	writeErr := writeLocaleFileAtomic(destPath, canon, rawBytes)
	s.localeMu.Unlock()
	if writeErr != nil {
		writeErrCode(w, http.StatusInternalServerError, "LOCALE_WRITE_FAILED", writeErr)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"code":         canon,
		"url":          fetchedURL,
		"path":         filepath.ToSlash(destPath),
		"guard_status": guardSt,
	})
}

func writeLocaleFileAtomic(destPath, canon string, rawBytes []byte) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	tmpFile, err := os.CreateTemp(filepath.Dir(destPath), canon+".*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(rawBytes); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmpFile.Chmod(0o644); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func fetchLocalePackBytes(ctx context.Context, client *http.Client, targetURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "umbramux/"+config.Version)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("HTTP 404 from %s (if the repository is private or host is offline, place the locale JSON in /opt/umbramux/locales/ or use UMBRAMUX_LOCALE_BUNDLE)", targetURL)
		}
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, targetURL)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxLocaleDownloadBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxLocaleDownloadBytes {
		return nil, fmt.Errorf("locale pack exceeds 2 MiB safety limit")
	}
	return raw, nil
}
