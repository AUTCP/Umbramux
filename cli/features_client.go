package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/api"
)

type featureMemResponseWriter struct {
	header http.Header
	status int
	buf    bytes.Buffer
}

func newFeatureMemResponseWriter() *featureMemResponseWriter {
	return &featureMemResponseWriter{header: make(http.Header)}
}

func (m *featureMemResponseWriter) Header() http.Header         { return m.header }
func (m *featureMemResponseWriter) WriteHeader(code int)        { m.status = code }
func (m *featureMemResponseWriter) Write(p []byte) (int, error) { return m.buf.Write(p) }

type featureDoctorIssue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	AutoFix  bool   `json:"auto_fix"`
	Message  string `json:"message"`
	FixHint  string `json:"fix_hint"`
}

type featureDoctorReport struct {
	Healthy        bool                 `json:"healthy"`
	BinaryVersion  string               `json:"binary_version"`
	ConfigVersion  string               `json:"config_version"`
	DockerOK       bool                 `json:"docker_ok"`
	Issues         []featureDoctorIssue `json:"issues"`
	BestFixCommand string               `json:"best_fix_command,omitempty"`
}

type featureDoctorFixResp struct {
	Report  featureDoctorReport `json:"report"`
	Actions []string            `json:"actions"`
}

type featureHostFinding struct {
	Path        string `json:"path"`
	Kind        string `json:"kind"`
	Description string `json:"description"`
}

type featureHostAuditReport struct {
	OS           string               `json:"os"`
	Arch         string               `json:"arch"`
	BBREnabled   bool                 `json:"bbr_enabled"`
	TCPCongest   string               `json:"tcp_congestion"`
	Findings     []featureHostFinding `json:"findings"`
	HasConflicts bool                 `json:"has_conflicts"`
}

type featureBBRStatus struct {
	OS                   string   `json:"os"`
	Kernel               string   `json:"kernel"`
	CurrentCongestion    string   `json:"current_congestion"`
	DefaultQdisc         string   `json:"default_qdisc"`
	AvailableCongestions []string `json:"available_congestions,omitempty"`
	BBREnabled           bool     `json:"bbr_enabled"`
	BBRAvailable         bool     `json:"bbr_available"`
	SysctlConfigPath     string   `json:"sysctl_config_path"`
}

type featureBBRApplyResult struct {
	Success    bool             `json:"success"`
	Changed    bool             `json:"changed"`
	Before     featureBBRStatus `json:"before"`
	After      featureBBRStatus `json:"after"`
	ConfigPath string           `json:"config_path"`
	Output     string           `json:"output,omitempty"`
}

type featureIPGeoInfo struct {
	IP          string `json:"ip"`
	CountryCode string `json:"country_code"`
	Country     string `json:"country"`
	ASN         string `json:"asn"`
	Org         string `json:"org"`
	ISP         string `json:"isp"`
}

type featureRiskItem struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Category      string `json:"category"`
	MaxPoints     int    `json:"max_points"`
	Score         int    `json:"score"`
	Triggered     bool   `json:"triggered"`
	Indeterminate bool   `json:"indeterminate,omitempty"`
	Detail        string `json:"detail"`
	Remediation   string `json:"remediation,omitempty"`
	AutoFixAction string `json:"auto_fix_action,omitempty"`
}

type featureRiskReport struct {
	TotalScore    int               `json:"total_score"`
	MaxPossible   int               `json:"max_possible"`
	Level         string            `json:"level"`
	LevelLabel    string            `json:"level_label"`
	PublicIP      string            `json:"public_ip,omitempty"`
	Geo           *featureIPGeoInfo `json:"geo,omitempty"`
	BBREnabled    bool              `json:"bbr_enabled"`
	Items         []featureRiskItem `json:"items"`
	EvaluatedAt   time.Time         `json:"evaluated_at"`
	ThresholdNote string            `json:"threshold_note"`
	Attribution   string            `json:"attribution,omitempty"`
}

type featureSNIProbeResult struct {
	Domain      string    `json:"domain"`
	Reachable   bool      `json:"reachable"`
	TLS13       bool      `json:"tls13"`
	ALPN        string    `json:"alpn"`
	H2Supported bool      `json:"h2_supported"`
	RTTMs       int64     `json:"rtt_ms"`
	Issuer      string    `json:"issuer,omitempty"`
	NotAfter    time.Time `json:"not_after,omitempty"`
	Suitable    bool      `json:"suitable"`
	Message     string    `json:"message"`
}

