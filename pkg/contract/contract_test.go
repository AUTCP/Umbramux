package contract

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVersionAndDatePolicy(t *testing.T) {
	if Master != "0.9.7" {
		t.Fatalf("expected Master=0.9.7, got %q", Master)
	}
	if !IsValidSemVer(Master) {
		t.Fatalf("Master %q must be pure 3-part SemVer", Master)
	}
	if !IsValidBuildDate(BuildDate) || BuildDate != "20270101" {
		t.Fatalf("BuildDate %q must be 8-digit YYYYMMDD", BuildDate)
	}
	if DisplayVersion() != "v0.9.7 (20270101)" {
		t.Fatalf("unexpected DisplayVersion: %q", DisplayVersion())
	}

	for _, bad := range []string{"0.4.0-20261222", "v0.4.0", "0.4", "0.4.0.1", "0.4.a", ""} {
		if IsValidSemVer(bad) {
			t.Errorf("IsValidSemVer should reject %q", bad)
		}
	}
	for _, bad := range []string{"2026-12-22", "2026/12/22", "2026122", "202612220", "abcdefgh", ""} {
		if IsValidBuildDate(bad) {
			t.Errorf("IsValidBuildDate should reject %q", bad)
		}
	}

	comps := Components()
	if len(comps) != 3 {
		t.Fatalf("expected 3 component blocks, got %d", len(comps))
	}
	if comps[0].ID != CompUmbramuxUI || comps[0].RepoPath != "/" {
		t.Fatalf("expected root component Umbramux at /, got %+v", comps[0])
	}
	if comps[1].ID != CompUmbramuxCore || comps[1].RepoPath != "umbramux-core/" {
		t.Fatalf("expected core component umbramux-core at umbramux-core/, got %+v", comps[1])
	}
	if comps[2].ID != CompUmbramuxFeatures || comps[2].RepoPath != "umbramux-features/" {
		t.Fatalf("expected features component umbramux-features at umbramux-features/, got %+v", comps[2])
	}
}

func TestLayoutPaths(t *testing.T) {
	l := NewLayout("/opt/umbramux")
	if got := filepath.ToSlash(l.ManifestPath()); got != "/opt/umbramux/manifest.json" {
		t.Fatalf("unexpected ManifestPath: %s", got)
	}
	if got := filepath.ToSlash(l.ComponentManifestPath(CompUmbramuxCore)); got != "/opt/umbramux/components/umbramux-core/component.json" {
		t.Fatalf("unexpected ComponentManifestPath: %s", got)
	}
	if got := filepath.ToSlash(l.WebUIAssetsDir()); got != "/opt/umbramux/components/umbramux-ui/assets" {
		t.Fatalf("unexpected WebUIAssetsDir: %s", got)
	}
	if got := filepath.ToSlash(l.PortdSocketPath()); got != "/opt/umbramux/run/portd.sock" {
		t.Fatalf("unexpected PortdSocketPath: %s", got)
	}
	if got := filepath.ToSlash(l.CoreSocketPath()); got != "/opt/umbramux/run/core.sock" {
		t.Fatalf("unexpected CoreSocketPath: %s", got)
	}

	customRoot := filepath.Join(t.TempDir(), "custom-umb")
	t.Setenv("UMBRAMUX_DATA_DIR", customRoot)
	envLayout := NewLayout("")
	if filepath.Clean(envLayout.RootDir) != filepath.Clean(customRoot) {
		t.Fatalf("expected NewLayout(\"\") to honor UMBRAMUX_DATA_DIR=%s, got %s", customRoot, envLayout.RootDir)
	}
}

func TestVerifyAllDetectsCorruptedManifest(t *testing.T) {
	root := t.TempDir()
	loader := NewLoader(root)

	for _, item := range []struct {
		id   string
		kind string
		bin  string
	}{
		{CompUmbramuxUI, KindUIProduct, BinUI},
		{CompUmbramuxCore, KindCoreService, BinCore},
	} {
		src := filepath.Join(t.TempDir(), item.id)
		_ = os.MkdirAll(src, 0o755)
		_ = os.WriteFile(filepath.Join(src, item.bin), []byte("ok"), 0o755)
		if _, err := loader.InstallPackage(item.id, src, ComponentManifest{Kind: item.kind, Entrypoints: []string{item.bin}}); err != nil {
			t.Fatal(err)
		}
	}
	okRep := loader.VerifyAll()
	if !okRep.ManifestFound || !okRep.ManifestValid || !okRep.Healthy {
		t.Fatalf("expected valid manifest and healthy report: %+v", okRep)
	}

	badManifest := DefaultReleaseManifest("linux/amd64")
	badManifest.Version = "0.4.0-20261222"
	if err := WriteReleaseManifest(loader.Layout.ManifestPath(), badManifest); err != nil {
		t.Fatal(err)
	}
	badRep := loader.VerifyAll()
	if !badRep.ManifestFound || badRep.ManifestValid || badRep.Healthy || len(badRep.ManifestIssues) == 0 {
		t.Fatalf("expected VerifyAll to flag date-polluted manifest version: %+v", badRep)
	}

	if err := os.WriteFile(loader.Layout.ManifestPath(), []byte("{broken json"), 0o644); err != nil {
		t.Fatal(err)
	}
	corruptRep := loader.VerifyAll()
	if !corruptRep.ManifestFound || corruptRep.ManifestValid || corruptRep.Healthy || len(corruptRep.ManifestIssues) == 0 {
		t.Fatalf("expected VerifyAll to flag corrupted manifest.json: %+v", corruptRep)
	}
}

