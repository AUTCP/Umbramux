package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/escapehatch"
	"github.com/umbramux/umbramux/umbramux-core/exporter"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/spec"
)

type TopologyNode struct {
	ID                  string   `json:"id"`
	Name                string   `json:"name"`
	Role                string   `json:"role"`
	Layer               int      `json:"layer"`
	ParentID            string   `json:"parent_id,omitempty"`
	PeerID              string   `json:"peer_id,omitempty"`
	Region              string   `json:"region,omitempty"`
	Tags                []string `json:"tags,omitempty"`
	Version             string   `json:"version,omitempty"`
	Healthy             bool     `json:"healthy"`
	LatencyMs           int64    `json:"latency_ms,omitempty"`
	IsLocal             bool     `json:"is_local,omitempty"`
	Discovered          bool     `json:"discovered,omitempty"`
	Switchable          bool     `json:"switchable"`
	DisclosureLevel     string   `json:"disclosure_level,omitempty"`
	ReverseControlScope string   `json:"reverse_control_scope,omitempty"`
	TokenScope          string   `json:"token_scope,omitempty"`
	NodeCount           int      `json:"node_count,omitempty"`
	InstanceCount       int      `json:"instance_count,omitempty"`
}

type TopologyEdge struct {
	From                string `json:"from"`
	To                  string `json:"to"`
	Direction           string `json:"direction"`
	CanControlDown      bool   `json:"can_control_down"`
	CanReverseControlUp bool   `json:"can_reverse_control_up"`
	DisclosureLevel     string `json:"disclosure_level"`
	ReverseControlScope string `json:"reverse_control_scope"`
	Healthy             bool   `json:"healthy"`
	LatencyMs           int64  `json:"latency_ms,omitempty"`
}

type TopologyGraph struct {
	LocalID     string         `json:"local_id"`
	LocalPeerID string         `json:"local_peer_id"`
	LocalRole   string         `json:"local_role"`
	Nodes       []TopologyNode `json:"nodes"`
	Edges       []TopologyEdge `json:"edges"`
	Tags        []string       `json:"tags"`
}