type featureDisclaimerResp struct {
	Disclaimer       string `json:"disclaimer"`
	SpeedtestWarning string `json:"speedtest_warning"`
}

type featureSpeedtestResult struct {
	Tool       string `json:"tool"`
	Success    bool   `json:"success"`
	Output     string `json:"output"`
	Warning    string `json:"warning,omitempty"`
	Note       string `json:"note"`
	Disclaimer string `json:"disclaimer,omitempty"`
	CheckedAt  string `json:"checked_at"`
}

type featureCloudflareSpeedResult struct {
	Success         bool    `json:"success"`
	SingleDownMbps  float64 `json:"single_down_mbps"`
	MultiDownMbps   float64 `json:"multi_down_mbps"`
	SingleUpMbps    float64 `json:"single_up_mbps"`
	TotalTransferMB float64 `json:"total_transfer_mb"`
	LatencyMs       int64   `json:"latency_ms"`
	Warning         string  `json:"warning"`
	Disclaimer      string  `json:"disclaimer"`
	Error           string  `json:"error,omitempty"`
	CheckedAt       string  `json:"checked_at"`
}

type featureCarrierRouteResult struct {
	Carrier       string   `json:"carrier"`
	City          string   `json:"city,omitempty"`
	ReferenceIP   string   `json:"reference_ip"`
	Success       bool     `json:"success"`
	BackboneClass string   `json:"backbone_class"`
	HopCount      int      `json:"hop_count"`
	AvgRTTMs      float64  `json:"avg_rtt_ms,omitempty"`
	DetectedASNs  []string `json:"detected_asns,omitempty"`
	KeyHops       []string `json:"key_hops,omitempty"`
	Error         string   `json:"error,omitempty"`
	RawSummary    string   `json:"raw_summary,omitempty"`
}

type featureNextTraceReport struct {
	Success      bool                        `json:"success"`
	Verdict      string                      `json:"verdict,omitempty"`
	VerdictLabel string                      `json:"verdict_label,omitempty"`
	Tool         string                      `json:"tool"`
	Routes       []featureCarrierRouteResult `json:"routes"`
	Warning      string                      `json:"warning"`
	Disclaimer   string                      `json:"disclaimer"`
	Error        string                      `json:"error,omitempty"`
	ErrorCode    string                      `json:"error_code,omitempty"`
	CheckedAt    string                      `json:"checked_at"`
}

type featureUnlockResult struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Region    string `json:"region,omitempty"`
	HTTPCode  int    `json:"http_code,omitempty"`
	LatencyMs int64  `json:"latency_ms"`
	Note      string `json:"note"`
	ErrorCode string `json:"error_code,omitempty"`
}

type featureProviderStatus struct {
	Provider string `json:"provider"`
	OK       bool   `json:"ok"`
	Detail   string `json:"detail"`
}

type featureBGPInfo struct {
	Prefix    string   `json:"prefix,omitempty"`
	OriginASN []string `json:"origin_asns,omitempty"`
	Visible   bool     `json:"visible"`
	Source    string   `json:"source"`
}

type featureIPQualityReport struct {
	IP                string                  `json:"ip"`
	RegisteredCountry string                  `json:"registered_country,omitempty"`
	UsageCountry      string                  `json:"usage_country,omitempty"`
	UsageCity         string                  `json:"usage_city,omitempty"`
	RIR               string                  `json:"rir,omitempty"`
	IPOriginType      string                  `json:"ip_origin_type"`
	ASN               string                  `json:"asn,omitempty"`
	Organization      string                  `json:"organization,omitempty"`
	CompanyType       string                  `json:"company_type,omitempty"`
	ASNType           string                  `json:"asn_type,omitempty"`
	ISPClassification string                  `json:"isp_classification"`
	IsDatacenter      bool                    `json:"is_datacenter"`
	RiskScore         int                     `json:"risk_score"`
	RiskLevel         string                  `json:"risk_level"`
	BGP               featureBGPInfo          `json:"bgp"`
	Providers         []featureProviderStatus `json:"providers"`
	Cached            bool                    `json:"cached"`
	Disclaimer        string                  `json:"disclaimer"`
	CheckedAt         string                  `json:"checked_at"`
}

