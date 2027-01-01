package backup

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/config"
)

type StackDiskEntry struct {
	ID            string   `json:"id"`
	Dir           string   `json:"dir"`
	Files         []string `json:"files"`
	RestartCmd    string   `json:"restart_cmd"`
	ComposeConfig string   `json:"compose_config_cmd"`
}

type DiskRescueReport struct {
	DataDir             string                      `json:"data_dir"`
	ConfigPath          string                      `json:"config_path"`
	ConfigExists        bool                        `json:"config_exists"`
	ConfigValidJSON     bool                        `json:"config_valid_json"`
	ConfigError         string                      `json:"config_error,omitempty"`
	StatePath           string                      `json:"state_path"`
	StateExists         bool                        `json:"state_exists"`
	StateValidJSON      bool                        `json:"state_valid_json"`
	StateError          string                      `json:"state_error,omitempty"`
	CertsDir            string                      `json:"certs_dir"`
	CertDomains         []string                    `json:"cert_domains,omitempty"`
	WebrootDir          string                      `json:"webroot_dir"`
	LogsDir             string                      `json:"logs_dir"`
	SocketsDir          string                      `json:"sockets_dir"`
	LocalesDir          string                      `json:"locales_dir"`
	CustomLocale        contract.CustomLocaleStatus `json:"custom_locale"`
	HoppingScriptPath   string                      `json:"hopping_script_path"`
	HoppingScriptExists bool                        `json:"hopping_script_exists"`
	Stacks              []StackDiskEntry            `json:"stacks"`
	ManualCommands      []string                    `json:"manual_commands"`
}

func ScanDiskLayout(dataDir string) DiskRescueReport {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = config.DefaultDataDir()
	}
	if absData, err := filepath.Abs(dataDir); err == nil {
		dataDir = absData
	}

	rep := DiskRescueReport{
		DataDir:           dataDir,
		ConfigPath:        filepath.Join(dataDir, "config.json"),
		StatePath:         filepath.Join(dataDir, "state.json"),
		CertsDir:          filepath.Join(dataDir, "certs"),
		WebrootDir:        filepath.Join(dataDir, "webroot"),
		LogsDir:           filepath.Join(dataDir, "logs"),
		SocketsDir:        filepath.Join(dataDir, "run"),
		LocalesDir:        filepath.Join(dataDir, "locales"),
		CustomLocale:      contract.InspectCustomLocale(dataDir),
		HoppingScriptPath: filepath.Join(dataDir, "port-hopping-restore.sh"),
		Stacks:            []StackDiskEntry{},
	}

	rep.ConfigExists, rep.ConfigValidJSON, rep.ConfigError = checkJSONSyntax(rep.ConfigPath)
	rep.StateExists, rep.StateValidJSON, rep.StateError = checkJSONSyntax(rep.StatePath)
	if _, err := os.Stat(rep.HoppingScriptPath); err == nil {
		rep.HoppingScriptExists = true
	}

	if entries, err := os.ReadDir(rep.CertsDir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				rep.CertDomains = append(rep.CertDomains, e.Name())
			}
		}
		sort.Strings(rep.CertDomains)
	}

	stacksDir := filepath.Join(dataDir, "stacks")
	if entries, err := os.ReadDir(stacksDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			id := e.Name()
			dir := filepath.Join(stacksDir, id)
			var files []string
			if sub, sErr := os.ReadDir(dir); sErr == nil {
				for _, f := range sub {
					if !f.IsDir() {
						files = append(files, f.Name())
					}
				}
				sort.Strings(files)
			}
			rep.Stacks = append(rep.Stacks, StackDiskEntry{
				ID:            id,
				Dir:           dir,
				Files:         files,
				RestartCmd:    fmt.Sprintf("cd %s && docker compose -p umbramux-%s up -d --force-recreate", filepath.ToSlash(dir), id),
				ComposeConfig: fmt.Sprintf("cd %s && docker compose -p umbramux-%s config -q", filepath.ToSlash(dir), id),
			})
		}
		sort.Slice(rep.Stacks, func(i, j int) bool { return rep.Stacks[i].ID < rep.Stacks[j].ID })
	}

	rep.ManualCommands = []string{
		"systemctl restart umbramux-core umbramux-portd && systemctl status umbramux-core umbramux-portd --no-pager",
		"journalctl -u umbramux-core -n 50 --no-pager",
		"docker exec umbramux-mid-nginx nginx -t && docker exec umbramux-mid-nginx nginx -s reload",
		"nft flush table inet umb_port_hop  # or: iptables -t nat -F UMBRAMUX_PORT_HOP",
		"umbramux raw reset-config config        # backup broken config.json & recreate safely",
	}
	return rep
}

