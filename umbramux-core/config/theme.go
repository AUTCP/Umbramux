package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/umbramux/umbramux/pkg/contract"
)

const MaxWallpaperBytes = 5 << 20

var (
	themeFileMu  sync.Mutex
	hexColorRe   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	validPresets = map[string]bool{
		"system":           true,
		"pure_black":       true,
		"dark":             true,
		"light":            true,
		"bauhaus":          true,
		"aether":           true,
		"spectrum":         true,
		"custom_color":     true,
		"custom_wallpaper": true,
	}
	validSpectrumHues = map[string]bool{
		"red":    true,
		"orange": true,
		"yellow": true,
		"green":  true,
		"cyan":   true,
		"blue":   true,
		"purple": true,
	}
)

type UIThemeConfig struct {
	Preset             string `json:"preset"`
	AetherGPU          string `json:"aether_gpu"`
	AetherOpacity      int    `json:"aether_opacity"`
	SpectrumHue        string `json:"spectrum_hue"`
	SpectrumTone       string `json:"spectrum_tone"`
	ColorTemp          int    `json:"color_temp"`
	CustomMode         string `json:"custom_mode"`
	CustomColorA       string `json:"custom_color_a"`
	CustomColorB       string `json:"custom_color_b"`
	GradientAngle      int    `json:"gradient_angle"`
	AccentColor        string `json:"accent_color"`
	OverlayColor       string `json:"overlay_color"`
	CardGrayscale      int    `json:"card_grayscale"`
	CardOpacity        int    `json:"card_opacity"`
	CardBlur           int    `json:"card_blur"`
	TextContrast       string `json:"text_contrast"`
	WallpaperBlur      int    `json:"wallpaper_blur"`
	WallpaperDim       int    `json:"wallpaper_dim"`
	HasWallpaper       bool   `json:"has_wallpaper"`
	WallpaperMIME      string `json:"wallpaper_mime,omitempty"`
	WallpaperUpdatedAt string `json:"wallpaper_updated_at,omitempty"`
}

