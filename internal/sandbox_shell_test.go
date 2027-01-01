package internal_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/webui"
)

func TestBlankLinuxSandboxAndZeroSSHDShell(t *testing.T) {
	st := newTestStack(t)

	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()

	doAuthJSON := func(method, path string, body any) (*http.Response, []byte) {
		var rdr *bytes.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = bytes.NewReader(raw)
		} else {
			rdr = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, ts.URL+path, rdr)
		req.Header.Set("Authorization", "Bearer "+st.cfg.APIToken)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		defer resp.Body.Close()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(resp.Body)
		return resp, buf.Bytes()
	}

	resp, body := doAuthJSON(http.MethodGet, "/api/v1/docker/sandboxes/catalog", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /docker/sandboxes/catalog returned %d: %s", resp.StatusCode, string(body))
	}
	var catalog []docker.SandboxDistroSpec
	if err := json.Unmarshal(body, &catalog); err != nil {
		t.Fatalf("decode sandbox catalog: %v", err)
	}
	if len(catalog) != 3 {
		t.Fatalf("expected 3 sandbox distros (debian/ubuntu/alpine), got %d", len(catalog))
	}
	seen := map[string]bool{}
	for _, d := range catalog {
		seen[d.ID] = true
		if len(d.QuickCommands) < 5 {
			t.Fatalf("sandbox distro %s missing quick commands: %+v", d.ID, d.QuickCommands)
		}
		if len(d.PackagePresets) < 4 {
			t.Fatalf("sandbox distro %s missing package presets: %+v", d.ID, d.PackagePresets)
		}
		defaultCount := 0
		for _, p := range d.PackagePresets {
			if p.DefaultChecked {
				defaultCount++
			}
		}
		if defaultCount < 2 {
			t.Fatalf("sandbox distro %s expected at least 2 default-checked component bundles: %+v", d.ID, d.PackagePresets)
		}
	}
	if !seen["debian"] || !seen["ubuntu"] || !seen["alpine"] {
		t.Fatalf("expected debian/ubuntu/alpine in catalog, got %+v", seen)
	}

	resp, _ = doAuthJSON(http.MethodPost, "/api/v1/docker/sandbox", map[string]any{
		"name":          "bad-box",
		"distro":        "debian",
		"init_packages": []string{"curl; rm -rf /"},
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on shell-injected init_packages, got %d", resp.StatusCode)
	}

	resp, body = doAuthJSON(http.MethodPost, "/api/v1/docker/sandbox", map[string]any{
		"name":             "my-script-box",
		"distro":           "ubuntu",
		"internal_port":    2053,
		"description":      "Script sandbox for custom panel",
		"init_packages":    []string{"curl", "ca-certificates"},
		"bootstrap_script": "echo sandbox-ready > /workspace/boot.log",
		"auto_start":       false,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /docker/sandbox returned %d: %s", resp.StatusCode, string(body))
	}
	var createRes struct {
		Instance model.Instance            `json:"instance"`
		Shell    docker.ContainerShellInfo `json:"shell"`
	}
	if err := json.Unmarshal(body, &createRes); err != nil {
		t.Fatalf("decode sandbox create response: %v", err)
	}
	inst := createRes.Instance
	if inst.ID != "my-script-box" || inst.ModuleID != docker.SandboxModuleID || inst.BlueprintID != "sandbox:ubuntu" {
		t.Fatalf("unexpected sandbox instance metadata: %+v", inst)
	}
	if inst.Category != model.CategoryCustom || inst.UISchema != model.UISchemaDockerRaw {
		t.Fatalf("sandbox must remain in Tab 05 custom/docker_raw tier, got cat=%s ui=%s", inst.Category, inst.UISchema)
	}
	if len(inst.Ports) != 0 {
		t.Fatalf("blank sandbox must expose zero public host ports by default, got %+v", inst.Ports)
	}
	if inst.InternalPort != 2053 || inst.LoopbackPort <= 0 {
		t.Fatalf("expected internal_port=2053 & allocated loopback port, got %d / %d", inst.InternalPort, inst.LoopbackPort)
	}
	if createRes.Shell.CLICommand != "umbramux app shell my-script-box" || createRes.Shell.Container != "umbramux-my-script-box" || !createRes.Shell.IsSandbox || createRes.Shell.DefaultWorkDir != "/workspace" {
		t.Fatalf("unexpected shell info returned on sandbox creation: %+v", createRes.Shell)
	}

	instDir := st.orch.InstanceDir("my-script-box")
	epBytes, err := os.ReadFile(filepath.Join(instDir, "data", "entrypoint.sh"))
	if err != nil || !strings.Contains(string(epBytes), "trap 'exit 0' TERM INT") {
		t.Fatalf("expected SIGTERM-trapping entrypoint.sh on disk: err=%v content=%s", err, string(epBytes))
	}
	initBytes, err := os.ReadFile(filepath.Join(instDir, "data", "init.sh"))
	if err != nil || !strings.Contains(string(initBytes), "apt-get install -y --no-install-recommends curl ca-certificates") || !strings.Contains(string(initBytes), "echo sandbox-ready > /workspace/boot.log") {
		t.Fatalf("unexpected init.sh contents: err=%v content=%s", err, string(initBytes))
	}
	if _, err := os.Stat(filepath.Join(instDir, "root")); err != nil {
		t.Fatalf("expected persistent root directory on disk: %v", err)
	}
	compBytes, err := os.ReadFile(filepath.Join(instDir, "docker-compose.yml"))
	if err != nil {
		t.Fatalf("read sandbox docker-compose.yml: %v", err)
	}
	compStr := string(compBytes)
	if !strings.Contains(compStr, ":/workspace") || !strings.Contains(compStr, ":/root") || !strings.Contains(compStr, "umbramux-net") {
		t.Fatalf("sandbox docker-compose.yml missing mounts or umbramux-net:\n%s", compStr)
	}
	if strings.Contains(compStr, "$!") {
		t.Fatalf("sandbox docker-compose.yml must not contain raw '$!' shell vars (Compose interpolation hazard):\n%s", compStr)
	}

	resp, body = doAuthJSON(http.MethodGet, "/api/v1/docker/targets", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "umbramux-my-script-box:2053") {
		t.Fatalf("expected sandbox in /docker/targets for 443 binding, got %d: %s", resp.StatusCode, string(body))
	}

	alpineInst, err := st.orch.CreateLinuxSandbox(docker.SandboxRequest{
		Name:         "tiny-alpine",
		Distro:       "alpine",
		InitPackages: []string{"curl"},
	})
	if err != nil {
		t.Fatalf("CreateLinuxSandbox(alpine) failed: %v", err)
	}
	alpInit, err := os.ReadFile(filepath.Join(st.orch.InstanceDir(alpineInst.ID), "data", "init.sh"))
	if err != nil || !strings.Contains(string(alpInit), "apk add --no-cache curl") {
		t.Fatalf("expected apk command in alpine init.sh, got err=%v content=%s", err, string(alpInit))
	}

	resp, body = doAuthJSON(http.MethodGet, "/api/v1/docker/shell-info?container=tiny-alpine", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /docker/shell-info returned %d: %s", resp.StatusCode, string(body))
	}
	var alpShell docker.ContainerShellInfo
	if err := json.Unmarshal(body, &alpShell); err != nil {
		t.Fatalf("decode alpine shell info: %v", err)
	}
	if alpShell.Container != "umbramux-tiny-alpine" || alpShell.DefaultShell != "sh" || alpShell.Distro != "alpine" || alpShell.OSName == "" || alpShell.Image != "alpine:3.21" || alpShell.CLICommand != "umbramux app shell tiny-alpine" {
		t.Fatalf("unexpected alpine shell info: %+v", alpShell)
	}

	autoArgs := docker.BuildInteractiveShellArgs("umbramux-my-script-box", "")
	if len(autoArgs) < 5 || autoArgs[0] != "exec" || autoArgs[1] != "-it" || autoArgs[2] != "umbramux-my-script-box" || !strings.Contains(autoArgs[len(autoArgs)-1], "exec bash -l") {
		t.Fatalf("unexpected auto interactive shell args: %+v", autoArgs)
	}
	explicitArgs := docker.BuildInteractiveShellArgs("umbramux-tiny-alpine", "sh")
	if len(explicitArgs) != 4 || explicitArgs[3] != "sh" {
		t.Fatalf("unexpected explicit shell args: %+v", explicitArgs)
	}

	st.runner.calls = nil
	resp, body = doAuthJSON(http.MethodPost, "/api/v1/docker/exec", map[string]any{
		"container": "my-script-box",
		"workdir":   "/workspace",
		"command":   []string{"sh", "-c", "ls -la"},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /docker/exec with workdir returned %d: %s", resp.StatusCode, string(body))
	}
	sawWorkdirExec := false
	for _, c := range st.runner.calls {
		if strings.Contains(c, "exec -w /workspace umbramux-my-script-box sh -c ls -la") {
			sawWorkdirExec = true
		}
	}
	if !sawWorkdirExec {
		t.Fatalf("expected docker exec with -w /workspace targeting umbramux-my-script-box, calls=%+v", st.runner.calls)
	}

	st.runner.calls = nil
	resp, body = doAuthJSON(http.MethodPost, "/api/v1/docker/exec", map[string]any{
		"container": "my-script-box",
		"workdir":   "/workspace",
		"script":    "echo hello",
		"shell":     "auto",
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"exit_code":0`) || !strings.Contains(string(body), `"ok":true`) {
		t.Fatalf("POST /docker/exec with script/shell failed: %d: %s", resp.StatusCode, string(body))
	}
	sawBashAuto := false
	for _, c := range st.runner.calls {
		if strings.Contains(c, "exec bash -c") && strings.Contains(c, "echo hello") {
			sawBashAuto = true
		}
	}
	if !sawBashAuto {
		t.Fatalf("expected Bash-first auto wrapper for script exec, calls=%+v", st.runner.calls)
	}

	st.srv.SetUIHandler(webui.Handler())
	panelPath := st.cfg.EffectivePanelPath()
	conResp, err := http.Get(ts.URL + panelPath + "/console.html?container=umbramux-my-script-box")
	if err != nil {
		t.Fatalf("GET console.html via panel path failed: %v", err)
	}
	var conBuf bytes.Buffer
	_, _ = conBuf.ReadFrom(conResp.Body)
	_ = conResp.Body.Close()
	if conResp.StatusCode != http.StatusOK || !strings.Contains(conBuf.String(), `name="app-base" content="`+panelPath+`"`) {
		t.Fatalf("expected app-base meta injected into console.html, status=%d", conResp.StatusCode)
	}

	resp, _ = doAuthJSON(http.MethodPost, "/api/v1/docker/shell/sessions", map[string]any{
		"container": "bad;container",
		"workdir":   "/workspace",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid container name on shell session create, got %d", resp.StatusCode)
	}

	uiHandler := webui.Handler()
	for _, tc := range []struct {
		path string
		want []string
	}{
		{
			path: "/",
			want: []string{"v" + contract.Master},
		},
		{
			path: "/console.html",
			want: []string{"con-viewport", "con-input", "con-preset-chips", "con-saved-chips", "con-quick-keys", "console.js", "styles-console.css"},
		},
		{
			path: "/console.js",
			want: []string{"/docker/shell/sessions", "/docker/exec", "startLivePTY", "fillCommand", "umx_console_snippets"},
		},
		{
			path: "/tab-docker.js",
			want: []string{
				"openCreateSandboxModal",
				"selectSandboxDistro",
				"submitCreateSandbox",
				"renderSandboxPkgPresetsHTML",
				"syncSandboxPresetPackages",
				"openConsoleWindow",
				"/docker/sandboxes/catalog",
				"/docker/sandbox",
				"/docker/shell-info",
				"umbramux app shell",
				"exec-workdir",
				"runExecPreset",
				"clearExecOutput",
				"sb-distro-grid",
				"sb-pkg-grid",
				"sb-shell-strip",
				"sb-term-box",
			},
		},
		{
			path: "/styles.css",
			want: []string{".sb-shell-strip"},
		},
		{
			path: "/styles-views.css",
			want: []string{".sb-sandbox-card", ".sb-distro-grid", ".sb-distro-card", ".sb-pkg-grid", ".sb-quick-chips", ".sb-term-box"},
		},
		{
			path: "/styles-console.css",
			want: []string{".console-window"},
		},
	} {
		rr := httptest.NewRecorder()
		uiHandler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d", tc.path, rr.Code)
		}
		text := rr.Body.String()
		for _, w := range tc.want {
			if !strings.Contains(text, w) {
				t.Fatalf("Web UI asset %s missing expected token %q", tc.path, w)
			}
		}
	}
}
