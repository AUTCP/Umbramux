package spec

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
	"github.com/umbramux/umbramux/umbramux-core/store"
)

const maxRetainedSnapshots = 30

type SnapshotSummary struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Note      string    `json:"note"`
	Ports     int       `json:"ports"`
	Domains   int       `json:"domains"`
	Workloads int       `json:"workloads"`
}

type SnapshotRecord struct {
	ID            string    `json:"id"`
	CreatedAt     time.Time `json:"created_at"`
	Note          string    `json:"note"`
	Document      Document  `json:"document"`
	ConfigExisted bool      `json:"config_existed"`
	StateExisted  bool      `json:"state_existed"`
	ConfigRaw     string    `json:"config_raw,omitempty"`
	StateRaw      string    `json:"state_raw,omitempty"`
}

func SaveSnapshot(cfg *config.Config, st *store.Store, note string) (SnapshotRecord, error) {
	if cfg == nil || strings.TrimSpace(cfg.DataDir) == "" {
		return SnapshotRecord{}, fmt.Errorf("data dir required for spec snapshot")
	}
	dir := cfg.SpecSnapshotsDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return SnapshotRecord{}, err
	}
	now := time.Now().UTC()
	id := fmt.Sprintf("spec-%s-%s", now.Format("20060102T150405Z"), config.RandomHex(3))
	cfgRaw, cfgErr := os.ReadFile(filepath.Join(cfg.DataDir, "config.json"))
	if cfgErr != nil && !os.IsNotExist(cfgErr) {
		return SnapshotRecord{}, fmt.Errorf("read config.json for snapshot: %w", cfgErr)
	}
	stateRaw, stateErr := os.ReadFile(filepath.Join(cfg.DataDir, "state.json"))
	if stateErr != nil && !os.IsNotExist(stateErr) {
		return SnapshotRecord{}, fmt.Errorf("read state.json for snapshot: %w", stateErr)
	}
	rec := SnapshotRecord{
		ID:            id,
		CreatedAt:     now,
		Note:          note,
		Document:      Export(cfg, st),
		ConfigExisted: cfgErr == nil,
		StateExisted:  stateErr == nil,
		ConfigRaw:     string(cfgRaw),
		StateRaw:      string(stateRaw),
	}
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return SnapshotRecord{}, err
	}
	dst := filepath.Join(dir, id+".json")
	if err := writeFileAtomic(dst, raw, 0o600); err != nil {
		return SnapshotRecord{}, err
	}
	pruneOldSnapshots(dir)
	return rec, nil
}

func ListSnapshots(dataDir string) ([]SnapshotSummary, error) {
	dir := filepath.Join(dataDir, "spec-snapshots")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []SnapshotSummary{}, nil
		}
		return nil, err
	}
	var out []SnapshotSummary
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".json") {
			continue
		}
		raw, rErr := os.ReadFile(filepath.Join(dir, ent.Name()))
		if rErr != nil {
			continue
		}
		var rec SnapshotRecord
		if uErr := json.Unmarshal(raw, &rec); uErr != nil {
			continue
		}
		out = append(out, SnapshotSummary{
			ID:        rec.ID,
			CreatedAt: rec.CreatedAt,
			Note:      rec.Note,
			Ports:     len(rec.Document.Ports),
			Domains:   len(rec.Document.Domains),
			Workloads: len(effectiveWorkloads(rec.Document)),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func LoadSnapshot(dataDir, id string) (SnapshotRecord, error) {
	cleanID := strings.TrimSpace(id)
	if cleanID == "" || strings.Contains(cleanID, "..") || strings.ContainsAny(cleanID, `/\`) {
		return SnapshotRecord{}, fmt.Errorf("invalid snapshot id %q", id)
	}
	path := filepath.Join(dataDir, "spec-snapshots", cleanID+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return SnapshotRecord{}, fmt.Errorf("snapshot %q not found", cleanID)
	}
	var rec SnapshotRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return SnapshotRecord{}, err
	}
	return rec, nil
}

func Rollback(ctx context.Context, cfg *config.Config, st *store.Store, pm *portmgr.Manager, snapshotID string, reload bool) (SnapshotSummary, error) {
	if cfg == nil || strings.TrimSpace(cfg.DataDir) == "" {
		return SnapshotSummary{}, fmt.Errorf("data dir required")
	}
	rec, err := LoadSnapshot(cfg.DataDir, snapshotID)
	if err != nil {
		return SnapshotSummary{}, err
	}
	if err := restoreSnapshotFiles(cfg, st, rec); err != nil {
		return SnapshotSummary{}, err
	}
	if reload && pm != nil {
		pm.ForceReload()
		_ = pm.SyncOuterRouter(ctx)
		if st != nil {
			if _, hasMid := st.GetInstance(portmgr.MidNginxInstanceID); hasMid {
				_, _ = pm.ApplyMidNginx(ctx, true)
			}
		}
		_, _ = pm.ApplyPortHopping(ctx)
	}
	return SnapshotSummary{
		ID:        rec.ID,
		CreatedAt: rec.CreatedAt,
		Note:      rec.Note,
		Ports:     len(rec.Document.Ports),
		Domains:   len(rec.Document.Domains),
		Workloads: len(effectiveWorkloads(rec.Document)),
	}, nil
}

func restoreSnapshotFiles(cfg *config.Config, st *store.Store, rec SnapshotRecord) error {
	cfgPath := filepath.Join(cfg.DataDir, "config.json")
	if rec.ConfigRaw != "" {
		if err := writeFileAtomic(cfgPath, []byte(rec.ConfigRaw), 0o600); err != nil {
			return err
		}
		cfg.ForceReload()
	} else if !rec.ConfigExisted {
		_ = os.Remove(cfgPath)
	}
	if st != nil {
		statePath := filepath.Join(cfg.DataDir, "state.json")
		if rec.StateRaw != "" {
			if err := writeFileAtomic(statePath, []byte(rec.StateRaw), 0o600); err != nil {
				return err
			}
			_ = st.ForceReload()
		} else if !rec.StateExisted {

			if err := writeFileAtomic(statePath, []byte("{}\n"), 0o600); err != nil {
				return err
			}
			_ = st.ForceReload()
		}
	}
	return nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp := fmt.Sprintf("%s.tmp.%d", path, os.Getpid())
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return os.WriteFile(path, data, perm)
	}
	return nil
}

func pruneOldSnapshots(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type item struct {
		name string
		mod  time.Time
	}
	var files []item
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if fi, iErr := e.Info(); iErr == nil {
			files = append(files, item{name: e.Name(), mod: fi.ModTime()})
		}
	}
	if len(files) <= maxRetainedSnapshots {
		return
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].mod.After(files[j].mod)
	})
	for _, old := range files[maxRetainedSnapshots:] {
		_ = os.Remove(filepath.Join(dir, old.name))
	}
}