func DefaultUITheme() UIThemeConfig {
	return UIThemeConfig{
		Preset:        "system",
		AetherGPU:     "low",
		AetherOpacity: 100,
		SpectrumHue:   "blue",
		SpectrumTone:  "dark",
		ColorTemp:     0,
		CustomMode:    "gradient",
		CustomColorA:  "#0b1120",
		CustomColorB:  "#1e293b",
		GradientAngle: 90,
		AccentColor:   "#38bdf8",
		OverlayColor:  "#0c0e14",
		CardGrayscale: 0,
		CardOpacity:   88,
		CardBlur:      14,
		TextContrast:  "auto",
		WallpaperBlur: 4,
		WallpaperDim:  45,
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func sanitizeHexColor(raw, fallback string) string {
	s := strings.TrimSpace(raw)
	if hexColorRe.MatchString(s) {
		return strings.ToLower(s)
	}
	return fallback
}

func NormalizeUITheme(in UIThemeConfig) UIThemeConfig {
	def := DefaultUITheme()
	out := in

	out.Preset = strings.ToLower(strings.TrimSpace(out.Preset))
	if !validPresets[out.Preset] {
		out.Preset = def.Preset
	}

	out.AetherGPU = strings.ToLower(strings.TrimSpace(out.AetherGPU))
	if out.AetherGPU != "low" && out.AetherGPU != "high" {
		out.AetherGPU = def.AetherGPU
	}
	out.AetherOpacity = clampInt(out.AetherOpacity, 0, 100)

	out.SpectrumHue = strings.ToLower(strings.TrimSpace(out.SpectrumHue))
	if !validSpectrumHues[out.SpectrumHue] {
		out.SpectrumHue = def.SpectrumHue
	}

	out.SpectrumTone = strings.ToLower(strings.TrimSpace(out.SpectrumTone))
	if out.SpectrumTone != "dark" && out.SpectrumTone != "light" {
		out.SpectrumTone = def.SpectrumTone
	}

	out.ColorTemp = clampInt(out.ColorTemp, -100, 100)

	out.CustomMode = strings.ToLower(strings.TrimSpace(out.CustomMode))
	if out.CustomMode != "solid" && out.CustomMode != "gradient" {
		out.CustomMode = def.CustomMode
	}

	out.CustomColorA = sanitizeHexColor(out.CustomColorA, def.CustomColorA)
	out.CustomColorB = sanitizeHexColor(out.CustomColorB, def.CustomColorB)
	out.GradientAngle = clampInt(out.GradientAngle, 0, 360)
	out.AccentColor = sanitizeHexColor(out.AccentColor, def.AccentColor)
	out.OverlayColor = sanitizeHexColor(out.OverlayColor, def.OverlayColor)

	out.CardGrayscale = clampInt(out.CardGrayscale, 0, 100)
	out.CardOpacity = clampInt(out.CardOpacity, 0, 100)
	out.CardBlur = clampInt(out.CardBlur, 0, 40)

	out.TextContrast = strings.ToLower(strings.TrimSpace(out.TextContrast))
	if out.TextContrast != "auto" && out.TextContrast != "light" && out.TextContrast != "dark" {
		out.TextContrast = def.TextContrast
	}

	out.WallpaperBlur = clampInt(out.WallpaperBlur, 0, 40)
	out.WallpaperDim = clampInt(out.WallpaperDim, 0, 100)

	switch out.WallpaperMIME {
	case "image/png", "image/jpeg", "image/webp":
	default:
		out.WallpaperMIME = ""
	}
	if !out.HasWallpaper {
		out.WallpaperMIME = ""
		out.WallpaperUpdatedAt = ""
	}
	return out
}

func LoadUITheme(dataDir string) UIThemeConfig {
	layout := contract.NewLayout(dataDir)
	themeFileMu.Lock()
	defer themeFileMu.Unlock()

	th := DefaultUITheme()
	if raw, err := os.ReadFile(layout.UIThemePath()); err == nil && len(bytes.TrimSpace(raw)) > 0 {
		parsed := DefaultUITheme()
		if json.Unmarshal(raw, &parsed) == nil {
			th = parsed
		}
	}

	wpInfo, wpErr := os.Stat(layout.UIWallpaperPath())
	if wpErr == nil && !wpInfo.IsDir() && wpInfo.Size() > 0 && wpInfo.Size() <= MaxWallpaperBytes {
		th.HasWallpaper = true
		if th.WallpaperMIME == "" {
			if rawWP, err := os.ReadFile(layout.UIWallpaperPath()); err == nil {
				if mime, mErr := ValidateWallpaperBytes(rawWP); mErr == nil {
					th.WallpaperMIME = mime
				}
			}
		}
		if th.WallpaperUpdatedAt == "" {
			th.WallpaperUpdatedAt = wpInfo.ModTime().UTC().Format(time.RFC3339)
		}
	} else {
		th.HasWallpaper = false
		th.WallpaperMIME = ""
		th.WallpaperUpdatedAt = ""
		if th.Preset == "custom_wallpaper" {
			th.Preset = "system"
		}
	}
	return NormalizeUITheme(th)
}

func writeThemeFileAtomicLocked(dst string, th UIThemeConfig) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(th); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), "ui_theme.*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	_ = tmp.Chmod(0o600)
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func SaveUITheme(dataDir string, incoming UIThemeConfig) (UIThemeConfig, error) {
	layout := contract.NewLayout(dataDir)
	themeFileMu.Lock()
	defer themeFileMu.Unlock()

	cur := DefaultUITheme()
	if raw, err := os.ReadFile(layout.UIThemePath()); err == nil && len(bytes.TrimSpace(raw)) > 0 {
		_ = json.Unmarshal(raw, &cur)
	}
	wpInfo, wpErr := os.Stat(layout.UIWallpaperPath())
	hasWP := wpErr == nil && !wpInfo.IsDir() && wpInfo.Size() > 0 && wpInfo.Size() <= MaxWallpaperBytes

	incoming.HasWallpaper = hasWP
	if hasWP {
		incoming.WallpaperMIME = cur.WallpaperMIME
		incoming.WallpaperUpdatedAt = cur.WallpaperUpdatedAt
		if incoming.WallpaperMIME == "" {
			if rawWP, err := os.ReadFile(layout.UIWallpaperPath()); err == nil {
				if mime, mErr := ValidateWallpaperBytes(rawWP); mErr == nil {
					incoming.WallpaperMIME = mime
				}
			}
		}
		if incoming.WallpaperUpdatedAt == "" {
			incoming.WallpaperUpdatedAt = wpInfo.ModTime().UTC().Format(time.RFC3339)
		}
	} else {
		incoming.WallpaperMIME = ""
		incoming.WallpaperUpdatedAt = ""
	}

	norm := NormalizeUITheme(incoming)
	if err := writeThemeFileAtomicLocked(layout.UIThemePath(), norm); err != nil {
		return norm, err
	}
	return norm, nil
}

func ResetUITheme(dataDir string, removeWallpaper bool) (UIThemeConfig, error) {
	layout := contract.NewLayout(dataDir)
	themeFileMu.Lock()
	defer themeFileMu.Unlock()

	if removeWallpaper {
		_ = os.Remove(layout.UIWallpaperPath())
	}
	def := DefaultUITheme()
	if !removeWallpaper {
		if wpInfo, err := os.Stat(layout.UIWallpaperPath()); err == nil && !wpInfo.IsDir() && wpInfo.Size() > 0 {
			def.HasWallpaper = true
			if rawWP, rErr := os.ReadFile(layout.UIWallpaperPath()); rErr == nil {
				if mime, mErr := ValidateWallpaperBytes(rawWP); mErr == nil {
					def.WallpaperMIME = mime
				}
			}
			def.WallpaperUpdatedAt = wpInfo.ModTime().UTC().Format(time.RFC3339)
		}
	}
	def = NormalizeUITheme(def)
	if err := writeThemeFileAtomicLocked(layout.UIThemePath(), def); err != nil {
		return def, err
	}
	return def, nil
}

func ValidateWallpaperBytes(raw []byte) (string, error) {
	if len(raw) == 0 {
		return "", fmt.Errorf("wallpaper file is empty")
	}
	if len(raw) > MaxWallpaperBytes {
		return "", fmt.Errorf("wallpaper exceeds 5 MiB size limit")
	}
	headLen := len(raw)
	if headLen > 512 {
		headLen = 512
	}
	headLow := strings.ToLower(string(bytes.TrimSpace(raw[:headLen])))
	if strings.HasPrefix(headLow, "<svg") || strings.HasPrefix(headLow, "<?xml") || strings.HasPrefix(headLow, "<!doctype") || strings.HasPrefix(headLow, "<html") || strings.Contains(headLow, "<script") {
		return "", fmt.Errorf("SVG, HTML, and XML files are strictly rejected for security; upload PNG, JPEG, or WebP")
	}
	if len(raw) >= 8 && bytes.Equal(raw[:8], []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}) {
		return "image/png", nil
	}
	if len(raw) >= 3 && raw[0] == 0xff && raw[1] == 0xd8 && raw[2] == 0xff {
		return "image/jpeg", nil
	}
	if len(raw) >= 12 && bytes.Equal(raw[:4], []byte("RIFF")) && bytes.Equal(raw[8:12], []byte("WEBP")) {
		return "image/webp", nil
	}
	return "", fmt.Errorf("unsupported image format; only PNG, JPEG, and WebP are permitted")
}