func (s *Server) handleFleetInfo(w http.ResponseWriter, r *http.Request) {
	boundPeer := boundPeerIDFromContext(r.Context())
	callerID := strings.TrimSpace(r.Header.Get("X-Umbramux-Caller-ID"))
	if callerID == "" {
		callerID = strings.TrimSpace(r.URL.Query().Get("peer_id"))
	}
	if boundPeer != "" {
		callerID = boundPeer
	}
	disc := model.DisclosureFull
	if callerID != "" {
		peer, found := s.findPeerByCallerID(callerID)
		if !found {
			disc = model.DisclosureNone
		} else {
			disc = model.NormalizeDisclosureLevel(peer.DisclosureLevel)
		}
		if disc == model.DisclosureNone {
			writeJSON(w, http.StatusForbidden, map[string]any{
				"error":            "host disclosure is disabled for this peer",
				"error_code":       "DISCLOSURE_FORBIDDEN",
				"disclosure_level": model.DisclosureNone,
				"caller_id":        callerID,
			})
			return
		}
	} else if tokenScopeFromContext(r.Context()) != config.TokenScopeFull {
		disc = model.DisclosureSummary
	}

	snap := s.cfg.Snapshot()
	localSrv, _ := s.store.GetServer("local")
	name := localSrv.Name
	if name == "" {
		name = s.localPeerID()
	}
	role := snap.NodeRole
	if role == "" {
		role = "standalone"
	}
	insts := s.store.ListInstances()
	nodes := s.store.ListNodes()

	out := map[string]any{
		"id":               s.localPeerID(),
		"name":             name,
		"role":             role,
		"region":           snap.NodeRegion,
		"version":          config.Version,
		"healthy":          true,
		"disclosure_level": disc,
		"instance_count":   len(insts),
		"node_count":       len(nodes),
	}
	if disc == model.DisclosureFull {
		instList := make([]map[string]any, 0, len(insts))
		for _, it := range insts {
			instList = append(instList, map[string]any{
				"id":        it.ID,
				"module_id": it.ModuleID,
				"category":  it.Category,
				"status":    it.Status,
			})
		}
		peers := make([]map[string]any, 0)
		for _, p := range s.store.ListServers() {
			if p.IsLocal {
				continue
			}
			peers = append(peers, map[string]any{
				"id":      p.ID,
				"name":    p.Name,
				"role":    model.NormalizeServerRole(p.Role),
				"region":  p.Region,
				"tags":    p.Tags,
				"healthy": p.Healthy,
				"version": p.Version,
			})
		}
		out["instances"] = instList
		out["peers"] = peers
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleServersTopology(w http.ResponseWriter, r *http.Request) {
	discover := r.URL.Query().Get("discover") == "1" || strings.EqualFold(r.URL.Query().Get("discover"), "true")
	servers := sanitizeServers(s.store.ListServers())
	snap := s.cfg.Snapshot()
	localRole := snap.NodeRole
	if localRole == "" {
		localRole = "standalone"
	}

	var localSrv model.ServerNode
	hasLocal := false
	for _, srv := range servers {
		if srv.IsLocal || srv.ID == "local" {
			localSrv = srv
			hasLocal = true
			break
		}
	}
	if !hasLocal {
		localSrv = model.ServerNode{ID: "local", Name: s.localPeerID(), IsLocal: true, Healthy: true}
	}

	tagSet := map[string]bool{}
	graph := TopologyGraph{
		LocalID:     localSrv.ID,
		LocalPeerID: s.localPeerID(),
		LocalRole:   localRole,
		Nodes: []TopologyNode{
			{
				ID:            localSrv.ID,
				Name:          localSrv.Name,
				Role:          localRole,
				Layer:         1,
				PeerID:        s.localPeerID(),
				Region:        snap.NodeRegion,
				Tags:          localSrv.Tags,
				Version:       config.Version,
				Healthy:       true,
				IsLocal:       true,
				Switchable:    true,
				NodeCount:     len(s.store.ListNodes()),
				InstanceCount: len(s.store.ListInstances()),
			},
		},
		Edges: []TopologyEdge{},
		Tags:  []string{},
	}
	for _, t := range localSrv.Tags {
		if tt := strings.TrimSpace(t); tt != "" {
			tagSet[tt] = true
		}
	}

	for _, srv := range servers {
		if srv.IsLocal || srv.ID == "local" {
			continue
		}
		role := model.NormalizeServerRole(srv.Role)
		disc := model.NormalizeDisclosureLevel(srv.DisclosureLevel)
		rev := model.NormalizeReverseControlScope(srv.ReverseControlScope)
		layer := 2
		parentID := srv.ParentID
		if role == model.ServerRoleMaster {
			layer = 0
		} else if parentID == "" {
			parentID = localSrv.ID
		}
		for _, t := range srv.Tags {
			if tt := strings.TrimSpace(t); tt != "" {
				tagSet[tt] = true
			}
		}
		graph.Nodes = append(graph.Nodes, TopologyNode{
			ID:                  srv.ID,
			Name:                srv.Name,
			Role:                role,
			Layer:               layer,
			ParentID:            parentID,
			PeerID:              srv.PeerID,
			Region:              srv.Region,
			Tags:                srv.Tags,
			Version:             srv.Version,
			Healthy:             srv.Healthy,
			LatencyMs:           srv.LatencyMs,
			Switchable:          true,
			DisclosureLevel:     disc,
			ReverseControlScope: rev,
			TokenScope:          srv.TokenScope,
		})
		if role == model.ServerRoleMaster {
			graph.Edges = append(graph.Edges, TopologyEdge{
				From:                srv.ID,
				To:                  localSrv.ID,
				Direction:           "upward",
				CanControlDown:      true,
				CanReverseControlUp: rev != model.ReverseScopeNone,
				DisclosureLevel:     disc,
				ReverseControlScope: rev,
				Healthy:             srv.Healthy,
				LatencyMs:           srv.LatencyMs,
			})
		} else {
			graph.Edges = append(graph.Edges, TopologyEdge{
				From:                localSrv.ID,
				To:                  srv.ID,
				Direction:           "downward",
				CanControlDown:      srv.HasToken,
				CanReverseControlUp: rev != model.ReverseScopeNone,
				DisclosureLevel:     disc,
				ReverseControlScope: rev,
				Healthy:             srv.Healthy,
				LatencyMs:           srv.LatencyMs,
			})
		}

		if discover && role != model.ServerRoleMaster {
			if fullSrv, ok := s.store.GetServer(srv.ID); ok && strings.TrimSpace(fullSrv.APIToken) != "" && fullSrv.APIURL != "" {
				subPeers := s.fetchRemotePeers(r.Context(), fullSrv)
				for _, sp := range subPeers {
					subID := srv.ID + "/" + sp.ID
					graph.Nodes = append(graph.Nodes, TopologyNode{
						ID:         subID,
						Name:       sp.Name,
						Role:       sp.Role,
						Layer:      3,
						ParentID:   srv.ID,
						Region:     sp.Region,
						Tags:       sp.Tags,
						Version:    sp.Version,
						Healthy:    sp.Healthy,
						Discovered: true,
						Switchable: false,
					})
					graph.Edges = append(graph.Edges, TopologyEdge{
						From:           srv.ID,
						To:             subID,
						Direction:      "discovered",
						CanControlDown: false,
						Healthy:        sp.Healthy,
					})
				}
			}
		}
	}

	for t := range tagSet {
		graph.Tags = append(graph.Tags, t)
	}
	sort.Strings(graph.Tags)
	writeJSON(w, http.StatusOK, graph)
}

func (s *Server) fetchRemotePeers(ctx context.Context, srv model.ServerNode) []struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Role    string   `json:"role"`
	Region  string   `json:"region"`
	Tags    []string `json:"tags"`
	Healthy bool     `json:"healthy"`
	Version string   `json:"version"`
} {
	baseURL, err := normalizeRemoteAPIURL(srv.APIURL)
	if err != nil {
		return nil
	}
	client := remoteHTTPClient(srv.InsecureSkipVerify, 3*time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/v1/core/fleet/info", nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Authorization", "Bearer "+srv.APIToken)
	req.Header.Set("X-Umbramux-Proxied", "1")
	req.Header.Set("X-Umbramux-Caller-ID", s.localPeerID())
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	var body struct {
		Peers []struct {
			ID      string   `json:"id"`
			Name    string   `json:"name"`
			Role    string   `json:"role"`
			Region  string   `json:"region"`
			Tags    []string `json:"tags"`
			Healthy bool     `json:"healthy"`
			Version string   `json:"version"`
		} `json:"peers"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256*1024)).Decode(&body); err != nil {
		return nil
	}
	return body.Peers
}

func (s *Server) handleUpdateServerPolicy(w http.ResponseWriter, r *http.Request, id string) {
	srv, ok := s.store.GetServer(id)
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("server %q not found", id))
		return
	}
	var body struct {
		Role                *string  `json:"role"`
		ParentID            *string  `json:"parent_id"`
		PeerID              *string  `json:"peer_id"`
		Tags                []string `json:"tags"`
		HasTags             bool     `json:"has_tags"`
		DisclosureLevel     *string  `json:"disclosure_level"`
		ReverseControlScope *string  `json:"reverse_control_scope"`
		TokenScope          *string  `json:"token_scope"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.Role != nil && !srv.IsLocal {
		srv.Role = model.NormalizeServerRole(*body.Role)
	}
	if body.ParentID != nil {
		srv.ParentID = strings.TrimSpace(*body.ParentID)
	}
	if body.PeerID != nil {
		srv.PeerID = strings.TrimSpace(*body.PeerID)
	}
	if body.Tags != nil || body.HasTags {
		clean := make([]string, 0, len(body.Tags))
		for _, t := range body.Tags {
			if tt := strings.TrimSpace(t); tt != "" {
				clean = append(clean, tt)
			}
		}
		srv.Tags = clean
	}
	if body.DisclosureLevel != nil {
		srv.DisclosureLevel = model.NormalizeDisclosureLevel(*body.DisclosureLevel)
	}
	if body.ReverseControlScope != nil {
		srv.ReverseControlScope = model.NormalizeReverseControlScope(*body.ReverseControlScope)
		srv.AllowReverseControl = srv.ReverseControlScope != model.ReverseScopeNone
	}
	if body.TokenScope != nil {
		if sc, ok := config.NormalizeTokenScope(*body.TokenScope); ok {
			srv.TokenScope = sc
		}
	}
	if err := s.store.UpsertServer(srv); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	saved, _ := s.store.GetServer(srv.ID)
	writeJSON(w, http.StatusOK, sanitizeServers([]model.ServerNode{saved})[0])
}

func (s *Server) resolveFleetTargets(selector string) []model.ServerNode {
	sel := strings.TrimSpace(selector)
	all := s.store.ListServers()
	if sel == "" || strings.EqualFold(sel, "all") {
		return all
	}
	if strings.HasPrefix(strings.ToLower(sel), "tag:") {
		wantTag := strings.TrimSpace(sel[4:])
		var matched []model.ServerNode
		for _, srv := range all {
			for _, t := range srv.Tags {
				if strings.EqualFold(strings.TrimSpace(t), wantTag) {
					matched = append(matched, srv)
					break
				}
			}
		}
		return matched
	}
	parts := strings.Split(sel, ",")
	seen := map[string]bool{}
	var matched []model.ServerNode
	for _, p := range parts {
		want := strings.TrimSpace(p)
		if want == "" {
			continue
		}
		for _, srv := range all {
			if (srv.ID == want || srv.Name == want) && !seen[srv.ID] {
				seen[srv.ID] = true
				matched = append(matched, srv)
				break
			}
		}
	}
	return matched
}

func (s *Server) fetchRemoteNodes(ctx context.Context, srv model.ServerNode) ([]model.ProxyNode, error) {
	baseURL, err := normalizeRemoteAPIURL(srv.APIURL)
	if err != nil {
		return nil, err
	}
	client := remoteHTTPClient(srv.InsecureSkipVerify, 10*time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/v1/core/nodes", nil)
	if err != nil {
		return nil, err
	}
	if srv.APIToken != "" {
		req.Header.Set("Authorization", "Bearer "+srv.APIToken)
	}
	req.Header.Set("X-Umbramux-Proxied", "1")
	req.Header.Set("X-Umbramux-Caller-ID", s.localPeerID())
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var list []model.ProxyNode
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4*1024*1024)).Decode(&list); err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Server) handleFleetSubscription(w http.ResponseWriter, r *http.Request, format string) {
	targetsParam := strings.TrimSpace(r.URL.Query().Get("targets"))
	if targetsParam == "" {
		targetsParam = "all"
	}
	targets := s.resolveFleetTargets(targetsParam)
	if len(targets) == 0 {
		writeErr(w, http.StatusNotFound, fmt.Errorf("no servers matched selector %q", targetsParam))
		return
	}

	var combined []model.ProxyNode
	errs := map[string]string{}
	targetIDs := make([]string, 0, len(targets))
	multi := len(targets) > 1
	for _, srv := range targets {
		targetIDs = append(targetIDs, srv.ID)
		var nodes []model.ProxyNode
		if srv.IsLocal {
			nodes = s.store.ListNodes()
		} else {
			rn, err := s.fetchRemoteNodes(r.Context(), srv)
			if err != nil {
				errs[srv.ID] = err.Error()
				continue
			}
			nodes = rn
		}
		prefix := "[" + srv.Name + "] "
		for _, n := range nodes {
			if multi && !strings.HasPrefix(n.Tag, "[") {
				n.Tag = prefix + n.Tag
			}
			combined = append(combined, n)
		}
	}

	ct, body, err := exporter.RenderSubscription(format, combined)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if r.URL.Query().Get("json") == "1" || strings.EqualFold(r.URL.Query().Get("json"), "true") {
		writeJSON(w, http.StatusOK, map[string]any{
			"format":       format,
			"targets":      targetIDs,
			"total_nodes":  len(combined),
			"errors":       errs,
			"content_type": ct,
			"body":         body,
		})
		return
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, body)
}

type fleetTargetResult struct {
	ServerID   string `json:"server_id"`
	ServerName string `json:"server_name"`
	Phase      string `json:"phase"`
	OK         bool   `json:"ok"`
	SnapshotID string `json:"snapshot_id,omitempty"`
	RolledBack bool   `json:"rolled_back,omitempty"`
	Warning    string `json:"warning,omitempty"`
	Error      string `json:"error,omitempty"`
	Report     any    `json:"report,omitempty"`
}

func (s *Server) callRemoteJSON(ctx context.Context, srv model.ServerNode, method, path string, payload any, timeout time.Duration) (int, []byte, error) {
	baseURL, err := normalizeRemoteAPIURL(srv.APIURL)
	if err != nil {
		return 0, nil, err
	}
	var rdr io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, err
		}
		rdr = bytes.NewReader(raw)
	}
	client := remoteHTTPClient(srv.InsecureSkipVerify, timeout)
	req, err := http.NewRequestWithContext(ctx, method, baseURL+path, rdr)
	if err != nil {
		return 0, nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if srv.APIToken != "" {
		req.Header.Set("Authorization", "Bearer "+srv.APIToken)
	}
	req.Header.Set("X-Umbramux-Proxied", "1")
	req.Header.Set("X-Umbramux-Caller-ID", s.localPeerID())
	if model.NormalizeServerRole(srv.Role) == model.ServerRoleMaster {
		req.Header.Set("X-Umbramux-Relation", "reverse")
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	return resp.StatusCode, body, nil
}

func (s *Server) handleFleetBatchApply(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Targets            string          `json:"targets"`
		Document           json.RawMessage `json:"document"`
		DryRun             bool            `json:"dry_run"`
		Strict             bool            `json:"strict"`
		PrunePorts         bool            `json:"prune_ports"`
		PruneDomains       bool            `json:"prune_domains"`
		PruneHopping       bool            `json:"prune_hopping"`
		ReconcileWorkloads bool            `json:"reconcile_workloads"`
		RollbackOnError    *bool           `json:"rollback_on_error"`
		Reload             *bool           `json:"reload"`
		Note               string          `json:"note"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var doc spec.Document
	if body.Strict {
		parsed, dErr := spec.DecodeStrictDocument(body.Document)
		if dErr != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"ok":         false,
				"applied":    false,
				"error":      dErr.Error(),
				"error_code": "SCHEMA_OUT_OF_BOUNDS",
				"warning":    escapehatch.MandatoryOutOfBoundsWarning,
			})
			return
		}
		doc = parsed
	} else {
		parsed, dErr := spec.Parse(body.Document)
		if dErr != nil {
			writeErr(w, http.StatusBadRequest, dErr)
			return
		}
		doc = parsed
	}
	targets := s.resolveFleetTargets(body.Targets)
	if len(targets) == 0 {
		writeErr(w, http.StatusNotFound, fmt.Errorf("no servers matched selector %q", body.Targets))
		return
	}
	rollbackOnErr := true
	if body.RollbackOnError != nil {
		rollbackOnErr = *body.RollbackOnError
	}
	reload := true
	if body.Reload != nil {
		reload = *body.Reload
	}
	note := strings.TrimSpace(body.Note)
	if note == "" {
		note = "fleet-batch-apply"
	}

	preflightResults := make([]fleetTargetResult, 0, len(targets))
	preflightOK := true
	for _, srv := range targets {
		res := fleetTargetResult{ServerID: srv.ID, ServerName: srv.Name, Phase: "preflight"}
		if srv.IsLocal {
			rep, err := spec.Apply(r.Context(), s.cfg, s.store, s.portMgr, doc, spec.ApplyOptions{
				DryRun:             true,
				Strict:             body.Strict,
				PrunePorts:         body.PrunePorts,
				PruneDomains:       body.PruneDomains,
				PruneHopping:       body.PruneHopping,
				ReconcileWorkloads: body.ReconcileWorkloads,
				Orchestrator:       s.orch,
				Note:               note,
				Reload:             reload,
			})
			res.Report = rep
			if err != nil {
				res.OK = false
				res.Error = err.Error()
				preflightOK = false
			} else {
				res.OK = true
			}
		} else {
			code, raw, err := s.callRemoteJSON(r.Context(), srv, http.MethodPost, "/api/v1/core/spec/apply", map[string]any{
				"document":            doc,
				"dry_run":             true,
				"strict":              body.Strict,
				"prune_ports":         body.PrunePorts,
				"prune_domains":       body.PruneDomains,
				"prune_hopping":       body.PruneHopping,
				"reconcile_workloads": body.ReconcileWorkloads,
				"note":                note,
				"reload":              reload,
			}, 30*time.Second)
			var parsed any
			_ = json.Unmarshal(raw, &parsed)
			res.Report = parsed
			if err != nil {
				res.OK = false
				res.Error = err.Error()
				preflightOK = false
			} else if code < 200 || code >= 300 {
				res.OK = false
				res.Error = fmt.Sprintf("HTTP %d: %s", code, strings.TrimSpace(string(raw)))
				preflightOK = false
			} else {
				res.OK = true
			}
		}
		preflightResults = append(preflightResults, res)
	}

	if !preflightOK {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"ok":         false,
			"applied":    false,
			"dry_run":    body.DryRun,
			"error":      "fleet preflight failed on one or more targets; zero servers mutated",
			"error_code": "FLEET_PREFLIGHT_FAILED",
			"results":    preflightResults,
		})
		return
	}
	if body.DryRun {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"applied": false,
			"dry_run": true,
			"results": preflightResults,
		})
		return
	}

	type appliedRecord struct {
		srv        model.ServerNode
		snapshotID string
		idx        int
	}
	applied := make([]appliedRecord, 0, len(targets))
	results := make([]fleetTargetResult, 0, len(targets))
	failed := false
	failMsg := ""

	for i, srv := range targets {
		res := fleetTargetResult{ServerID: srv.ID, ServerName: srv.Name, Phase: "apply"}
		if srv.IsLocal {
			rep, err := spec.Apply(r.Context(), s.cfg, s.store, s.portMgr, doc, spec.ApplyOptions{
				DryRun:             false,
				Strict:             body.Strict,
				PrunePorts:         body.PrunePorts,
				PruneDomains:       body.PruneDomains,
				PruneHopping:       body.PruneHopping,
				ReconcileWorkloads: body.ReconcileWorkloads,
				Orchestrator:       s.orch,
				Note:               note,
				Reload:             reload,
			})
			res.Report = rep
			res.SnapshotID = rep.SnapshotID
			if err != nil {
				res.OK = false
				res.Error = err.Error()
				failed = true
				failMsg = fmt.Sprintf("apply failed on %s: %v", srv.ID, err)
			} else {
				res.OK = true
				applied = append(applied, appliedRecord{srv: srv, snapshotID: res.SnapshotID, idx: i})
			}
		} else {
			code, raw, err := s.callRemoteJSON(r.Context(), srv, http.MethodPost, "/api/v1/core/spec/apply", map[string]any{
				"document":            doc,
				"dry_run":             false,
				"strict":              body.Strict,
				"prune_ports":         body.PrunePorts,
				"prune_domains":       body.PruneDomains,
				"prune_hopping":       body.PruneHopping,
				"reconcile_workloads": body.ReconcileWorkloads,
				"note":                note,
				"reload":              reload,
			}, 45*time.Second)
			var repObj struct {
				SnapshotID string `json:"snapshot_id"`
			}
			_ = json.Unmarshal(raw, &repObj)
			var parsed any
			_ = json.Unmarshal(raw, &parsed)
			res.Report = parsed
			res.SnapshotID = repObj.SnapshotID
			if err != nil {
				res.OK = false
				res.Error = err.Error()
				failed = true
				failMsg = fmt.Sprintf("apply failed on %s: %v", srv.ID, err)
			} else if code < 200 || code >= 300 {
				res.OK = false
				res.Error = fmt.Sprintf("HTTP %d: %s", code, strings.TrimSpace(string(raw)))
				failed = true
				failMsg = fmt.Sprintf("apply failed on %s (HTTP %d)", srv.ID, code)
			} else {
				res.OK = true
				applied = append(applied, appliedRecord{srv: srv, snapshotID: res.SnapshotID, idx: i})
			}
		}
		results = append(results, res)
		if failed {
			break
		}
	}

	if failed {
		rolledCount := 0
		missingSnap := false
		if rollbackOnErr {
			for j := len(applied) - 1; j >= 0; j-- {
				rec := applied[j]
				if rec.snapshotID == "" {
					missingSnap = true
					results[rec.idx].Error = strings.TrimSpace(results[rec.idx].Error + " rollback_err=missing snapshot_id")
					continue
				}
				var rbErr error
				if rec.srv.IsLocal {
					_, rbErr = spec.Rollback(r.Context(), s.cfg, s.store, s.portMgr, rec.snapshotID, reload)
				} else {
					code, raw, err := s.callRemoteJSON(r.Context(), rec.srv, http.MethodPost, "/api/v1/core/spec/rollback", map[string]any{
						"snapshot_id": rec.snapshotID,
						"reload":      reload,
					}, 30*time.Second)
					if err != nil {
						rbErr = err
					} else if code < 200 || code >= 300 {
						rbErr = fmt.Errorf("HTTP %d: %s", code, strings.TrimSpace(string(raw)))
					}
				}
				if rbErr == nil {
					results[rec.idx].RolledBack = true
					rolledCount++
				} else {
					results[rec.idx].Error = strings.TrimSpace(results[rec.idx].Error + " rollback_err=" + rbErr.Error())
				}
			}
		}
		allRolledBack := rollbackOnErr && !missingSnap && rolledCount == len(applied)
		errCode := "FLEET_PARTIAL_APPLY_FAILED"
		if rollbackOnErr {
			if allRolledBack {
				errCode = "FLEET_PARTIAL_APPLY_ROLLED_BACK"
			} else {
				errCode = "FLEET_PARTIAL_APPLY_ROLLBACK_INCOMPLETE"
			}
		}
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":           false,
			"applied":      false,
			"rolled_back":  allRolledBack,
			"rolled_count": rolledCount,
			"error":        failMsg,
			"error_code":   errCode,
			"results":      results,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"applied": true,
		"dry_run": false,
		"results": results,
	})
}

func (s *Server) handleFleetCertDistribute(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Domain            string `json:"domain"`
		CertID            string `json:"cert_id"`
		Targets           string `json:"targets"`
		AllowInsecureHTTP bool   `json:"allow_insecure_http"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var foundCert *model.Certificate
	for _, c := range s.store.ListCertificates() {
		if (body.CertID != "" && c.ID == body.CertID) || (body.Domain != "" && strings.EqualFold(c.Domain, strings.TrimSpace(body.Domain))) {
			cp := c
			foundCert = &cp
			break
		}
	}
	if foundCert == nil {
		writeErr(w, http.StatusNotFound, fmt.Errorf("certificate %q not found on local host", body.Domain+body.CertID))
		return
	}
	certBytes, err := os.ReadFile(foundCert.CertPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, fmt.Errorf("read cert file: %w", err))
		return
	}
	keyBytes, err := os.ReadFile(foundCert.KeyPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, fmt.Errorf("read key file: %w", err))
		return
	}

	targets := s.resolveFleetTargets(body.Targets)
	if len(targets) == 0 {
		writeErr(w, http.StatusNotFound, fmt.Errorf("no servers matched selector %q", body.Targets))
		return
	}

	results := make([]fleetTargetResult, 0, len(targets))
	pushed := 0
	failed := 0
	for _, srv := range targets {
		res := fleetTargetResult{ServerID: srv.ID, ServerName: srv.Name, Phase: "cert-push"}
		if srv.IsLocal {
			res.OK = true
			res.Report = map[string]any{"status": "local_source"}
			results = append(results, res)
			continue
		}
		var warn string
		if u, uErr := url.Parse(srv.APIURL); uErr == nil && strings.EqualFold(u.Scheme, "http") {
			if ip := net.ParseIP(u.Hostname()); ip == nil || !ip.IsLoopback() {
				if !body.AllowInsecureHTTP {
					res.OK = false
					res.Error = "refused to transmit TLS private key over plaintext HTTP on non-loopback endpoint (use HTTPS or set allow_insecure_http: true)"
					failed++
					results = append(results, res)
					continue
				}
				warn = "certificate private key transmitted over plaintext HTTP on non-loopback endpoint"
			}
		}
		code, raw, err := s.callRemoteJSON(r.Context(), srv, http.MethodPost, "/api/v1/core/certs/upload", map[string]any{
			"domain":   foundCert.Domain,
			"cert_pem": string(certBytes),
			"key_pem":  string(keyBytes),
		}, 20*time.Second)
		var parsed any
		_ = json.Unmarshal(raw, &parsed)
		res.Report = parsed
		if err != nil {
			res.OK = false
			res.Error = err.Error()
			failed++
		} else if code < 200 || code >= 300 {
			res.OK = false
			res.Error = fmt.Sprintf("HTTP %d: %s", code, strings.TrimSpace(string(raw)))
			failed++
		} else {
			res.OK = true
			if warn != "" {
				res.Warning = warn
			}
			pushed++
		}
		results = append(results, res)
	}

	status := http.StatusOK
	if failed > 0 && pushed == 0 {
		status = http.StatusBadGateway
	}
	writeJSON(w, status, map[string]any{
		"ok":           failed == 0,
		"domain":       foundCert.Domain,
		"pushed_count": pushed,
		"failed_count": failed,
		"results":      results,
	})
}
