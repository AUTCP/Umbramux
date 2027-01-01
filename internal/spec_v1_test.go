package internal_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/spec"
)

func TestFinalizedCoreV1SpecSnapshotsRollbackAndWorkloads(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	for _, tpl := range []string{
		"core-spec-single-domain.json",
		"core-spec-multi-domain.json",
		"core-spec-full-v1.json",
		"core-spec-agent-v1.json",
	} {
		doc, err := spec.LoadFile(filepath.Join("..", "templates", "standard", tpl))
		if err != nil {
			t.Fatalf("LoadFile %s: %v", tpl, err)
		}
		rep := spec.ValidateWithOptions(doc, spec.ValidateOptions{Strict: true})
		if !rep.Valid {
			t.Fatalf("template %s failed strict core/v1 validation: %+v", tpl, rep)
		}
	}

	legacyDoc := spec.Document{
		SchemaVersion: "core/v1alpha1",
		Cluster:       &spec.ClusterSpec{Role: "agent"},
	}
	nonStrict := spec.ValidateWithOptions(legacyDoc, spec.ValidateOptions{Strict: false})
	if !nonStrict.Valid || len(nonStrict.Warnings) < 2 {
		t.Fatalf("expected non-strict valid with warnings, got %+v", nonStrict)
	}
	strict := spec.ValidateWithOptions(legacyDoc, spec.ValidateOptions{Strict: true})
	if strict.Valid || len(strict.Errors) < 2 {
		t.Fatalf("expected strict mode to reject warnings, got %+v", strict)
	}

	origPanelPath := st.cfg.EffectivePanelPath()
	origRole := st.cfg.NodeRole

	desired := spec.Document{
		SchemaVersion: spec.SchemaVersion,
		Cluster: &spec.ClusterSpec{
			Role:           config.RoleMaster,
			NodeID:         "master-tokyo-01",
			Region:         "ap-northeast",
			Labels:         map[string]string{"tier": "control"},
			MasterEndpoint: "",
		},
		Panel: &spec.PanelSpec{
			PanelPath: "/p-v044-master",
			SubPath:   "/s-v044-master",
			DecoyMode: "404",
		},
		Gateway: &spec.GatewaySpec{
			Mode: "managed",
		},
		Ports: []spec.PortSpec{
			{
				Port:            9443,
				Protocol:        "tcp",
				Mode:            model.PortModeMux,
				DefaultAction:   "drop",
				ProbeMonitoring: true,
				Rules: []model.PortRule{
					{ID: "r-edge", Name: "r-edge", Enabled: true, Priority: 10, SNI: "edge.v1.example", TargetType: "instance", Target: "edge-svc"},
				},
			},
		},
		Workloads: []spec.WorkloadSpec{
			{
				ID:           "edge-svc",
				Image:        "nginx:alpine",
				Tag:          "alpine",
				Enabled:      true,
				InternalPort: 8080,
			},
		},
	}

	rep, err := spec.Apply(ctx, st.cfg, st.store, st.portMgr, desired, spec.ApplyOptions{
		Strict:             true,
		ReconcileWorkloads: true,
		Reload:             false,
		Note:               "apply v044 master",
		Orchestrator:       st.orch,
	})
	if err != nil || !rep.Applied || rep.SnapshotID == "" {
		t.Fatalf("Apply v044 failed: rep=%+v err=%v", rep, err)
	}
	if st.cfg.NodeRole != config.RoleMaster || st.cfg.NodeID != "master-tokyo-01" || st.cfg.EffectivePanelPath() != "/p-v044-master" {
		t.Fatalf("cluster/panel not applied: %+v", st.cfg.Snapshot())
	}
	if _, ok := st.store.GetInstance("edge-svc"); !ok {
		t.Fatalf("expected ReconcileWorkloads to create custom workload edge-svc")
	}

	hist, err := spec.ListSnapshots(st.cfg.DataDir)
	if err != nil || len(hist) != 1 || hist[0].ID != rep.SnapshotID {
		t.Fatalf("expected 1 spec snapshot %q, got %+v err=%v", rep.SnapshotID, hist, err)
	}

	if _, err := spec.Rollback(ctx, st.cfg, st.store, st.portMgr, rep.SnapshotID, false); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if st.cfg.EffectivePanelPath() != origPanelPath || st.cfg.NodeRole != origRole {
		t.Fatalf("rollback failed to restore config: panel=%q role=%q", st.cfg.EffectivePanelPath(), st.cfg.NodeRole)
	}
	if _, exists := st.store.GetPortPolicy(9443, "tcp"); exists {
		t.Fatalf("rollback failed to restore pre-apply port policies")
	}

	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()

	schemaReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/spec/schema", nil)
	schemaReq.Header.Set("Authorization", "Bearer "+st.cfg.APIToken)
	schemaResp, err := http.DefaultClient.Do(schemaReq)
	if err != nil || schemaResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/spec/schema failed: resp=%v err=%v", schemaResp, err)
	}
	var schemaObj map[string]any
	_ = json.NewDecoder(schemaResp.Body).Decode(&schemaObj)
	schemaResp.Body.Close()
	if schemaObj["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
		t.Fatalf("unexpected JSON schema payload: %+v", schemaObj)
	}

	histReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/spec/history", nil)
	histReq.Header.Set("Authorization", "Bearer "+st.cfg.APIToken)
	histResp, err := http.DefaultClient.Do(histReq)
	if err != nil || histResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/spec/history failed: resp=%v err=%v", histResp, err)
	}
	histResp.Body.Close()

	rbBody, _ := json.Marshal(map[string]any{"snapshot_id": rep.SnapshotID, "reload": false})
	rbReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/spec/rollback", bytes.NewReader(rbBody))
	rbReq.Header.Set("Authorization", "Bearer "+st.cfg.APIToken)
	rbResp, err := http.DefaultClient.Do(rbReq)
	if err != nil || rbResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/spec/rollback failed: resp=%v err=%v", rbResp, err)
	}
	rbResp.Body.Close()
}
