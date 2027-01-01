package internal_test

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/webui"
)

func TestThemeEngineWallpaperSecurityDualGPUAndSSHRescue(t *testing.T) {
	st := newTestStack(t)
	st.srv.SetUIHandler(webui.EmbeddedHandler())
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	tok := st.cfg.GetAPIToken()

	doAPI := func(method, path string, body any, extraHeaders map[string]string) (*http.Response, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, ts.URL+"/api/v1"+path, rdr)
		req.Header.Set("Authorization", "Bearer "+tok)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range extraHeaders {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp, raw
	}

	unauthResp, err := http.Get(ts.URL + "/api/v1/theme")
	if err != nil {
		t.Fatal(err)
	}
	unauthResp.Body.Close()
	if unauthResp.StatusCode == http.StatusOK {
		t.Fatalf("unauthenticated GET /theme must never succeed, got %d", unauthResp.StatusCode)
	}

	gResp, gRaw := doAPI(http.MethodGet, "/theme", nil, nil)
	if gResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /theme -> %d %s", gResp.StatusCode, string(gRaw))
	}
	var parsed struct {
		Theme        config.UIThemeConfig `json:"theme"`
		WallpaperURL string               `json:"wallpaper_url"`
	}
	if err := json.Unmarshal(gRaw, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Theme.Preset != "system" || parsed.Theme.AetherGPU != "low" || parsed.Theme.HasWallpaper {
		t.Fatalf("unexpected default theme: %+v", parsed.Theme)
	}

	pResp, pRaw := doAPI(http.MethodPut, "/theme", map[string]any{
		"preset":         "custom_color",
		"custom_mode":    "gradient",
		"custom_color_a": "#112233",
		"custom_color_b": "not-a-color",
		"gradient_angle": 999,
		"card_grayscale": 40,
		"card_opacity":   0,
		"card_blur":      22,
		"overlay_color":  "#1e293b",
		"aether_opacity": 65,
		"wallpaper_dim":  95,
		"color_temp":     -500,
		"aether_gpu":     "high",
	}, nil)
	if pResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /theme -> %d %s", pResp.StatusCode, string(pRaw))
	}
	if err := json.Unmarshal(pRaw, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Theme.Preset != "custom_color" ||
		parsed.Theme.CustomColorA != "#112233" ||
		parsed.Theme.CustomColorB != "#1e293b" ||
		parsed.Theme.GradientAngle != 360 ||
		parsed.Theme.CardOpacity != 0 ||
		parsed.Theme.CardBlur != 22 ||
		parsed.Theme.OverlayColor != "#1e293b" ||
		parsed.Theme.AetherOpacity != 65 ||
		parsed.Theme.WallpaperDim != 95 ||
		parsed.Theme.ColorTemp != -100 {
		t.Fatalf("theme normalization bounds failed: %+v", parsed.Theme)
	}

	uploadMultipart := func(filename string, payload []byte) (*http.Response, []byte) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", filename)
		_, _ = fw.Write(payload)
		_ = mw.Close()
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/theme/wallpaper", &buf)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp, raw
	}

	svgResp, svgRaw := uploadMultipart("evil.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	if svgResp.StatusCode != http.StatusBadRequest || !strings.Contains(string(svgRaw), "INVALID_WALLPAPER") {
		t.Fatalf("SVG upload must be strictly blocked, got %d %s", svgResp.StatusCode, string(svgRaw))
	}

	htmlResp, _ := uploadMultipart("bad.png", []byte(`<!doctype html><html><script>alert(1)</script></html>`))
	if htmlResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("HTML disguised as PNG must be blocked, got %d", htmlResp.StatusCode)
	}

	tinyPNG := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89,
	}
	okWPResp, okWPRaw := uploadMultipart("bg.png", tinyPNG)
	if okWPResp.StatusCode != http.StatusOK {
		t.Fatalf("valid PNG upload failed: %d %s", okWPResp.StatusCode, string(okWPRaw))
	}
	if err := json.Unmarshal(okWPRaw, &parsed); err != nil {
		t.Fatal(err)
	}
	if !parsed.Theme.HasWallpaper || parsed.Theme.WallpaperMIME != "image/png" || parsed.Theme.Preset != "custom_wallpaper" || !strings.Contains(parsed.WallpaperURL, "/api/admin/theme/wallpaper") {
		t.Fatalf("unexpected wallpaper upload payload: %+v url=%q", parsed.Theme, parsed.WallpaperURL)
	}

	getWPResp, getWPRaw := doAPI(http.MethodGet, "/theme/wallpaper", nil, nil)
	if getWPResp.StatusCode != http.StatusOK || getWPResp.Header.Get("Content-Type") != "image/png" || !bytes.Equal(getWPRaw, tinyPNG) {
		t.Fatalf("GET /theme/wallpaper mismatch: status=%d ct=%q len=%d", getWPResp.StatusCode, getWPResp.Header.Get("Content-Type"), len(getWPRaw))
	}

	_ = st.store.UpsertServer(model.ServerNode{
		ID:       "remote-theme-block",
		Name:     "Remote Blocked",
		APIURL:   "https://198.51.100.251:59999",
		APIToken: "dummy-token",
	})
	mvResp, mvRaw := doAPI(http.MethodGet, "/theme", nil, map[string]string{"X-Umbramux-Server": "remote-theme-block"})
	if mvResp.StatusCode != http.StatusOK || !strings.Contains(string(mvRaw), `"custom_wallpaper"`) {
		t.Fatalf("GET /theme must stay strictly local despite X-Umbramux-Server: status=%d body=%s", mvResp.StatusCode, string(mvRaw))
	}

	resetTheme, err := config.ResetUITheme(st.cfg.DataDir, false)
	if err != nil {
		t.Fatal(err)
	}
	if resetTheme.Preset != "system" || resetTheme.AetherGPU != "low" || !resetTheme.HasWallpaper {
		t.Fatalf("SSH ResetUITheme(false) must restore system+low GPU while preserving wallpaper file: %+v", resetTheme)
	}
	delResp, delRaw := doAPI(http.MethodDelete, "/theme/wallpaper", nil, nil)
	if delResp.StatusCode != http.StatusOK || strings.Contains(string(delRaw), `"has_wallpaper":true`) {
		t.Fatalf("DELETE /theme/wallpaper failed: %d %s", delResp.StatusCode, string(delRaw))
	}

	uiH := webui.EmbeddedHandler()
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"/", []string{
			"favicon.svg",
			"umx-brand-svg",
			"styles-themes.css",
			"theme-engine.js",
			"umx-bauhaus-svg",
			"UMBRAMUX",
			"sidebar-util-pair",
			`id="lang-toggle-btn"`,
			`id="appearance-toggle-btn"`,
			`EN / 中 · Theme`,
		}},
		{"/styles-themes.css", []string{
			`data-theme-preset="pure_black"`,
			`data-theme-preset="bauhaus"`,
			`data-theme-preset="aether"`,
			`data-aether-gpu="high"`,
			`--umx-card-blur`,
			`--umx-aether-grid-alpha`,
			`#sidebar-active-vps`,
			`data-theme-preset="custom_color"`,
			`data-theme-preset="custom_wallpaper"`,
			"sidebar-util-pair",
			".theme-color-input",
			".theme-color-grid",
			".theme-reset-btn",
		}},
		{"/theme-engine.js", []string{
			"SPECTRUM_PALETTES",
			"THEME_BTN_LABELS",
			"startAetherCanvas",
			"computeGridField",
			"drawDistortedGrid",
			"Float32Array",
			"bauhaus",
			"overlay_color",
			"card_blur",
			"aether_opacity",
			"renderGlassControlsHTML",
			"resetDraftField",
			"theme-color-input",
			"openHubModal",
			"uploadWallpaper",
			"deleteWallpaper",
			"resetServerTheme",
			"safe_ui",
			"umbramux sys setting theme reset",
		}},
		{"/app-core.js", []string{"applyPreLoginTheme", "deactivateForLogin", "UMXTheme.loadFromServer", "${localName} > ${cur.name}"}},
	} {
		rr := httptest.NewRecorder()
		uiH.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s -> %d", tc.path, rr.Code)
		}
		body := rr.Body.String()
		for _, tok := range tc.want {
			if !strings.Contains(body, tok) {
				t.Fatalf("Web UI asset %s missing token %q", tc.path, tok)
			}
		}
	}

	repoRoot := filepath.Clean("..")
	wizRaw, err := os.ReadFile(filepath.Join(repoRoot, "cli", "menu_wizard.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(wizRaw), "menuWebUIThemeRescue") {
		t.Fatalf("cli/menu_wizard.go [30] must provide menuWebUIThemeRescue")
	}
	opsRaw, err := os.ReadFile(filepath.Join(repoRoot, "cli", "commands_ops.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(opsRaw), `case "theme":`) {
		t.Fatalf("cli/commands_ops.go must provide umbramux sys setting theme rescue command")
	}
}
