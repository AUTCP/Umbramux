package escapehatch

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/registry"
	"github.com/umbramux/umbramux/umbramux-core/store"
)

const MandatoryOutOfBoundsWarning = "Writing native kernel config outside the Umbramux schema detaches this instance from standard management. The panel cannot parse, preview, or graphically edit out-of-bounds fields (Escape Hatch manual edit or reset to managed mode is required)."

type SchemaOutOfBoundsError struct {
	InstanceID string
	Detail     string
}

func (e *SchemaOutOfBoundsError) Error() string {
	if strings.TrimSpace(e.Detail) != "" {
		return e.Detail
	}
	return fmt.Sprintf("instance %q is in managed mode; out-of-schema native config writes are blocked", e.InstanceID)
}

type FileNode struct {
	Path  string `json:"path"`
	IsDir bool   `json:"is_dir"`
	Size  int64  `json:"size"`
}

type Manager struct {
	store *store.Store
	reg   *registry.Registry
	orch  *docker.Orchestrator
}

func NewManager(st *store.Store, reg *registry.Registry, orch *docker.Orchestrator) *Manager {
	return &Manager{store: st, reg: reg, orch: orch}
}

func (m *Manager) ListFiles(instanceID string) ([]FileNode, error) {
	if _, ok := m.store.GetInstance(instanceID); !ok {
		return nil, fmt.Errorf("instance %q not found", instanceID)
	}
	root := m.orch.InstanceDir(instanceID)
	var nodes []FileNode
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if p == root {
			return nil
		}
		rel, rErr := filepath.Rel(root, p)
		if rErr != nil {
			return rErr
		}
		nodes = append(nodes, FileNode{
			Path:  filepath.ToSlash(rel),
			IsDir: info.IsDir(),
			Size:  info.Size(),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Path < nodes[j].Path })
	return nodes, nil
}

func (m *Manager) ReadFile(instanceID, relPath string) (string, error) {
	full, err := m.safePath(instanceID, relPath)
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (m *Manager) WriteFile(instanceID, relPath, content, note string, force bool) (string, error) {
	inst, ok := m.store.GetInstance(instanceID)
	if !ok {
		return "", fmt.Errorf("instance %q not found", instanceID)
	}
	if inst.ManagementMode != model.ModeUnlocked && !force {
		return "", &SchemaOutOfBoundsError{
			InstanceID: instanceID,
			Detail:     fmt.Sprintf("instance %q is in managed mode; unlock Escape Hatch explicitly before writing native config files", instanceID),
		}
	}
	full, err := m.safePath(instanceID, relPath)
	if err != nil {
		return "", err
	}

	var prev string
	if raw, rErr := os.ReadFile(full); rErr == nil {
		prev = string(raw)
	}

	if note == "" {
		note = "before editing " + relPath
	}
	_, _ = m.CreateSnapshot(instanceID, note)

	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		return "", err
	}
	if inst.ManagementMode == model.ModeUnlocked || force {
		inst.ManagedDrift = true
		modeLabel := "Escape Hatch"
		if inst.ManagementMode != model.ModeUnlocked && force {
			modeLabel = "forced native write"
		}
		inst.DriftNote = "Native config modified outside schema via " + modeLabel + " (" + relPath + ")"
		inst.UpdatedAt = time.Now().UTC()
		_ = m.store.UpsertInstance(inst)
	}
	return UnifiedDiff(prev, content, "a/"+relPath, "b/"+relPath), nil
}

func (m *Manager) SetMode(instanceID string, mode model.ManagementMode) (model.Instance, error) {
	inst, ok := m.store.GetInstance(instanceID)
	if !ok {
		return model.Instance{}, fmt.Errorf("instance %q not found", instanceID)
	}
	if mode != model.ModeManaged && mode != model.ModeUnlocked {
		return model.Instance{}, fmt.Errorf("invalid management mode %q", mode)
	}
	inst.ManagementMode = mode
	if err := m.store.UpsertInstance(inst); err != nil {
		return model.Instance{}, err
	}
	return inst, nil
}

