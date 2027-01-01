package contract

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type Loader struct {
	Layout       Layout
	FallbackDirs []string
}

func NewLoader(rootDir string, fallbackDirs ...string) *Loader {
	var cleanFallbacks []string
	for _, d := range fallbackDirs {
		if t := strings.TrimSpace(d); t != "" {
			cleanFallbacks = append(cleanFallbacks, t)
		}
	}
	return &Loader{
		Layout:       NewLayout(rootDir),
		FallbackDirs: cleanFallbacks,
	}
}

func (l *Loader) ComponentStatus(compID string) ComponentHealth {
	return VerifyComponent(l.Layout, compID)
}

func (l *Loader) IsInstalled(compID string) bool {
	return l.ComponentStatus(compID).Status == "installed"
}

func (l *Loader) VerifyAll() VerifyReport {
	return VerifyAll(l.Layout)
}

func (l *Loader) ResolveBinary(compID, binName string) (string, error) {
	candidates := make([]string, 0, 8)
	compDir := l.Layout.ComponentDir(compID)
	candidates = append(candidates,
		filepath.Join(compDir, PlatformBinName(binName)),
		filepath.Join(compDir, binName),
	)
	for _, dir := range l.FallbackDirs {
		candidates = append(candidates,
			filepath.Join(dir, PlatformBinName(binName)),
			filepath.Join(dir, binName),
		)
	}
	binDir := l.Layout.BinDir()
	candidates = append(candidates,
		filepath.Join(binDir, PlatformBinName(binName)),
		filepath.Join(binDir, binName),
	)
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, PlatformBinName(binName)),
			filepath.Join(exeDir, binName),
		)
	}

	seen := map[string]bool{}
	for _, p := range candidates {
		clean := filepath.Clean(p)
		if seen[clean] {
			continue
		}
		seen[clean] = true
		fi, err := os.Stat(clean)
		if err == nil && !fi.IsDir() {
			return clean, nil
		}
	}
	return "", fmt.Errorf("%w: component=%s binary=%s (expected in %s)", ErrComponentNotInstalled, compID, binName, compDir)
}

func (l *Loader) ResolveWebUIAssets() (string, bool) {
	dirs := []string{l.Layout.WebUIAssetsDir()}
	for _, fb := range l.FallbackDirs {
		dirs = append(dirs, fb, filepath.Join(fb, "assets"))
	}
	for _, d := range dirs {
		idx := filepath.Join(d, "index.html")
		if fi, err := os.Stat(idx); err == nil && !fi.IsDir() {
			return filepath.Clean(d), true
		}
	}
	return "", false
}

