package router

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/api"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/engine"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
	"github.com/umbramux/umbramux/umbramux-core/store"
	"github.com/umbramux/umbramux/umbramux-features/probe"
	"github.com/umbramux/umbramux/umbramux-features/security"
)

type InProcessRouter struct {
	cfg      *config.Config
	store    *store.Store
	orch     *docker.Orchestrator
	security *security.Evaluator
}

func NewInProcessRouter(cfg *config.Config, st *store.Store, orch *docker.Orchestrator, sec *security.Evaluator) *InProcessRouter {
	return &InProcessRouter{cfg: cfg, store: st, orch: orch, security: sec}
}

func NewFromEngine(eng *engine.Engine) *InProcessRouter {
	sec := security.NewEvaluator(eng.Cfg, eng.Store, eng.Orch, eng.Escape, nil)
	return NewInProcessRouter(eng.Cfg, eng.Store, eng.Orch, sec)
}

func HandleRPC(ctx context.Context, eng *engine.Engine, req contract.RPCRequest) (api.FeatureRPCResult, error) {
	var payload api.FeatureRPCPayload
	if err := contract.DecodeData(req.Payload, &payload); err != nil {
		return api.FeatureRPCResult{}, fmt.Errorf("decode feature rpc payload: %w", err)
	}
	rel := strings.Trim(strings.TrimSpace(payload.Path), "/")
	if rel == "" {
		rel = strings.Trim(strings.TrimSpace(req.Action), "/")
	}
	method := strings.ToUpper(strings.TrimSpace(payload.Method))
	if method == "" {
		method = http.MethodGet
	}

	q := url.Values{}
	for k, v := range payload.Query {
		q.Set(k, v)
	}
	rawURL := "http://umbramux-features/" + rel
	if enc := q.Encode(); enc != "" {
		rawURL += "?" + enc
	}
	var bodyReader io.Reader
	if len(payload.Body) > 0 {
		bodyReader = bytes.NewReader(payload.Body)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, rawURL, bodyReader)
	if err != nil {
		return api.FeatureRPCResult{}, err
	}
	if len(payload.Body) > 0 {
		httpReq.Header.Set("Content-Type", "application/json")
	}

	if payload.Language != "" && eng.Cfg != nil {
		eng.Cfg.SetLanguageInMemory(payload.Language)
	}

	rw := newMemResponseWriter()
	fr := NewFromEngine(eng)
	if !fr.HandleFeature(rw, httpReq, rel) {
		return api.FeatureRPCResult{
			Status: http.StatusNotFound,
			Body:   json.RawMessage(fmt.Sprintf(`{"error":"unknown umbramux-features route: %s %s"}`, method, rel)),
		}, nil
	}
	status := rw.status
	if status == 0 {
		status = http.StatusOK
	}
	return api.FeatureRPCResult{
		Status: status,
		Body:   json.RawMessage(bytes.TrimSpace(rw.buf.Bytes())),
	}, nil
}