func SaveWallpaper(dataDir string, raw []byte) (UIThemeConfig, error) {
	mime, err := ValidateWallpaperBytes(raw)
	if err != nil {
		return UIThemeConfig{}, err
	}
	layout := contract.NewLayout(dataDir)
	themeFileMu.Lock()
	defer themeFileMu.Unlock()

	if err := os.MkdirAll(filepath.Dir(layout.UIWallpaperPath()), 0o755); err != nil {
		return UIThemeConfig{}, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(layout.UIWallpaperPath()), "ui_wallpaper.*.tmp")
	if err != nil {
		return UIThemeConfig{}, err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return UIThemeConfig{}, err
	}
	_ = tmp.Chmod(0o600)
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return UIThemeConfig{}, err
	}
	if err := os.Rename(tmpPath, layout.UIWallpaperPath()); err != nil {
		_ = os.Remove(tmpPath)
		return UIThemeConfig{}, err
	}

	cur := DefaultUITheme()
	if existing, rErr := os.ReadFile(layout.UIThemePath()); rErr == nil && len(bytes.TrimSpace(existing)) > 0 {
		_ = json.Unmarshal(existing, &cur)
	}
	cur.HasWallpaper = true
	cur.WallpaperMIME = mime
	cur.WallpaperUpdatedAt = time.Now().UTC().Format(time.RFC3339)
	cur.Preset = "custom_wallpaper"
	cur = NormalizeUITheme(cur)
	if err := writeThemeFileAtomicLocked(layout.UIThemePath(), cur); err != nil {
		return cur, err
	}
	return cur, nil
}

func DeleteWallpaper(dataDir string) (UIThemeConfig, error) {
	layout := contract.NewLayout(dataDir)
	themeFileMu.Lock()
	defer themeFileMu.Unlock()

	_ = os.Remove(layout.UIWallpaperPath())
	cur := DefaultUITheme()
	if existing, rErr := os.ReadFile(layout.UIThemePath()); rErr == nil && len(bytes.TrimSpace(existing)) > 0 {
		_ = json.Unmarshal(existing, &cur)
	}
	cur.HasWallpaper = false
	cur.WallpaperMIME = ""
	cur.WallpaperUpdatedAt = ""
	if cur.Preset == "custom_wallpaper" {
		cur.Preset = "system"
	}
	cur = NormalizeUITheme(cur)
	if err := writeThemeFileAtomicLocked(layout.UIThemePath(), cur); err != nil {
		return cur, err
	}
	return cur, nil
}

func ReadWallpaper(dataDir string) ([]byte, string, error) {
	layout := contract.NewLayout(dataDir)
	themeFileMu.Lock()
	defer themeFileMu.Unlock()

	raw, err := os.ReadFile(layout.UIWallpaperPath())
	if err != nil {
		return nil, "", err
	}
	mime, err := ValidateWallpaperBytes(raw)
	if err != nil {
		return nil, "", err
	}
	return raw, mime, nil
}