func TestInstallVerifyTamperAndUninstall(t *testing.T) {
	root := t.TempDir()
	loader := NewLoader(root)

	uiSrc := filepath.Join(t.TempDir(), "src-ui")
	if err := os.MkdirAll(filepath.Join(uiSrc, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uiSrc, BinUI), []byte("fake-cli-bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uiSrc, "assets", "index.html"), []byte("<html>Umbramux</html>"), 0o644); err != nil {
		t.Fatal(err)
	}

	uiManifest, err := loader.InstallPackage(CompUmbramuxUI, uiSrc, ComponentManifest{
		Kind:        KindUIProduct,
		Entrypoints: []string{BinUI, "assets/index.html"},
	})
	if err != nil {
		t.Fatalf("install Umbramux failed: %v", err)
	}
	if uiManifest.Version != Master || uiManifest.BuildDate != BuildDate || len(uiManifest.FileHashes) != 2 {
		t.Fatalf("unexpected installed Umbramux manifest: %+v", uiManifest)
	}

	coreSrc := filepath.Join(t.TempDir(), "src-core")
	if err := os.MkdirAll(coreSrc, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(coreSrc, BinCore), []byte("fake-core-bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(coreSrc, BinPortd), []byte("fake-portd-bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := loader.InstallPackage(CompUmbramuxCore, coreSrc, ComponentManifest{
		Kind:        KindCoreService,
		Entrypoints: []string{BinCore, BinPortd},
	}); err != nil {
		t.Fatalf("install umbramux-core failed: %v", err)
	}

	rep := loader.VerifyAll()
	if !rep.ManifestFound || !rep.Healthy {
		t.Fatalf("expected healthy report with Umbramux + umbramux-core installed: %+v", rep)
	}
	if !loader.IsInstalled(CompUmbramuxUI) || !loader.IsInstalled(CompUmbramuxCore) || loader.IsInstalled(CompUmbramuxFeatures) {
		t.Fatalf("unexpected IsInstalled states")
	}

	assetsDir, ok := loader.ResolveWebUIAssets()
	if !ok || filepath.Clean(assetsDir) != filepath.Clean(loader.Layout.WebUIAssetsDir()) {
		t.Fatalf("expected ResolveWebUIAssets=%s, got %s (ok=%v)", loader.Layout.WebUIAssetsDir(), assetsDir, ok)
	}

	err = loader.InvokeComponent(context.Background(), CompUmbramuxFeatures, BinFeatures, "rprx.score", nil, nil)
	if !errors.Is(err, ErrComponentNotInstalled) {
		t.Fatalf("expected ErrComponentNotInstalled, got %v", err)
	}

	idxPath := filepath.Join(loader.Layout.WebUIAssetsDir(), "index.html")
	if err := os.WriteFile(idxPath, []byte("<html>TAMPERED</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	tampered := loader.VerifyAll()
	if tampered.Healthy {
		t.Fatalf("expected Healthy=false after tampering asset file")
	}
	if tampered.Components[0].Status != "corrupted" {
		t.Fatalf("expected Umbramux status=corrupted, got %+v", tampered.Components[0])
	}

	featManifestPath := loader.Layout.ComponentManifestPath(CompUmbramuxFeatures)
	if err := WriteComponentManifest(featManifestPath, ComponentManifest{
		ID:              CompUmbramuxFeatures,
		Version:         Master,
		BuildDate:       BuildDate,
		ContractVersion: "99",
		Kind:            KindFeaturePack,
		Entrypoints:     []string{BinFeatures},
	}); err != nil {
		t.Fatal(err)
	}
	cmErr := loader.InvokeComponent(context.Background(), CompUmbramuxFeatures, BinFeatures, "doctor", nil, nil)
	if !errors.Is(cmErr, ErrContractMismatch) {
		t.Fatalf("expected ErrContractMismatch, got %v", cmErr)
	}
	if ch := loader.ComponentStatus(CompUmbramuxFeatures); ch.Status != "contract_mismatch" {
		t.Fatalf("expected contract_mismatch, got %+v", ch)
	}

	if err := loader.UninstallPackage(CompUmbramuxFeatures); err != nil {
		t.Fatalf("uninstall failed: %v", err)
	}
	if ch := loader.ComponentStatus(CompUmbramuxFeatures); ch.Status != "missing" {
		t.Fatalf("expected missing after uninstall, got %+v", ch)
	}
}

func TestIPCRoundtripTCPAndUnix(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-secret" {
			WriteRPCError(w, http.StatusUnauthorized, "missing token")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":  "ok",
			"version": Master,
		})
	})
	mux.HandleFunc("/rpc", func(w http.ResponseWriter, r *http.Request) {
		var req RPCRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			WriteRPCError(w, http.StatusBadRequest, err.Error())
			return
		}
		if req.Action == "mismatch" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(RPCResponse{
				OK:              true,
				ContractVersion: "999",
			})
			return
		}
		WriteRPCJSON(w, http.StatusOK, map[string]string{
			"echo_action": req.Action,
			"data_dir":    req.DataDir,
		})
	})

	ln, err := ListenIPC("tcp://127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenIPC tcp failed: %v", err)
	}
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		_ = srv.Close()
		_ = ln.Close()
	}()

	client := NewIPCClient("tcp://"+ln.Addr().String(), 3*time.Second, "test-secret")
	var health map[string]string
	if err := client.GetJSON(context.Background(), "/healthz", &health); err != nil {
		t.Fatalf("GetJSON /healthz failed: %v", err)
	}
	if health["version"] != Master {
		t.Fatalf("unexpected health version: %+v", health)
	}

	var rpcOut map[string]string
	if err := client.CallRPC(context.Background(), "/rpc", RPCRequest{Action: "portd.reload", DataDir: "/opt/umbramux"}, &rpcOut); err != nil {
		t.Fatalf("CallRPC failed: %v", err)
	}
	if rpcOut["echo_action"] != "portd.reload" {
		t.Fatalf("unexpected rpc output: %+v", rpcOut)
	}

	err = client.CallRPC(context.Background(), "/rpc", RPCRequest{Action: "mismatch"}, nil)
	if !errors.Is(err, ErrContractMismatch) {
		t.Fatalf("expected ErrContractMismatch from remote v999, got %v", err)
	}

	sockPath := filepath.Join(t.TempDir(), "portd.sock")
	uln, uErr := ListenIPC(sockPath)
	if uErr == nil {
		usrv := &http.Server{Handler: mux}
		go func() { _ = usrv.Serve(uln) }()
		defer func() {
			_ = usrv.Close()
			_ = uln.Close()
		}()
		uClient := NewIPCClient(sockPath, 3*time.Second, "test-secret")
		var uOut map[string]string
		if err := uClient.CallRPC(context.Background(), "/rpc", RPCRequest{Action: "unix.ping"}, &uOut); err != nil {
			t.Fatalf("Unix CallRPC failed: %v", err)
		}
		if uOut["echo_action"] != "unix.ping" {
			t.Fatalf("unexpected unix output: %+v", uOut)
		}
	}
}