func (m *Manager) CreateSnapshot(instanceID, note string) (model.Snapshot, error) {
	if _, ok := m.store.GetInstance(instanceID); !ok {
		return model.Snapshot{}, fmt.Errorf("instance %q not found", instanceID)
	}
	snap := model.Snapshot{
		ID:         "snap-" + config.RandomHex(4),
		InstanceID: instanceID,
		Note:       note,
		CreatedAt:  time.Now().UTC(),
		Files:      m.orch.CollectInstanceFiles(instanceID),
	}
	if err := m.store.AddSnapshot(snap); err != nil {
		return model.Snapshot{}, err
	}
	return snap, nil
}

func (m *Manager) Rollback(snapshotID string) (model.Snapshot, error) {
	snap, ok := m.store.GetSnapshot(snapshotID)
	if !ok {
		return model.Snapshot{}, fmt.Errorf("snapshot %q not found", snapshotID)
	}
	if snap.InstanceID == "" {
		return model.Snapshot{}, fmt.Errorf("snapshot %q has no target instance", snapshotID)
	}
	if _, exists := m.store.GetInstance(snap.InstanceID); !exists {
		return model.Snapshot{}, fmt.Errorf("target instance %q for snapshot %q no longer exists", snap.InstanceID, snapshotID)
	}

	_, _ = m.CreateSnapshot(snap.InstanceID, "pre-rollback backup before "+snapshotID)

	for rel, content := range snap.Files {
		full, err := m.safePath(snap.InstanceID, rel)
		if err != nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return model.Snapshot{}, err
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			return model.Snapshot{}, err
		}
	}
	if inst, ok := m.store.GetInstance(snap.InstanceID); ok {
		inst.ManagementMode = model.ModeManaged
		inst.ManagedDrift = false
		inst.DriftNote = ""
		inst.UpdatedAt = time.Now().UTC()
		_ = m.store.UpsertInstance(inst)
	}
	return snap, nil
}

func (m *Manager) RestoreManaged(instanceID, snapshotID string) (model.Instance, model.Snapshot, error) {
	inst, ok := m.store.GetInstance(instanceID)
	if !ok {
		return model.Instance{}, model.Snapshot{}, fmt.Errorf("instance %q not found", instanceID)
	}
	targetSnapID := strings.TrimSpace(snapshotID)
	if targetSnapID == "" {
		snaps := m.store.ListSnapshots(instanceID)
		if len(snaps) > 0 {
			targetSnapID = snaps[0].ID
		}
	}
	var restoredSnap model.Snapshot
	if targetSnapID != "" {
		s, err := m.Rollback(targetSnapID)
		if err != nil {
			return model.Instance{}, model.Snapshot{}, err
		}
		restoredSnap = s
	} else {
		inst.ManagementMode = model.ModeManaged
		inst.ManagedDrift = false
		inst.DriftNote = ""
		inst.UpdatedAt = time.Now().UTC()
		if err := m.store.UpsertInstance(inst); err != nil {
			return model.Instance{}, model.Snapshot{}, err
		}
	}
	updated, _ := m.store.GetInstance(instanceID)
	return updated, restoredSnap, nil
}

func (m *Manager) ResetDefault(instanceID string) error {
	inst, ok := m.store.GetInstance(instanceID)
	if !ok {
		return fmt.Errorf("instance %q not found", instanceID)
	}
	if inst.SourceType == model.SourceTypeCustomCompose {
		return fmt.Errorf("custom compose project %q has no built-in official template; use Snapshot Rollback instead", instanceID)
	}
	if inst.SourceType == model.SourceTypeCustomImage {
		_, _ = m.CreateSnapshot(instanceID, "before reset-default")
		inst.ManagementMode = model.ModeManaged
		if err := m.orch.WriteInstanceCompose(inst, m.orch.ResolveSpec(inst)); err != nil {
			return err
		}
		return m.store.UpsertInstance(inst)
	}
	spec, ok := m.reg.Get(inst.ModuleID)
	if !ok {
		return fmt.Errorf("module %q not found", inst.ModuleID)
	}
	_, _ = m.CreateSnapshot(instanceID, "before reset-default")

	files, err := m.reg.DefaultFiles(inst.ModuleID, inst.Name)
	if err != nil {
		return err
	}
	for rel, content := range files {
		full, sErr := m.safePath(instanceID, rel)
		if sErr != nil {
			return sErr
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			return err
		}
	}
	inst.ManagementMode = model.ModeManaged
	inst.ManagedDrift = false
	inst.DriftNote = ""
	if err := m.orch.WriteInstanceCompose(inst, spec); err != nil {
		return err
	}
	return m.store.UpsertInstance(inst)
}

