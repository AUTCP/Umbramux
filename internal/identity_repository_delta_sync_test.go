package internal_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/traffic"
	"github.com/umbramux/umbramux/webui"
)

func TestIdentityRepositoryPaginationConcurrentQuotaAndDeltaSync(t *testing.T) {
	st := newTestStack(t)
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()

	panelPath := st.cfg.EffectivePanelPath()
	apiKey := st.cfg.APIToken
	doAdmin := func(method, rel string, body any) (*http.Response, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			rdr = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, ts.URL+panelPath+"/api/admin"+rel, rdr)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+apiKey)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, raw
	}

	ctx := context.Background()
	built, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "xray",
		ProtocolID: "vless-reality",
		NodeName:   "id-repo-edge",
		Domain:     "198.51.100.80",
		Port:       443,
		Params:     map[string]any{"sni": "www.microsoft.com"},
	}, false)
	if err != nil || len(built.Instances) != 1 {
		t.Fatalf("build xray instance failed: %v", err)
	}
	instID := built.Instances[0].ID

	var ops []traffic.DeltaSyncOp
	q10 := 10.0
	for i := 1; i <= 60; i++ {
		tags := []string{"standard"}
		if i%5 == 0 {
			tags = []string{"vip", "tier-a"}
		}
		ops = append(ops, traffic.DeltaSyncOp{
			Op:         "upsert",
			ExternalID: fmt.Sprintf("ext-user-%03d", i),
			InstanceID: instID,
			Name:       fmt.Sprintf("user-%03d", i),
			QuotaGB:    &q10,
			Tags:       tags,
			ProtocolBindings: []model.IdentityBinding{
				{InstanceID: instID, Protocol: "vless", Credential: fmt.Sprintf("00000000-0000-4000-8000-%012d", i)},
			},
		})
	}

	syncResp, syncRaw := doAdmin(http.MethodPost, "/identities/delta-sync", traffic.DeltaSyncRequest{
		BatchID: "batch-v080-001",
		Ops:     ops,
	})
	if syncResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /identities/delta-sync -> %d: %s", syncResp.StatusCode, string(syncRaw))
	}
	var syncRep traffic.DeltaSyncReport
	if err := json.Unmarshal(syncRaw, &syncRep); err != nil {
		t.Fatal(err)
	}
	if syncRep.Duplicate || syncRep.Upserted != 60 || syncRep.TotalUsers != 60 || len(syncRep.Errors) != 0 {
		t.Fatalf("unexpected initial delta-sync report: %+v", syncRep)
	}

	dupResp, dupRaw := doAdmin(http.MethodPost, "/identities/delta-sync", traffic.DeltaSyncRequest{
		BatchID: "batch-v080-001",
		Ops:     ops,
	})
	if dupResp.StatusCode != http.StatusOK {
		t.Fatalf("replay delta-sync -> %d: %s", dupResp.StatusCode, string(dupRaw))
	}
	var dupRep traffic.DeltaSyncReport
	if err := json.Unmarshal(dupRaw, &dupRep); err != nil {
		t.Fatal(err)
	}
	if !dupRep.Duplicate || dupRep.Applied != 0 || dupRep.TotalUsers != 60 {
		t.Fatalf("replayed batch_id must be idempotent duplicate: %+v", dupRep)
	}

	qResp, qRaw := doAdmin(http.MethodGet, "/identities/query?page=2&page_size=20&tag=vip", nil)
	if qResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /identities/query -> %d: %s", qResp.StatusCode, string(qRaw))
	}
	var vipPage traffic.IdentityPage
	if err := json.Unmarshal(qRaw, &vipPage); err != nil {
		t.Fatal(err)
	}
	if vipPage.Total != 12 || vipPage.TotalPages != 1 || len(vipPage.Items) != 0 {
		t.Fatalf("expected 12 vip identities on 1 page (page 2 empty), got %+v", vipPage)
	}

	p1Resp, p1Raw := doAdmin(http.MethodGet, "/identities/query?page=1&page_size=25&sort_by=name", nil)
	if p1Resp.StatusCode != http.StatusOK {
		t.Fatalf("GET page 1 -> %d", p1Resp.StatusCode)
	}
	var p1 traffic.IdentityPage
	if err := json.Unmarshal(p1Raw, &p1); err != nil {
		t.Fatal(err)
	}
	if p1.Total != 60 || len(p1.Items) != 25 || !p1.HasNext || p1.TotalPages != 3 {
		t.Fatalf("unexpected page 1 metadata: total=%d len=%d hasNext=%v pages=%d", p1.Total, len(p1.Items), p1.HasNext, p1.TotalPages)
	}

	targetIdent := p1.Items[0]
	var wg sync.WaitGroup
	const workers = 20
	const chunkBytes = int64(1024 * 1024)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, uErr := st.traffic.RecordUsage(ctx, targetIdent.ID, chunkBytes, chunkBytes*2)
			if uErr != nil {
				t.Errorf("concurrent RecordUsage failed: %v", uErr)
			}
		}()
	}
	wg.Wait()

	afterIdent, ok := st.traffic.Repository().Get(targetIdent.ID)
	if !ok {
		t.Fatalf("target identity disappeared after concurrent updates")
	}
	wantUp := int64(workers) * chunkBytes
	wantDown := int64(workers) * chunkBytes * 2
	if afterIdent.UpBytes != wantUp || afterIdent.DownBytes != wantDown {
		t.Fatalf("lost bytes under concurrent RecordUsage: got up=%d down=%d want up=%d down=%d", afterIdent.UpBytes, afterIdent.DownBytes, wantUp, wantDown)
	}

	beforeDelRev := st.traffic.IdentityRepoStats().MaxRevision
	delResp, delRaw := doAdmin(http.MethodPost, "/identities/delta-sync", traffic.DeltaSyncRequest{
		BatchID: "batch-v080-del",
		Ops: []traffic.DeltaSyncOp{
			{Op: "delete", ExternalID: "ext-user-060"},
		},
	})
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("delete delta-sync -> %d: %s", delResp.StatusCode, string(delRaw))
	}

	feedResp, feedRaw := doAdmin(http.MethodGet, fmt.Sprintf("/identities/delta?since_revision=%d", beforeDelRev), nil)
	if feedResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /identities/delta -> %d: %s", feedResp.StatusCode, string(feedRaw))
	}
	var feed traffic.IdentityDeltaFeed
	if err := json.Unmarshal(feedRaw, &feed); err != nil {
		t.Fatal(err)
	}
	if len(feed.DeletedIDs) != 1 || feed.MaxRevision <= beforeDelRev {
		t.Fatalf("expected 1 deleted tombstone after delta delete, got %+v", feed)
	}

	stResp, stRaw := doAdmin(http.MethodGet, "/identities/stats", nil)
	if stResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /identities/stats -> %d: %s", stResp.StatusCode, string(stRaw))
	}
	var repoStats traffic.IdentityRepoStats
	if err := json.Unmarshal(stRaw, &repoStats); err != nil {
		t.Fatal(err)
	}
	if repoStats.Total != 59 || repoStats.Backend != "embedded-indexed-store" {
		t.Fatalf("unexpected repo stats: %+v", repoStats)
	}

	uiH := webui.EmbeddedHandler()
	rr := httptest.NewRecorder()
	uiH.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/app.js", nil))
	for _, tok := range []string{"/identities/query", "searchIdentityDrawer", "openEditIdentityModal", "saveEditIdentity"} {
		if !bytes.Contains(rr.Body.Bytes(), []byte(tok)) {
			t.Fatalf("app.js missing paginated identity token %q", tok)
		}
	}
}