func checkJSONSyntax(path string) (exists, valid bool, errMsg string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, false, ""
		}
		return true, false, err.Error()
	}
	var probe any
	if err := json.Unmarshal(raw, &probe); err != nil {
		return true, false, err.Error()
	}
	return true, true, ""
}

func ExportBackup(dataDir, outPath string) (int, error) {
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return 0, err
	}
	f, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, err
	}
	closed := false
	defer func() {
		if !closed {
			_ = f.Close()
		}
	}()

	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)

	targets := []string{"config.json", "state.json", "certs", "acme", "stacks", "webroot", "locales", "port-hopping-restore.sh", "port-hopping.nft"}
	count := 0
	for _, relRoot := range targets {
		full := filepath.Join(dataDir, relRoot)
		if _, err := os.Stat(full); err != nil {
			continue
		}
		err := filepath.Walk(full, func(p string, info os.FileInfo, wErr error) error {
			if wErr != nil || info == nil || info.IsDir() {
				return wErr
			}
			mode := info.Mode()
			isSymlink := mode&os.ModeSymlink != 0
			if !mode.IsRegular() && !isSymlink {
				return nil
			}
			rel, rErr := filepath.Rel(dataDir, p)
			if rErr != nil {
				return rErr
			}
			linkTarget := ""
			if isSymlink {
				linkTarget, _ = os.Readlink(p)
			}
			hdr, hErr := tar.FileInfoHeader(info, linkTarget)
			if hErr != nil {
				return hErr
			}
			hdr.Name = filepath.ToSlash(rel)
			if err := tw.WriteHeader(hdr); err != nil {
				return err
			}
			if isSymlink {
				count++
				return nil
			}
			in, oErr := os.Open(p)
			if oErr != nil {
				return oErr
			}
			_, copyErr := io.Copy(tw, in)
			_ = in.Close()
			if copyErr != nil {
				return copyErr
			}
			count++
			return nil
		})
		if err != nil {
			_ = tw.Close()
			_ = gz.Close()
			return count, err
		}
	}
	if err := tw.Close(); err != nil {
		_ = gz.Close()
		return count, err
	}
	if err := gz.Close(); err != nil {
		return count, err
	}
	closed = true
	if err := f.Close(); err != nil {
		return count, err
	}
	return count, nil
}

func RestoreBackup(archivePath, dataDir string) (int, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return 0, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)

	absRoot, err := filepath.Abs(dataDir)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(absRoot, 0o755); err != nil {
		return 0, err
	}

	count := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return count, err
		}
		clean := filepath.Clean(filepath.FromSlash(hdr.Name))
		if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
			return count, fmt.Errorf("unsafe archive path %q", hdr.Name)
		}
		dest := filepath.Join(absRoot, clean)
		if !strings.HasPrefix(dest, absRoot+string(os.PathSeparator)) {
			return count, fmt.Errorf("archive path escapes data dir: %q", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return count, err
			}
			continue
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return count, err
			}
			perm := hdr.FileInfo().Mode().Perm() & 0o777
			if perm == 0 {
				perm = 0o644
			}
			baseLower := strings.ToLower(filepath.Base(dest))
			if baseLower == "config.json" || baseLower == "state.json" || baseLower == "announcement.vault" || strings.HasSuffix(baseLower, ".key") || strings.HasSuffix(baseLower, ".pem") {
				perm = 0o600
			}
			out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
			if err != nil {
				return count, err
			}
			if _, err := io.Copy(out, tr); err != nil {
				_ = out.Close()
				return count, err
			}
			if err := out.Close(); err != nil {
				return count, err
			}
			count++
		case tar.TypeSymlink:

			linkClean := filepath.Clean(filepath.FromSlash(hdr.Linkname))
			if filepath.IsAbs(linkClean) {
				continue
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(dest), linkClean))
			if !strings.HasPrefix(resolved, absRoot+string(os.PathSeparator)) && resolved != absRoot {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return count, err
			}
			_ = os.Remove(dest)
			if err := os.Symlink(hdr.Linkname, dest); err == nil {
				count++
			}
		default:

			continue
		}
	}
	return count, nil
}