func (m *Manager) GetEnv(instanceID string) (map[string]string, error) {
	inst, ok := m.store.GetInstance(instanceID)
	if !ok {
		return nil, fmt.Errorf("instance %q not found", instanceID)
	}
	out := make(map[string]string)
	for k, v := range inst.Env {
		out[k] = v
	}
	if raw, err := m.ReadFile(instanceID, ".env"); err == nil {
		for _, line := range splitLines(raw) {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			k, v, hasEq := strings.Cut(trimmed, "=")
			if hasEq && strings.TrimSpace(k) != "" {
				out[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
	}
	return out, nil
}

func (m *Manager) SetEnv(instanceID string, env map[string]string) (map[string]string, error) {
	inst, ok := m.store.GetInstance(instanceID)
	if !ok {
		return nil, fmt.Errorf("instance %q not found", instanceID)
	}
	_, _ = m.CreateSnapshot(instanceID, "before .env update")
	clean := make(map[string]string, len(env))

	if hp := strings.TrimSpace(inst.Env["MID_HTTP_LOOPBACK"]); hp != "" {
		clean["MID_HTTP_LOOPBACK"] = hp
	}
	for k, v := range env {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		clean[key] = v
	}
	inst.Env = clean
	if err := m.orch.WriteEnvFile(inst); err != nil {
		return nil, err
	}
	if err := m.store.UpsertInstance(inst); err != nil {
		return nil, err
	}
	return clean, nil
}

func (m *Manager) safePath(instanceID, relPath string) (string, error) {
	if _, ok := m.store.GetInstance(instanceID); !ok {
		return "", fmt.Errorf("instance %q not found", instanceID)
	}
	root, err := filepath.Abs(m.orch.InstanceDir(instanceID))
	if err != nil {
		return "", err
	}
	clean := filepath.Clean(filepath.FromSlash(strings.TrimSpace(relPath)))
	if clean == "" || clean == "." || filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return "", fmt.Errorf("invalid relative path %q", relPath)
	}
	full := filepath.Join(root, clean)
	if !strings.HasPrefix(full, root+string(os.PathSeparator)) {
		return "", fmt.Errorf("path escapes workspace: %q", relPath)
	}

	if realRoot, err1 := filepath.EvalSymlinks(root); err1 == nil {
		if realFull, err2 := filepath.EvalSymlinks(full); err2 == nil {
			if !strings.HasPrefix(realFull, realRoot+string(os.PathSeparator)) && realFull != realRoot {
				return "", fmt.Errorf("symlink escapes workspace: %q", relPath)
			}
		}
	}
	return full, nil
}

func UnifiedDiff(oldText, newText, oldLabel, newLabel string) string {
	if oldText == newText {
		return ""
	}
	a := splitLines(oldText)
	b := splitLines(newText)
	n, m := len(a), len(b)
	if int64(n)*int64(m) > 4_000_000 {
		return fmt.Sprintf("--- %s\n+++ %s\n@@ -1,%d +1,%d @@\n(file too large for full LCS diff: %d -> %d lines)\n",
			oldLabel, newLabel, n, m, n, m)
	}

	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	var out strings.Builder
	out.WriteString(fmt.Sprintf("--- %s\n", oldLabel))
	out.WriteString(fmt.Sprintf("+++ %s\n", newLabel))
	out.WriteString(fmt.Sprintf("@@ -1,%d +1,%d @@\n", n, m))

	i, j := 0, 0
	for i < n && j < m {
		if a[i] == b[j] {
			out.WriteString(" " + a[i] + "\n")
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			out.WriteString("-" + a[i] + "\n")
			i++
		} else {
			out.WriteString("+" + b[j] + "\n")
			j++
		}
	}
	for ; i < n; i++ {
		out.WriteString("-" + a[i] + "\n")
	}
	for ; j < m; j++ {
		out.WriteString("+" + b[j] + "\n")
	}
	return out.String()
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