func TestSubprocessRPCHelper(t *testing.T) {
	if os.Getenv("UMBRAMUX_CONTRACT_TEST_SUBPROC") != "1" {
		return
	}
	code := RunSubprocessHandler(os.Stdin, os.Stdout, func(req RPCRequest) (any, error) {
		if req.Action == "fail" {
			return nil, errors.New("intentional component error")
		}
		var in map[string]string
		_ = DecodeData(req.Payload, &in)
		return map[string]string{
			"action":   req.Action,
			"data_dir": req.DataDir,
			"target":   in["target"],
		}, nil
	})
	os.Exit(code)
}

func TestInvokeSubprocessRoundtrip(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("UMBRAMUX_CONTRACT_TEST_SUBPROC", "1")

	rawPayload, _ := EncodePayload(map[string]string{"target": "rprx"})
	var out map[string]string
	err = InvokeSubprocess(
		context.Background(),
		exe,
		[]string{"-test.run=^TestSubprocessRPCHelper$"},
		RPCRequest{Action: "features.score", DataDir: "/opt/umbramux", Payload: rawPayload},
		&out,
	)
	if err != nil {
		t.Fatalf("InvokeSubprocess failed: %v", err)
	}
	if out["action"] != "features.score" || out["target"] != "rprx" {
		t.Fatalf("unexpected subprocess response: %+v", out)
	}

	err = InvokeSubprocess(
		context.Background(),
		exe,
		[]string{"-test.run=^TestSubprocessRPCHelper$"},
		RPCRequest{Action: "fail"},
		nil,
	)
	if err == nil || !strings.Contains(err.Error(), "intentional component error") {
		t.Fatalf("expected intentional component error, got %v", err)
	}
}

