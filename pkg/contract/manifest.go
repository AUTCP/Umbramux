package contract

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type ComponentHealth struct {
	ID              string   `json:"id"`
	Status          string   `json:"status"`
	Version         string   `json:"version,omitempty"`
	BuildDate       string   `json:"build_date,omitempty"`
	ContractVersion string   `json:"contract_version,omitempty"`
	InstallPath     string   `json:"install_path"`
	Entrypoints     []string `json:"entrypoints,omitempty"`
	Issues          []string `json:"issues,omitempty"`
}

type VerifyReport struct {
	RootDir         string            `json:"root_dir"`
	ExpectedVersion string            `json:"expected_version"`
	BuildDate       string            `json:"build_date"`
	Healthy         bool              `json:"healthy"`
	ManifestFound   bool              `json:"manifest_found"`
	ManifestValid   bool              `json:"manifest_valid"`
	ManifestIssues  []string          `json:"manifest_issues,omitempty"`
	Components      []ComponentHealth `json:"components"`
}

func FileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func IsValidSemVer(v string) bool {
	s := strings.TrimSpace(v)
	core := s
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		core = s[:idx]
		if !isValidPreRelease(s[idx+1:]) {
			return false
		}
	}
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		for _, r := range p {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

func isValidPreRelease(pre string) bool {
	if pre == "" {
		return false
	}
	segs := strings.Split(pre, ".")
	if len(segs) > 2 {
		return false
	}
	switch segs[0] {
	case "alpha", "beta", "rc", "dev", "pre":
	default:
		return false
	}
	if len(segs) == 2 {
		if segs[1] == "" {
			return false
		}
		for _, r := range segs[1] {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

func IsValidBuildDate(d string) bool {
	if len(d) != 8 {
		return false
	}
	for _, r := range d {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func writeJSONAtomic(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := fmt.Sprintf("%s.tmp.%d", path, os.Getpid())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {

		if wErr := os.WriteFile(path, data, 0o644); wErr != nil {
			_ = os.Remove(tmp)
			return err
		}
		_ = os.Remove(tmp)
	}
	return nil
}

func ReadReleaseManifest(path string) (ReleaseManifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ReleaseManifest{}, err
	}
	var m ReleaseManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return ReleaseManifest{}, fmt.Errorf("parse release manifest %s: %w", path, err)
	}
	return m, nil
}

func WriteReleaseManifest(path string, m ReleaseManifest) error {
	return writeJSONAtomic(path, m)
}

func ReadComponentManifest(path string) (ComponentManifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ComponentManifest{}, err
	}
	var m ComponentManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return ComponentManifest{}, fmt.Errorf("parse component manifest %s: %w", path, err)
	}
	return m, nil
}

func WriteComponentManifest(path string, m ComponentManifest) error {
	return writeJSONAtomic(path, m)
}

func VerifyComponent(layout Layout, compID string) ComponentHealth {
	dir := layout.ComponentDir(compID)
	h := ComponentHealth{
		ID:          compID,
		InstallPath: dir,
	}
	mPath := layout.ComponentManifestPath(compID)
	cm, err := ReadComponentManifest(mPath)
	if err != nil {
		if os.IsNotExist(err) {
			h.Status = "missing"
			h.Issues = append(h.Issues, "component.json not found at "+mPath)
		} else {
			h.Status = "corrupted"
			h.Issues = append(h.Issues, err.Error())
		}
		return h
	}
	h.Version = cm.Version
	h.BuildDate = cm.BuildDate
	h.ContractVersion = cm.ContractVersion
	h.Entrypoints = append([]string(nil), cm.Entrypoints...)

	if !IsValidSemVer(cm.Version) {
		h.Issues = append(h.Issues, fmt.Sprintf("invalid SemVer %q (must be pure X.Y.Z without date suffix)", cm.Version))
	}
	if cm.BuildDate != "" && !IsValidBuildDate(cm.BuildDate) {
		h.Issues = append(h.Issues, fmt.Sprintf("invalid build_date %q (must be 8-digit YYYYMMDD)", cm.BuildDate))
	}
	if cm.ContractVersion != ContractVersion {
		h.Status = "contract_mismatch"
		h.Issues = append(h.Issues, fmt.Sprintf("contract mismatch: installed v%s, expected v%s", cm.ContractVersion, ContractVersion))
		return h
	}

	for _, ep := range cm.Entrypoints {
		epPath := resolveEntrypointPath(dir, ep)
		if _, sErr := os.Stat(epPath); sErr != nil {
			h.Issues = append(h.Issues, fmt.Sprintf("missing entrypoint %q (%s)", ep, epPath))
		}
	}
	for rel, wantHash := range cm.FileHashes {
		if strings.TrimSpace(wantHash) == "" {
			continue
		}
		full := resolveEntrypointPath(dir, rel)
		gotHash, hErr := FileSHA256(full)
		if hErr != nil {
			h.Issues = append(h.Issues, fmt.Sprintf("cannot hash %q: %v", rel, hErr))
			continue
		}
		if !strings.EqualFold(gotHash, strings.TrimSpace(wantHash)) {
			h.Issues = append(h.Issues, fmt.Sprintf("sha256 mismatch for %q: got %s, want %s", rel, gotHash[:12], wantHash[:minInt(12, len(wantHash))]))
		}
	}

	if len(h.Issues) > 0 {
		h.Status = "corrupted"
		return h
	}
	h.Status = "installed"
	return h
}

func VerifyAll(layout Layout) VerifyReport {
	rep := VerifyReport{
		RootDir:         layout.RootDir,
		ExpectedVersion: Master,
		BuildDate:       BuildDate,
		Healthy:         true,
	}
	mPath := layout.ManifestPath()
	manifestComps := map[string]ComponentManifest{}
	if _, statErr := os.Stat(mPath); statErr == nil {
		rep.ManifestFound = true
		rm, rErr := ReadReleaseManifest(mPath)
		if rErr != nil {
			rep.ManifestIssues = append(rep.ManifestIssues, rErr.Error())
			rep.Healthy = false
		} else {
			if !IsValidSemVer(rm.Version) {
				rep.ManifestIssues = append(rep.ManifestIssues, fmt.Sprintf("invalid manifest SemVer %q (must be pure X.Y.Z)", rm.Version))
			}
			if rm.BuildDate != "" && !IsValidBuildDate(rm.BuildDate) {
				rep.ManifestIssues = append(rep.ManifestIssues, fmt.Sprintf("invalid manifest build_date %q (must be 8-digit YYYYMMDD)", rm.BuildDate))
			}
			if rm.ContractVersion != "" && rm.ContractVersion != ContractVersion {
				rep.ManifestIssues = append(rep.ManifestIssues, fmt.Sprintf("manifest contract mismatch: installed v%s, expected v%s", rm.ContractVersion, ContractVersion))
			}
			for _, mc := range rm.Components {
				manifestComps[mc.ID] = mc
			}
			if len(rep.ManifestIssues) == 0 {
				rep.ManifestValid = true
			} else {
				rep.Healthy = false
			}
		}
	}
	for _, id := range []string{CompUmbramuxUI, CompUmbramuxCore, CompUmbramuxFeatures} {
		ch := VerifyComponent(layout, id)

		if rep.ManifestValid && ch.Status == "installed" {
			if mc, ok := manifestComps[id]; ok {
				if mc.Version != "" && ch.Version != mc.Version {
					ch.Status = "corrupted"
					ch.Issues = append(ch.Issues, fmt.Sprintf("version drift vs manifest.json: disk=%s manifest=%s", ch.Version, mc.Version))
				}
				if mc.SHA256 != "" {
					if diskCM, rErr := ReadComponentManifest(layout.ComponentManifestPath(id)); rErr == nil && diskCM.SHA256 != "" && !strings.EqualFold(diskCM.SHA256, mc.SHA256) {
						ch.Status = "corrupted"
						ch.Issues = append(ch.Issues, fmt.Sprintf("aggregate sha256 mismatch vs manifest.json for %s", id))
					}
				}
			}
		}

		if ch.Status == "corrupted" || ch.Status == "contract_mismatch" {
			rep.Healthy = false
		}
		if ch.Status == "missing" && id != CompUmbramuxFeatures {
			rep.Healthy = false
		}
		rep.Components = append(rep.Components, ch)
	}
	return rep
}

func resolveEntrypointPath(compDir, rel string) string {
	clean := filepath.FromSlash(strings.TrimPrefix(strings.TrimSpace(rel), "/"))
	direct := filepath.Join(compDir, clean)
	if _, err := os.Stat(direct); err == nil {
		return direct
	}

	if !strings.Contains(filepath.Base(clean), ".") {
		withExe := filepath.Join(compDir, PlatformBinName(clean))
		if _, err := os.Stat(withExe); err == nil {
			return withExe
		}
	}
	return direct
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
