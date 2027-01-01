package internal_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/umbramux-core/backup"
	"github.com/umbramux/umbramux/umbramux-core/config"
)

func TestRepoSlugValidationAndRuntimeSwitch(t *testing.T) {
	validCases := []string{
		"AUTCP/Umbramux",
		"example-org/umbramux-staging",
		"user_1/repo.name-2",
	}
	for _, tc := range validCases {
		got, err := config.ValidateRepoSlug(tc)
		if err != nil || got != tc {
			t.Fatalf("ValidateRepoSlug(%q) = (%q, %v), want (%q, nil)", tc, got, err, tc)
		}
	}

	invalidCases := []string{
		"",
		"only-owner",
		"a/b/c",
		"https://evil.example/a/b",
		"owner/../repo",
		"owner/repo?foo=bar",
		"-bad/repo",
		"owner/-bad",
		"owner/repo with space",
	}
	for _, tc := range invalidCases {
		if got, err := config.ValidateRepoSlug(tc); err == nil {
			t.Fatalf("ValidateRepoSlug(%q) unexpectedly succeeded with %q", tc, got)
		}
	}

	st := newTestStack(t)
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	panel := st.cfg.EffectivePanelPath()
	rootKey := st.cfg.APIToken

	putPanelConfig := func(payload map[string]any) (int, map[string]any) {
		t.Helper()
		rawBody, _ := json.Marshal(payload)
		req, err := http.NewRequest(http.MethodPut, ts.URL+panel+"/api/admin/panel-config", bytes.NewReader(rawBody))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+rootKey)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		var out map[string]any
		_ = json.Unmarshal(b, &out)
		return resp.StatusCode, out
	}

	code, res := putPanelConfig(map[string]any{"repo_slug": "example-org/Umbramux-Dev"})
	if code != http.StatusOK || res["repo_slug"] != "example-org/Umbramux-Dev" {
		t.Fatalf("PUT panel-config valid repo_slug -> %d %v", code, res)
	}
	if st.cfg.EffectiveRepoSlug() != "example-org/Umbramux-Dev" {
		t.Fatalf("EffectiveRepoSlug = %q, want example-org/Umbramux-Dev", st.cfg.EffectiveRepoSlug())
	}

	codeBad, resBad := putPanelConfig(map[string]any{"repo_slug": "https://phishing.example/a/b"})
	if codeBad != http.StatusBadRequest || resBad["error_code"] != "INVALID_REPO_SLUG" {
		t.Fatalf("PUT panel-config invalid repo_slug -> %d %v, want 400 INVALID_REPO_SLUG", codeBad, resBad)
	}

	codeReset, resReset := putPanelConfig(map[string]any{"repo_slug": "reset"})
	if codeReset != http.StatusOK || resReset["repo_slug"] != config.EffectiveDefaultRepoSlug() {
		t.Fatalf("PUT panel-config reset repo_slug -> %d %v, want %q", codeReset, resReset, config.EffectiveDefaultRepoSlug())
	}
}

func TestConsoleContainerNameFlagInjectionBlocked(t *testing.T) {
	st := newTestStack(t)
	_ = st.cfg.Update(func(c *config.Config) error {
		c.ConsolePrivilegeTier = config.ConsoleTierContainerExec
		return nil
	})
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	panel := st.cfg.EffectivePanelPath()
	rootKey := st.cfg.APIToken

	body, _ := json.Marshal(map[string]any{
		"command": "container exec --privileged -- id",
		"target":  "local",
	})
	req, err := http.NewRequest(http.MethodPost, ts.URL+panel+"/api/core/console/exec", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+rootKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), "INVALID_ARG") {
		t.Fatalf("expected 400 INVALID_ARG for leading-dash container name, got %d %s", resp.StatusCode, string(raw))
	}
}

func TestBackupPermissionsAndRestoreHardening(t *testing.T) {
	srcDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(srcDir, "config.json"), []byte(`{"version":"0.9.7"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(t.TempDir(), "umbramux-backup.tar.gz")
	n, err := backup.ExportBackup(srcDir, archivePath)
	if err != nil || n == 0 {
		t.Fatalf("ExportBackup failed: n=%d err=%v", n, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(archivePath)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("backup archive perm = %o, want 0600", info.Mode().Perm())
		}
	}

	dstDir := t.TempDir()
	restored, err := backup.RestoreBackup(archivePath, dstDir)
	if err != nil || restored == 0 {
		t.Fatalf("RestoreBackup failed: restored=%d err=%v", restored, err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "config.json")); err != nil {
		t.Fatalf("restored config.json missing: %v", err)
	}
}
