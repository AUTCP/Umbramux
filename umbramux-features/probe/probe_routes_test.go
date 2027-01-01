package probe

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestIPQualityFaultIsolationBroadcastAndCache(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch {
		case strings.HasPrefix(r.URL.Path, "/rdap/"):

			_, _ = io.WriteString(w, `{"country":"AE","port43":"whois.ripe.net"}`)
		case strings.HasPrefix(r.URL.Path, "/ripe"):
			_, _ = io.WriteString(w, `{"status":"ok","data":{"asns":["20473"],"prefix":"198.51.100.0/24"}}`)
		case strings.HasPrefix(r.URL.Path, "/ipapi"):

			w.WriteHeader(http.StatusTooManyRequests)
		case strings.HasPrefix(r.URL.Path, "/ipwho/"):
			_, _ = io.WriteString(w, `{"success":true,"country_code":"JP","city":"Tokyo","connection":{"asn":20473,"org":"The Constant Company, LLC","isp":"Vultr"}}`)
		case strings.HasPrefix(r.URL.Path, "/ipinfo/"):
			_, _ = io.WriteString(w, `{"country":"JP","city":"Tokyo","org":"AS20473 The Constant Company, LLC"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ep := ipQualityEndpoints{
		RDAPBase:     srv.URL + "/rdap/",
		RIPEStatBase: srv.URL + "/ripe?resource=",
		IPAPIIsBase:  srv.URL + "/ipapi?q=",
		IPWhoIsBase:  srv.URL + "/ipwho/",
		IPInfoBase:   srv.URL + "/ipinfo/",
	}
	cacheDir := t.TempDir()
	ctx := context.Background()

	rep := evaluateIPQualityWithEndpoints(ctx, "198.51.100.153", cacheDir, nil, false, "zh-TW", ep)
	if rep.RegisteredCountry != "AE" || rep.UsageCountry != "JP" || rep.IPOriginType != "broadcast" {
		t.Fatalf("expected broadcast IP (AE -> JP), got reg=%s usage=%s type=%s", rep.RegisteredCountry, rep.UsageCountry, rep.IPOriginType)
	}
	if rep.RIR != "RIPE" || !rep.BGP.Visible || rep.BGP.Prefix != "198.51.100.0/24" {
		t.Fatalf("unexpected RIR/BGP result: rir=%s bgp=%+v", rep.RIR, rep.BGP)
	}
	if rep.ISPClassification != "hosting" || !rep.IsDatacenter {
		t.Fatalf("expected heuristic hosting fallback when ipapi.is 429s, got class=%s dc=%v", rep.ISPClassification, rep.IsDatacenter)
	}
	if !strings.Contains(rep.Disclaimer, "auxiliary reference helper") {
		t.Fatalf("expected mandatory auxiliary disclaimer, got: %s", rep.Disclaimer)
	}

	foundFailedIPAPI := false
	for _, p := range rep.Providers {
		if p.Provider == "ipapi.is" && !p.OK {
			foundFailedIPAPI = true
		}
	}
	if !foundFailedIPAPI {
		t.Fatalf("expected ipapi.is 429 status recorded in Providers: %+v", rep.Providers)
	}

	hitsBefore := hits.Load()
	repCached := evaluateIPQualityWithEndpoints(ctx, "198.51.100.153", cacheDir, nil, false, "en", ep)
	hitsAfter := hits.Load()
	if !repCached.Cached || hitsAfter != hitsBefore {
		t.Fatalf("expected 24h cache hit with zero upstream calls, cached=%v hitsBefore=%d hitsAfter=%d", repCached.Cached, hitsBefore, hitsAfter)
	}
	if !strings.Contains(repCached.Disclaimer, "auxiliary reference helper") {
		t.Fatalf("expected dynamic English disclaimer on cached read, got: %s", repCached.Disclaimer)
	}
}

func TestExternalProbeFallbackNextTraceAndWallVerdicts(t *testing.T) {

	gpFail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer gpFail.Close()

	chOK := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/check-ping"):
			_, _ = io.WriteString(w, `{"ok":1,"request_id":"req-123","nodes":{"us1.node":["us","USA","Los Angeles"]}}`)
		case strings.HasPrefix(r.URL.Path, "/check-result/req-123"):
			_, _ = io.WriteString(w, `{"us1.node":[[["OK",0.025,"198.51.100.153"],["OK",0.035,"198.51.100.153"]]]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer chOK.Close()

	ep := externalProbeEndpoints{
		GlobalpingBase: gpFail.URL,
		CheckHostBase:  chOK.URL,
		PollInterval:   10 * time.Millisecond,
	}
	ctx := context.Background()

	if _, err := runExternalProbeWithEndpoints(ctx, ExternalProbeRequest{
		Target: "198.51.100.153", Type: "ping", IncludeChina: true, ConfirmedRisk: false,
	}, ep); err == nil {
		t.Fatalf("expected China external probe safety gate rejection")
	}

	extRep, err := runExternalProbeWithEndpoints(ctx, ExternalProbeRequest{
		Target: "198.51.100.153", Type: "ping",
	}, ep)
	if err != nil || !extRep.FallbackUsed || extRep.Provider != "check-host.net" || extRep.ReachableNodes != 1 {
		t.Fatalf("expected seamless Check-Host fallback, got rep=%+v err=%v", extRep, err)
	}

	if _, err := RunNextTraceChinaReturn(ctx, nil, "docker", false, "zh-TW"); err == nil {
		t.Fatalf("expected NextTrace to require confirm_risk=true")
	}
	cn2 := ClassifyReturnRoute("CT", "202.96.128.86", "1 10.0.0.1\n5 59.43.187.12 AS4809\n9 202.96.128.86")
	if !strings.Contains(cn2.BackboneClass, "CN2 GIA") {
		t.Fatalf("expected CN2 GIA classification, got: %s", cn2.BackboneClass)
	}
	cu9929 := ClassifyReturnRoute("CU", "210.22.97.1", "4 210.51.10.1 AS9929")
	if !strings.Contains(cu9929.BackboneClass, "9929") {
		t.Fatalf("expected CU 9929 classification, got: %s", cu9929.BackboneClass)
	}
	cmin2 := ClassifyReturnRoute("CM", "211.136.112.50", "4 223.120.2.1 AS58807")
	if !strings.Contains(cmin2.BackboneClass, "CMIN2") {
		t.Fatalf("expected CMIN2 classification, got: %s", cmin2.BackboneClass)
	}

	redRes := classifyRedditBody(UnlockResult{ID: "reddit"}, 403, "You've been blocked by network security. Please log in.")
	if redRes.Status != "login_required" {
		t.Fatalf("expected Reddit login_required, got %+v", redRes)
	}
	pvRes := classifyPrimeVideoBody(UnlockResult{ID: "primevideo"}, 200, `{"currentTerritory":"JP"}`)
	if pvRes.Status != "unlocked" || pvRes.Region != "JP" {
		t.Fatalf("expected PrimeVideo unlocked JP, got %+v", pvRes)
	}

	extGreen := ExternalProbeReport{TotalNodes: 5, ReachableNodes: 5}
	extRed := ExternalProbeReport{TotalNodes: 5, ReachableNodes: 0}
	if v := EvaluateWallVerdict("198.51.100.10", 443, LocalDirectCheck{ICMPReachable: true, TCPReachable: true}, extGreen, "en"); v.Verdict != "healthy" {
		t.Fatalf("expected healthy, got %+v", v)
	}
	if v := EvaluateWallVerdict("198.51.100.10", 443, LocalDirectCheck{ICMPReachable: true, TCPReachable: false}, extGreen, "en"); v.Verdict != "port_blocked" {
		t.Fatalf("expected port_blocked, got %+v", v)
	}
	if v := EvaluateWallVerdict("198.51.100.10", 443, LocalDirectCheck{ICMPReachable: false, TCPReachable: false}, extGreen, "en"); v.Verdict != "ip_blocked" {
		t.Fatalf("expected ip_blocked, got %+v", v)
	}
	if v := EvaluateWallVerdict("198.51.100.10", 443, LocalDirectCheck{ICMPReachable: false, TCPReachable: false}, extRed, "en"); v.Verdict != "host_down" {
		t.Fatalf("expected host_down, got %+v", v)
	}

	cfSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/__down" {
			_, _ = w.Write(make([]byte, 1024*64))
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer cfSrv.Close()
	cfRes := runCloudflareSpeedtestWithBase(ctx, "en", cfSrv.URL)
	if !cfRes.Success || !strings.Contains(cfRes.Warning, "bandwidth ceilings") {
		t.Fatalf("unexpected Cloudflare speedtest result: %+v", cfRes)
	}

	bridgeSrv := httptest.NewServer(LocalProbeBridgeHandler("", "en"))
	defer bridgeSrv.Close()
	bResp, err := http.Get(bridgeSrv.URL + "/healthz")
	if err != nil || bResp.StatusCode != http.StatusOK {
		t.Fatalf("local-probe bridge /healthz failed: %v", err)
	}
	var bBody map[string]any
	_ = json.NewDecoder(bResp.Body).Decode(&bBody)
	bResp.Body.Close()
	if bBody["module"] != "umbramux-local-probe" {
		t.Fatalf("unexpected local-probe bridge payload: %+v", bBody)
	}
}

func TestIPAPIIsFlexibleJSONAndRDAPFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/rdap-primary/"):
			w.WriteHeader(http.StatusGatewayTimeout)
		case strings.HasPrefix(r.URL.Path, "/rdap-arin/"):
			_, _ = io.WriteString(w, `{"country":"US","port43":"whois.arin.net"}`)
		case strings.HasPrefix(r.URL.Path, "/ripe"):
			_, _ = io.WriteString(w, `{"status":"ok","data":{"asns":["20473"],"prefix":"203.0.113.0/24"}}`)
		case strings.HasPrefix(r.URL.Path, "/ipapi"):

			_, _ = io.WriteString(w, `{"is_datacenter":true,"is_proxy":false,"is_vpn":false,"is_tor":false,"is_abuser":false,"company":"The Constant Company, LLC","asn":"AS20473","location":{"country_code":"JP","city":"Tokyo"}}`)
		case strings.HasPrefix(r.URL.Path, "/ipwho/"):
			_, _ = io.WriteString(w, `{"success":true,"country_code":"JP","city":"Tokyo","connection":{"asn":20473,"org":"The Constant Company, LLC","isp":"Vultr"}}`)
		case strings.HasPrefix(r.URL.Path, "/ipinfo/"):
			_, _ = io.WriteString(w, `{"country":"JP","city":"Tokyo","org":"AS20473 The Constant Company, LLC"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ep := ipQualityEndpoints{
		RDAPBase:         srv.URL + "/rdap-primary/",
		RDAPFallbackBase: srv.URL + "/rdap-arin/",
		RIPEStatBase:     srv.URL + "/ripe?resource=",
		IPAPIIsBase:      srv.URL + "/ipapi?q=",
		IPWhoIsBase:      srv.URL + "/ipwho/",
		IPInfoBase:       srv.URL + "/ipinfo/",
	}
	rep := evaluateIPQualityWithEndpoints(context.Background(), "203.0.113.201", t.TempDir(), nil, true, "zh-TW", ep)
	if rep.RegisteredCountry != "US" || rep.RIR != "ARIN" || rep.IPOriginType != "broadcast" {
		t.Fatalf("expected ARIN RDAP fallback broadcast US->JP, got reg=%s rir=%s usage=%s type=%s", rep.RegisteredCountry, rep.RIR, rep.UsageCountry, rep.IPOriginType)
	}
	if rep.ASN != "AS20473" || rep.Organization != "The Constant Company, LLC" || !rep.IsDatacenter || rep.ISPClassification != "hosting" {
		t.Fatalf("expected ipapi.is string-company parsing to succeed cleanly, got %+v", rep)
	}
	foundIPAPIOK := false
	foundRDAPFallback := false
	for _, p := range rep.Providers {
		if p.Provider == "ipapi.is" && p.OK {
			foundIPAPIOK = true
		}
		if p.Provider == "rdap.org" && p.OK && strings.Contains(p.Detail, "arin fallback") {
			foundRDAPFallback = true
		}
	}
	if !foundIPAPIOK || !foundRDAPFallback {
		t.Fatalf("expected both ipapi.is OK and rdap.org arin fallback OK, got providers=%+v", rep.Providers)
	}
}

func TestStep8ExternalProbeUnreachableIPValidationAndSSRFGuard(t *testing.T) {
	ctx := context.Background()

	gpUnreach := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, `{"id":"m-unreach"}`)
			return
		}
		_, _ = io.WriteString(w, `{
			"status":"finished",
			"results":[{
				"probe":{"country":"US","city":"New York","network":"ISP"},
				"result":{
					"status":"finished",
					"resolvedAddress":"203.0.113.55",
					"rawOutput":"Start: mtr 203.0.113.55\n1. 192.0.2.1 1.2ms\n2. ???",
					"hops":[
						{"resolvedAddress":"192.0.2.1","timings":[{"rtt":1.2}],"stats":{"avg":1.2,"loss":0}},
						{"resolvedAddress":"","timings":[],"stats":{"avg":0,"loss":100}}
					]
				}
			}]
		}`)
	}))
	defer gpUnreach.Close()

	mtrRep, err := runExternalProbeWithEndpoints(ctx, ExternalProbeRequest{
		Target: "203.0.113.55", Type: "mtr",
	}, externalProbeEndpoints{GlobalpingBase: gpUnreach.URL, PollInterval: 5 * time.Millisecond})
	if err != nil {
		t.Fatalf("runExternalProbeWithEndpoints mtr: %v", err)
	}
	if mtrRep.ReachableNodes != 0 || len(mtrRep.Nodes) != 1 || mtrRep.Nodes[0].Reachable {
		t.Fatalf("expected unreachable MTR target to report Reachable=false, got %+v", mtrRep)
	}

	var called atomic.Bool
	trapSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	defer trapSrv.Close()
	badIPRep := evaluateIPQualityWithEndpoints(ctx, "1.1.1.1/../../secret?x=1", t.TempDir(), nil, true, "en", ipQualityEndpoints{
		RDAPBase: trapSrv.URL + "/", RIPEStatBase: trapSrv.URL + "/", IPAPIIsBase: trapSrv.URL + "/",
		IPWhoIsBase: trapSrv.URL + "/", IPInfoBase: trapSrv.URL + "/",
	})
	if called.Load() {
		t.Fatalf("EvaluateIPQuality must NOT call upstream APIs for malformed IP input")
	}
	if len(badIPRep.Providers) == 0 || badIPRep.Providers[0].Provider != "input-validation" || badIPRep.Providers[0].OK {
		t.Fatalf("expected input-validation error provider, got %+v", badIPRep.Providers)
	}

	ipfRes := RunIperf3Client(ctx, nil, "docker", "-c", 5201, 5, false)
	if ipfRes.Success || !strings.Contains(ipfRes.Output, "no flags") {
		t.Fatalf("expected RunIperf3Client to reject flag-like host '-c', got %+v", ipfRes)
	}

	bridge := LocalProbeBridgeHandlerWithToken("", "en", "secret-bridge-tok")

	wUnauth := httptest.NewRecorder()
	bridge.ServeHTTP(wUnauth, httptest.NewRequest(http.MethodPost, "/wall-check", strings.NewReader(`{"target":"1.1.1.1","port":443}`)))
	if wUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without bridge token, got %d", wUnauth.Code)
	}

	reqSSRF := httptest.NewRequest(http.MethodPost, "/wall-check", strings.NewReader(`{"target":"127.0.0.1","port":22}`))
	reqSSRF.Header.Set("Authorization", "Bearer secret-bridge-tok")
	wSSRF := httptest.NewRecorder()
	bridge.ServeHTTP(wSSRF, reqSSRF)
	if wSSRF.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 SSRF block for loopback target, got %d: %s", wSSRF.Code, wSSRF.Body.String())
	}
}

type mockProbeRunner struct {
	fn func(name string, args ...string) (string, error)
}

func (m *mockProbeRunner) Run(_ context.Context, _ string, name string, args ...string) (string, error) {
	return m.fn(name, args...)
}

func (m *mockProbeRunner) Stream(_ context.Context, _ string, _, _ io.Writer, _ string, _ ...string) error {
	return nil
}

func TestNextTraceHonestFailureCNPingUnicastAndGlobalSummary(t *testing.T) {
	ctx := context.Background()

	deniedRunner := &mockProbeRunner{
		fn: func(name string, args ...string) (string, error) {
			return "Unable to find image 'alpine:3.20' locally\ndocker: Error response from daemon: error from registry: denied", io.EOF
		},
	}
	failRep, err := RunNextTraceChinaReturn(ctx, deniedRunner, "docker", true, "zh-TW")
	if err != nil {
		t.Fatalf("expected structured report without fatal err, got %v", err)
	}
	if failRep.Success || failRep.Verdict != "failed" {
		t.Fatalf("expected NextTrace Docker denied to report success=false & verdict=failed, got %+v", failRep)
	}
	for _, rt := range failRep.Routes {
		if rt.Success || rt.HopCount != 0 {
			t.Fatalf("expected failed route with 0 hops, got %+v", rt)
		}
	}

	okTraceRunner := &mockProbeRunner{
		fn: func(name string, args ...string) (string, error) {
			ip := args[len(args)-1]
			switch ip {
			case "202.96.128.86":
				return "traceroute to 202.96.128.86 (202.96.128.86), 20 hops max\n 1 198.51.100.1 0.8 ms\n 2 59.43.187.12 38.4 ms\n 3 202.96.128.86 44.2 ms\n", nil
			case "210.22.97.1":
				return "traceroute to 210.22.97.1 (210.22.97.1), 20 hops max\n 1 198.51.100.1 0.9 ms\n 2 219.158.12.1 48.1 ms\n 3 210.22.97.1 52.6 ms\n", nil
			default:
				return "traceroute to 211.136.112.50 (211.136.112.50), 20 hops max\n 1 198.51.100.1 0.7 ms\n 2 223.120.2.1 AS58807 41.0 ms\n 3 211.136.112.50 47.3 ms\n", nil
			}
		},
	}
	okRep, err := RunNextTraceChinaReturn(ctx, okTraceRunner, "docker", true, "zh-TW")
	if err != nil || !okRep.Success || okRep.Verdict != "good" {
		t.Fatalf("expected successful premium trace verdict=good, got rep=%+v err=%v", okRep, err)
	}
	if okRep.Routes[0].AvgRTTMs != 44.2 || !strings.Contains(okRep.Routes[0].BackboneClass, "CN2") {
		t.Fatalf("unexpected CT route classification/RTT: %+v", okRep.Routes[0])
	}

	pingRunner := &mockProbeRunner{
		fn: func(name string, args ...string) (string, error) {
			return "3 packets transmitted, 3 received, 0% packet loss\nrtt min/avg/max/mdev = 41.0/45.5/50.0/3.2 ms\n", nil
		},
	}
	cnRes, err := RunRiskyChinaPing(ctx, pingRunner, true)
	if err != nil || cnRes.Status != "reachable" || cnRes.LatencyMs != 46 || len(cnRes.Targets) != 3 {
		t.Fatalf("unexpected CN unicast ping result: res=%+v err=%v", cnRes, err)
	}
	for _, tgt := range cnRes.Targets {
		if tgt.IP == "223.5.5.5" || tgt.IP == "114.114.114.114" || !tgt.Reachable || tgt.AvgRTTMs != 45.5 {
			t.Fatalf("expected non-Anycast unicast target with 45.5ms RTT, got %+v", tgt)
		}
	}

	rep := ExternalProbeReport{
		Target:   "198.51.100.125",
		Type:     "ping",
		Provider: "globalping.io",
		Nodes: []ExternalProbeNode{
			{Country: "DE", City: "Falkenstein", Reachable: true, AvgRTTMs: 266.8, LossPct: 0},
			{Country: "JP", City: "Tokyo", Reachable: true, AvgRTTMs: 4.95, LossPct: 0},
			{Country: "TW", City: "Taipei", Reachable: true, AvgRTTMs: 36.2, LossPct: 0},
		},
	}
	finalizeExternalProbeSummary(&rep, "zh-TW")
	if rep.Verdict != "good" || rep.Nodes[0].Country != "JP" || rep.MinRTTMs != 4.95 || rep.MaxRTTMs != 266.8 || !strings.Contains(rep.FastestNode, "JP Tokyo") {
		t.Fatalf("unexpected external probe summary: %+v", rep)
	}
}