func (l *Loader) InvokeComponent(ctx context.Context, compID, binName, action string, payload any, dst any) error {
	if cm, err := ReadComponentManifest(l.Layout.ComponentManifestPath(compID)); err == nil {
		if cm.ContractVersion != "" && cm.ContractVersion != ContractVersion {
			return fmt.Errorf("%w: component=%s installed v%s, expected v%s", ErrContractMismatch, compID, cm.ContractVersion, ContractVersion)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("corrupted component manifest for %s: %w", compID, err)
	}
	binPath, err := l.ResolveBinary(compID, binName)
	if err != nil {
		return err
	}
	rawPayload, err := EncodePayload(payload)
	if err != nil {
		return err
	}
	req := RPCRequest{
		Action:  action,
		DataDir: l.Layout.DataDir(),
		Payload: rawPayload,
	}
	return InvokeSubprocess(ctx, binPath, []string{"--rpc"}, req, dst)
}

func (l *Loader) InstallPackage(compID string, srcDir string, meta ComponentManifest) (ComponentManifest, error) {
	compID = strings.TrimSpace(compID)
	switch compID {
	case CompUmbramuxUI, CompUmbramuxCore, CompUmbramuxFeatures:
	default:
		return ComponentManifest{}, fmt.Errorf("unknown component ID %q", compID)
	}
	fi, err := os.Stat(srcDir)
	if err != nil || !fi.IsDir() {
		return ComponentManifest{}, fmt.Errorf("source package dir invalid (%s): %v", srcDir, err)
	}

	if meta.ID == "" {
		meta.ID = compID
	}
	if meta.Version == "" {
		meta.Version = Master
	}
	if meta.BuildDate == "" {
		meta.BuildDate = BuildDate
	}
	if meta.ContractVersion == "" {
		meta.ContractVersion = ContractVersion
	}
	if !IsValidSemVer(meta.Version) {
		return ComponentManifest{}, fmt.Errorf("invalid component SemVer %q (must be pure X.Y.Z)", meta.Version)
	}
	if !IsValidBuildDate(meta.BuildDate) {
		return ComponentManifest{}, fmt.Errorf("invalid component build_date %q (must be 8-digit YYYYMMDD)", meta.BuildDate)
	}

	if err := os.MkdirAll(l.Layout.ComponentsDir(), 0o755); err != nil {
		return ComponentManifest{}, fmt.Errorf("create components dir: %w", err)
	}

	stageDir := filepath.Join(l.Layout.ComponentsDir(), fmt.Sprintf(".staging-%s-%d", compID, os.Getpid()))
	_ = os.RemoveAll(stageDir)
	if err := copyDirRecursive(srcDir, stageDir); err != nil {
		_ = os.RemoveAll(stageDir)
		return ComponentManifest{}, fmt.Errorf("stage package %s: %w", compID, err)
	}

	hashes := make(map[string]string)
	for _, ep := range meta.Entrypoints {
		full := resolveEntrypointPath(stageDir, ep)
		if runtime.GOOS != "windows" && !strings.Contains(filepath.Base(ep), ".") {
			_ = os.Chmod(full, 0o755)
		}
		digest, hErr := FileSHA256(full)
		if hErr != nil {
			_ = os.RemoveAll(stageDir)
			return ComponentManifest{}, fmt.Errorf("entrypoint %q missing in staged package %s: %w", ep, compID, hErr)
		}
		hashes[ep] = digest
	}
	autoEntrypoints := len(meta.Entrypoints) == 0
	walkErr := filepath.Walk(stageDir, func(path string, info os.FileInfo, wErr error) error {
		if wErr != nil || info.IsDir() {
			return wErr
		}
		rel, rErr := filepath.Rel(stageDir, path)
		if rErr != nil {
			return rErr
		}
		relSlash := filepath.ToSlash(rel)
		if relSlash == "component.json" {
			return nil
		}

		baseNoExe := strings.TrimSuffix(relSlash, ".exe")
		if _, exists := hashes[relSlash]; exists {
			return nil
		}
		if runtime.GOOS == "windows" {
			if _, exists := hashes[baseNoExe]; exists {
				return nil
			}
		}
		digest, hErr := FileSHA256(path)
		if hErr != nil {
			return hErr
		}
		hashes[relSlash] = digest
		if autoEntrypoints {
			meta.Entrypoints = append(meta.Entrypoints, relSlash)
		}
		return nil
	})
	if walkErr != nil {
		_ = os.RemoveAll(stageDir)
		return ComponentManifest{}, fmt.Errorf("hash staged package %s: %w", compID, walkErr)
	}
	if autoEntrypoints {
		sort.Strings(meta.Entrypoints)
	}

	meta.FileHashes = hashes
	meta.SHA256 = aggregateHash(hashes)
	meta.InstallPath = l.Layout.ComponentDir(compID)

	if err := WriteComponentManifest(filepath.Join(stageDir, "component.json"), meta); err != nil {
		_ = os.RemoveAll(stageDir)
		return ComponentManifest{}, fmt.Errorf("write component.json: %w", err)
	}

	targetDir := l.Layout.ComponentDir(compID)
	backupDir := filepath.Join(l.Layout.ComponentsDir(), fmt.Sprintf(".backup-%s-%d", compID, os.Getpid()))
	_ = os.RemoveAll(backupDir)

	hadExisting := false
	if _, statErr := os.Stat(targetDir); statErr == nil {
		hadExisting = true
		if err := os.Rename(targetDir, backupDir); err != nil {
			_ = os.RemoveAll(stageDir)
			return ComponentManifest{}, fmt.Errorf("backup existing component %s: %w", compID, err)
		}
	}
	if err := os.Rename(stageDir, targetDir); err != nil {
		if hadExisting {
			_ = os.Rename(backupDir, targetDir)
		}
		_ = os.RemoveAll(stageDir)
		return ComponentManifest{}, fmt.Errorf("activate staged component %s: %w", compID, err)
	}
	if hadExisting {
		_ = os.RemoveAll(backupDir)
	}

	if err := l.upsertReleaseManifest(meta); err != nil {
		return meta, fmt.Errorf("update release manifest: %w", err)
	}
	return meta, nil
}

func (l *Loader) UninstallPackage(compID string) error {
	compID = strings.TrimSpace(compID)
	switch compID {
	case CompUmbramuxUI, CompUmbramuxCore, CompUmbramuxFeatures:
	default:
		return fmt.Errorf("invalid component ID %q (allowed: %s, %s, %s)", compID, CompUmbramuxUI, CompUmbramuxCore, CompUmbramuxFeatures)
	}
	if err := os.RemoveAll(l.Layout.ComponentDir(compID)); err != nil {
		return err
	}
	rm, err := ReadReleaseManifest(l.Layout.ManifestPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	filtered := rm.Components[:0]
	for _, c := range rm.Components {
		if c.ID != compID {
			filtered = append(filtered, c)
		}
	}
	rm.Components = filtered
	return WriteReleaseManifest(l.Layout.ManifestPath(), rm)
}

func (l *Loader) upsertReleaseManifest(cm ComponentManifest) error {
	mPath := l.Layout.ManifestPath()
	rm, err := ReadReleaseManifest(mPath)
	if err != nil {
		rm = ReleaseManifest{
			Product:         "Umbramux",
			Version:         Master,
			BuildDate:       BuildDate,
			ContractVersion: ContractVersion,
			Arch:            runtime.GOOS + "/" + runtime.GOARCH,
		}
	}
	rm.Version = Master
	rm.BuildDate = BuildDate
	rm.ContractVersion = ContractVersion
	if rm.Arch == "" {
		rm.Arch = runtime.GOOS + "/" + runtime.GOARCH
	}
	replaced := false
	for i := range rm.Components {
		if rm.Components[i].ID == cm.ID {
			rm.Components[i] = cm
			replaced = true
			break
		}
	}
	if !replaced {
		rm.Components = append(rm.Components, cm)
	}
	return WriteReleaseManifest(mPath, rm)
}

func aggregateHash(hashes map[string]string) string {
	if len(hashes) == 0 {
		return ""
	}
	keys := make([]string, 0, len(hashes))
	for k := range hashes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		_, _ = io.WriteString(h, k+"="+hashes[k]+"\n")
	}
	return hex.EncodeToString(h.Sum(nil))
}

func copyDirRecursive(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return copyFilePreserveMode(path, target, info.Mode())
	})
}

func copyFilePreserveMode(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