func (f *InProcessRouter) HandleFeature(w http.ResponseWriter, r *http.Request, rel string) bool {
	switch {
	case rel == "security/host-audit" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, security.ScanHostEnvironment())
	case rel == "security/bbr" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, security.GetBBRStatus())
	case rel == "security/bbr/enable" && r.Method == http.MethodPost:
		res, err := security.EnableBBR()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "result": res})
			return true
		}
		writeJSON(w, http.StatusOK, res)
	case rel == "security/doctor" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, security.DiagnoseConfig(f.cfg, f.store, f.orch.CheckDocker(r.Context())))
	case rel == "security/doctor/fix" && r.Method == http.MethodPost:
		rep, actions, err := security.RepairConfig(f.cfg, f.store, f.orch.CheckDocker(r.Context()))
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return true
		}
		writeJSON(w, http.StatusOK, map[string]any{"report": rep, "actions": actions})
	case (rel == "security/exposure-score" || rel == "security/rprx-score") && r.Method == http.MethodGet:
		offline := r.URL.Query().Get("offline") == "true"
		writeJSON(w, http.StatusOK, f.security.EvaluateRPRX(r.Context(), offline))
	case rel == "security/probe-sni" && r.Method == http.MethodGet:
		dom := r.URL.Query().Get("domain")
		writeJSON(w, http.StatusOK, security.ProbeSNI(r.Context(), dom))
	case rel == "security/harden/panel-localhost" && r.Method == http.MethodPost:
		if err := f.security.HardenPanelLocalhost(); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return true
		}
		snap := f.cfg.Snapshot()
		writeJSON(w, http.StatusOK, map[string]any{"panel_mode": snap.PanelMode, "listen_addr": snap.ListenAddr})
	case rel == "security/harden/panel-https" && r.Method == http.MethodPost:
		ip := netutil.DetectPublicIP(r.Context())
		certPath, _, err := f.security.HardenPanelSelfSignedHTTPS(ip)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return true
		}
		snap := f.cfg.Snapshot()
		writeJSON(w, http.StatusOK, map[string]any{"panel_mode": snap.PanelMode, "panel_tls_tier": snap.PanelTLSTier, "cert_path": certPath})
	case rel == "security/harden/ban-cn" && r.Method == http.MethodPost:
		updated, err := f.security.HardenBanCN()
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return true
		}
		writeJSON(w, http.StatusOK, map[string]any{"updated_instances": updated})

	case rel == "diagnostics/disclaimer" && r.Method == http.MethodGet:
		lang := f.cfg.GetLanguage()
		writeJSON(w, http.StatusOK, map[string]any{
			"disclaimer":        probe.Disclaimer(lang),
			"speedtest_warning": probe.SpeedtestWarning(lang),
		})
	case rel == "diagnostics/ip-quality" && r.Method == http.MethodGet:
		ip := r.URL.Query().Get("ip")
		refresh := r.URL.Query().Get("refresh") == "true"
		writeJSON(w, http.StatusOK, probe.EvaluateIPQuality(r.Context(), ip, f.cfg.CacheDir(), f.cfg.GetProbeAPIKeys(), refresh, f.cfg.GetLanguage()))
	case rel == "diagnostics/external" && r.Method == http.MethodPost:
		var body probe.ExternalProbeRequest
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return true
		}
		keys := f.cfg.GetProbeAPIKeys()
		body.GlobalpingToken = keys["globalping"]
		body.Lang = f.cfg.GetLanguage()
		rep, err := probe.RunExternalProbe(r.Context(), body)
		if err != nil && body.IncludeChina && !body.ConfirmedRisk {
			writeJSON(w, http.StatusPreconditionRequired, rep)
			return true
		}
		writeJSON(w, http.StatusOK, rep)
	case rel == "diagnostics/cf-speedtest" && r.Method == http.MethodPost:
		writeJSON(w, http.StatusOK, probe.RunCloudflareSpeedtest(r.Context(), f.cfg.GetLanguage()))
	case rel == "diagnostics/iperf3" && r.Method == http.MethodPost:
		var body struct {
			Host     string `json:"host"`
			Port     int    `json:"port"`
			Duration int    `json:"duration"`
			Reverse  bool   `json:"reverse"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return true
		}
		snap := f.cfg.Snapshot()
		writeJSON(w, http.StatusOK, probe.RunIperf3Client(r.Context(), f.orch.Runner(), snap.DockerBin, body.Host, body.Port, body.Duration, body.Reverse))
	case rel == "diagnostics/nexttrace" && r.Method == http.MethodPost:
		var body struct {
			ConfirmRisk bool `json:"confirm_risk"`
		}
		_ = decodeJSON(r, &body)
		snap := f.cfg.Snapshot()
		rep, err := probe.RunNextTraceChinaReturn(r.Context(), f.orch.Runner(), snap.DockerBin, body.ConfirmRisk, snap.Language)
		if err != nil && !body.ConfirmRisk {
			writeJSON(w, http.StatusPreconditionRequired, rep)
			return true
		}
		writeJSON(w, http.StatusOK, rep)

	case rel == "probe/catalog" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, probe.Catalog())
	case rel == "probe/unlock" && r.Method == http.MethodPost:
		var body struct {
			Targets []string `json:"targets"`
		}
		_ = decodeJSON(r, &body)
		writeJSON(w, http.StatusOK, probe.RunUnlockChecks(r.Context(), body.Targets))
	case rel == "probe/speedtest" && r.Method == http.MethodPost:
		snap := f.cfg.Snapshot()
		writeJSON(w, http.StatusOK, probe.RunSpeedtest(r.Context(), f.orch.Runner(), snap.DockerBin))
	case rel == "probe/cn-ping" && r.Method == http.MethodPost:
		var body struct {
			ConfirmRisk bool `json:"confirm_risk"`
		}
		_ = decodeJSON(r, &body)
		res, err := probe.RunRiskyChinaPing(r.Context(), f.orch.Runner(), body.ConfirmRisk)
		if err != nil {
			writeJSON(w, http.StatusPreconditionRequired, res)
			return true
		}
		writeJSON(w, http.StatusOK, res)
	default:
		return false
	}
	return true
}

type memResponseWriter struct {
	header http.Header
	status int
	buf    bytes.Buffer
}

func newMemResponseWriter() *memResponseWriter {
	return &memResponseWriter{header: make(http.Header)}
}

func (m *memResponseWriter) Header() http.Header         { return m.header }
func (m *memResponseWriter) WriteHeader(code int)        { m.status = code }
func (m *memResponseWriter) Write(p []byte) (int, error) { return m.buf.Write(p) }

func decodeJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return nil
	}
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 4*1024*1024)).Decode(dst)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}