func TestStep8FullAssetHashManifestDriftAndActiveSocketGuard(t *testing.T) {
	root := t.TempDir()
	loader := NewLoader(root)

	uiSrc := filepath.Join(t.TempDir(), "src-ui")
	_ = os.MkdirAll(filepath.Join(uiSrc, "assets"), 0o755)
	_ = os.WriteFile(filepath.Join(uiSrc, BinUI), []byte("cli-bin"), 0o755)
	_ = os.WriteFile(filepath.Join(uiSrc, "assets", "index.html"), []byte("<html>ok</html>"), 0o644)
	_ = os.WriteFile(filepath.Join(uiSrc, "assets", "app.js"), []byte("console.log('ok');"), 0o644)
	cm, err := loader.InstallPackage(CompUmbramuxUI, uiSrc, ComponentManifest{
		Kind:        KindUIProduct,
		Entrypoints: []string{BinUI, "assets/index.html"},
	})
	if err != nil {
		t.Fatalf("InstallPackage Umbramux: %v", err)
	}
	if cm.FileHashes["assets/app.js"] == "" {
		t.Fatalf("expected non-entrypoint asset assets/app.js to be hashed in FileHashes: %+v", cm.FileHashes)
	}

	_ = os.WriteFile(filepath.Join(loader.Layout.WebUIAssetsDir(), "app.js"), []byte("alert('xss')"), 0o644)
	if st := loader.ComponentStatus(CompUmbramuxUI); st.Status != "corrupted" {
		t.Fatalf("expected tampering non-entrypoint assets/app.js to mark Umbramux corrupted, got %+v", st)
	}

	_ = os.WriteFile(filepath.Join(loader.Layout.WebUIAssetsDir(), "app.js"), []byte("console.log('ok');"), 0o644)
	coreSrc := filepath.Join(t.TempDir(), "src-core")
	_ = os.MkdirAll(coreSrc, 0o755)
	_ = os.WriteFile(filepath.Join(coreSrc, BinCore), []byte("core-bin"), 0o755)
	if _, err := loader.InstallPackage(CompUmbramuxCore, coreSrc, ComponentManifest{
		Kind:        KindCoreService,
		Entrypoints: []string{BinCore},
	}); err != nil {
		t.Fatalf("InstallPackage umbramux-core: %v", err)
	}
	if rep := loader.VerifyAll(); !rep.Healthy {
		t.Fatalf("expected Healthy=true after restoring app.js, got %+v", rep)
	}

	rm, err := ReadReleaseManifest(loader.Layout.ManifestPath())
	if err != nil {
		t.Fatal(err)
	}
	for i := range rm.Components {
		if rm.Components[i].ID == CompUmbramuxCore {
			rm.Components[i].SHA256 = "0000000000000000000000000000000000000000000000000000000000000000"
		}
	}
	_ = WriteReleaseManifest(loader.Layout.ManifestPath(), rm)
	driftRep := loader.VerifyAll()
	coreCorrupted := false
	for _, c := range driftRep.Components {
		if c.ID == CompUmbramuxCore && c.Status == "corrupted" {
			coreCorrupted = true
		}
	}
	if driftRep.Healthy || !coreCorrupted {
		t.Fatalf("expected VerifyAll to detect manifest.json vs component.json SHA256 drift (umbramux-core corrupted): %+v", driftRep)
	}

	featDir := loader.Layout.ComponentDir(CompUmbramuxFeatures)
	_ = os.MkdirAll(featDir, 0o755)
	_ = os.WriteFile(filepath.Join(featDir, PlatformBinName(BinFeatures)), []byte("stub"), 0o755)
	_ = os.WriteFile(loader.Layout.ComponentManifestPath(CompUmbramuxFeatures), []byte("{corrupt"), 0o644)
	invErr := loader.InvokeComponent(context.Background(), CompUmbramuxFeatures, BinFeatures, "doctor", nil, nil)
	if invErr == nil || !strings.Contains(invErr.Error(), "corrupted") {
		t.Fatalf("expected InvokeComponent to fail on corrupted component.json, got %v", invErr)
	}

	sockPath := filepath.Join(t.TempDir(), "active.sock")
	ln1, err := ListenIPC(sockPath)
	if err == nil {
		defer ln1.Close()
		srv := &http.Server{Handler: http.NewServeMux()}
		go func() { _ = srv.Serve(ln1) }()
		defer srv.Close()
		if ln2, err2 := ListenIPC(sockPath); err2 == nil {
			_ = ln2.Close()
			t.Fatalf("expected second ListenIPC on active socket %s to fail instead of hijacking", sockPath)
		}
	}
}