type featureExternalProbeNode struct {
	Country   string  `json:"country"`
	City      string  `json:"city,omitempty"`
	Network   string  `json:"network,omitempty"`
	Reachable bool    `json:"reachable"`
	AvgRTTMs  float64 `json:"avg_rtt_ms"`
	LossPct   float64 `json:"loss_pct"`
	RawOutput string  `json:"raw_output,omitempty"`
}

type featureExternalProbeReport struct {
	Target         string                     `json:"target"`
	Type           string                     `json:"type"`
	Port           int                        `json:"port,omitempty"`
	Provider       string                     `json:"provider"`
	FallbackUsed   bool                       `json:"fallback_used"`
	TotalNodes     int                        `json:"total_nodes"`
	ReachableNodes int                        `json:"reachable_nodes"`
	AvgRTTMs       float64                    `json:"avg_rtt_ms"`
	FastestNode    string                     `json:"fastest_node,omitempty"`
	Verdict        string                     `json:"verdict,omitempty"`
	VerdictLabel   string                     `json:"verdict_label,omitempty"`
	Nodes          []featureExternalProbeNode `json:"nodes"`
	Warning        string                     `json:"warning,omitempty"`
	Disclaimer     string                     `json:"disclaimer"`
	Error          string                     `json:"error,omitempty"`
	ErrorCode      string                     `json:"error_code,omitempty"`
	CheckedAt      string                     `json:"checked_at"`
}

func (a *App) featureRouter() api.FeatureRouter {
	if a != nil && a.Features != nil {
		return a.Features
	}
	if a != nil {
		return api.NewRPCFeatureBridge(nil, a.Cfg)
	}
	return api.NewRPCFeatureBridge(nil, nil)
}

func (a *App) callFeatureRaw(ctx context.Context, method, rel string, query map[string]string, body any) (int, json.RawMessage, error) {
	q := url.Values{}
	for k, v := range query {
		if v != "" {
			q.Set(k, v)
		}
	}
	rawURL := "http://umbramux-features/" + strings.TrimPrefix(rel, "/")
	if enc := q.Encode(); enc != "" {
		rawURL += "?" + enc
	}
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, bodyReader)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rw := newFeatureMemResponseWriter()
	if !a.featureRouter().HandleFeature(rw, req, strings.TrimPrefix(rel, "/")) {
		return http.StatusNotFound, nil, fmt.Errorf("unknown feature route: %s %s", method, rel)
	}
	status := rw.status
	if status == 0 {
		status = http.StatusOK
	}
	raw := bytes.TrimSpace(rw.buf.Bytes())
	if status >= 400 {
		var errObj struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &errObj)
		if errObj.Error != "" {
			return status, raw, errors.New(errObj.Error)
		}
		return status, raw, fmt.Errorf("umbramux-features returned HTTP %d", status)
	}
	return status, raw, nil
}

func (a *App) callFeature(ctx context.Context, method, rel string, query map[string]string, body any, dst any) (int, error) {
	status, raw, err := a.callFeatureRaw(ctx, method, rel, query, body)
	if dst != nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, dst)
	}
	return status, err
}

func (a *App) printFeatureJSON(ctx context.Context, method, rel string, query map[string]string, body any) (int, error) {
	status, raw, err := a.callFeatureRaw(ctx, method, rel, query, body)
	if len(raw) > 0 {
		var v any
		if uErr := json.Unmarshal(raw, &v); uErr == nil {
			printJSON(v)
		} else {
			fmt.Println(string(raw))
		}
	} else if err != nil {
		printJSON(map[string]any{"error": err.Error(), "status": status})
	}
	return status, err
}

func execFeaturesSubcmd(dataDir string, subArgs []string) error {
	loader := contract.NewLoader(dataDir)
	binPath, err := loader.ResolveBinary(contract.CompUmbramuxFeatures, contract.BinFeatures)
	if err != nil {
		return fmt.Errorf("optional component umbramux-features is not installed: %w", err)
	}
	var args []string
	if strings.TrimSpace(dataDir) != "" {
		args = append(args, "--data-dir", dataDir)
	}
	args = append(args, subArgs...)
	cmd := exec.Command(binPath, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
