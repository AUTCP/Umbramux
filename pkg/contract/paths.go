package contract

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const DefaultDataDir = "/opt/umbramux"

func ResolveDefaultDataDir() string {
	if env := strings.TrimSpace(os.Getenv("UMBRAMUX_DATA_DIR")); env != "" {
		return env
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(".", "data")
	}
	return DefaultDataDir
}

type Layout struct {
	RootDir string
}

func NewLayout(rootDir string) Layout {
	r := strings.TrimSpace(rootDir)
	if r == "" {
		r = ResolveDefaultDataDir()
	}
	return Layout{RootDir: r}
}

func (l Layout) BinDir() string           { return filepath.Join(l.RootDir, "bin") }
func (l Layout) ComponentsDir() string    { return filepath.Join(l.RootDir, "components") }
func (l Layout) SocketsDir() string       { return filepath.Join(l.RootDir, "run") }
func (l Layout) DataDir() string          { return l.RootDir }
func (l Layout) CertsDir() string         { return filepath.Join(l.RootDir, "certs") }
func (l Layout) WorkspacesDir() string    { return filepath.Join(l.RootDir, "stacks") }
func (l Layout) WebrootDir() string       { return filepath.Join(l.RootDir, "webroot") }
func (l Layout) LogsDir() string          { return filepath.Join(l.RootDir, "logs") }
func (l Layout) LocalesDir() string       { return filepath.Join(l.RootDir, "locales") }
func (l Layout) CustomLocalePath() string { return filepath.Join(l.LocalesDir(), "custom.json") }
func (l Layout) CustomLocalesDir() string { return filepath.Join(l.LocalesDir(), "custom") }
func (l Layout) UIThemePath() string      { return filepath.Join(l.RootDir, "ui_theme.json") }
func (l Layout) UIWallpaperPath() string  { return filepath.Join(l.RootDir, "ui_wallpaper.dat") }

func (l Layout) ManifestPath() string {
	return filepath.Join(l.RootDir, "manifest.json")
}

func (l Layout) ComponentDir(compID string) string {
	return filepath.Join(l.ComponentsDir(), compID)
}

func (l Layout) ComponentManifestPath(compID string) string {
	return filepath.Join(l.ComponentDir(compID), "component.json")
}

func (l Layout) WebUIAssetsDir() string {
	return filepath.Join(l.ComponentDir(CompUmbramuxUI), "assets")
}

func (l Layout) BinaryPath(compID, binName string) string {
	name := PlatformBinName(binName)
	return filepath.Join(l.ComponentDir(compID), name)
}

func (l Layout) PortdSocketPath() string {
	return filepath.Join(l.SocketsDir(), "portd.sock")
}

func (l Layout) CoreSocketPath() string {
	return filepath.Join(l.SocketsDir(), "core.sock")
}

func (l Layout) PanelSocketPath() string {
	return filepath.Join(l.SocketsDir(), "panel.sock")
}

func PlatformBinName(name string) string {
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(name), ".exe") && !strings.Contains(name, "/") && !strings.Contains(name, ".") {
		return name + ".exe"
	}
	return name
}
