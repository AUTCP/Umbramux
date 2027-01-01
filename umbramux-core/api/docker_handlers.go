package api

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/exporter"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/qrcode"
)

func (s *Server) dispatchDockerOpsAPI(w http.ResponseWriter, r *http.Request, rel string, parts []string) (handled bool) {
	handled = true
	switch {
	case rel == "docker/containers" && r.Method == http.MethodGet:
		list, err := s.orch.ListContainers(r.Context(), true)
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	case len(parts) == 4 && parts[0] == "docker" && parts[1] == "containers" && r.Method == http.MethodPost:
		out, err := s.orch.ContainerAction(r.Context(), parts[2], parts[3])
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"container": parts[2], "action": parts[3], "output": strings.TrimSpace(out)})
	case len(parts) == 3 && parts[0] == "docker" && parts[1] == "containers" && r.Method == http.MethodDelete:
		force := r.URL.Query().Get("force") != "false"
		out, err := s.orch.RemoveContainer(r.Context(), parts[2], force)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		_ = s.portMgr.SyncOuterRouter(r.Context())
		writeJSON(w, http.StatusOK, map[string]string{"removed": parts[2], "output": strings.TrimSpace(out)})
	case rel == "docker/targets" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.orch.InternalTargets())
	case rel == "docker/sandboxes/catalog" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.orch.SandboxCatalog())
	case rel == "docker/sandbox" && r.Method == http.MethodPost:
		var req docker.SandboxRequest
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		inst, err := s.orch.CreateLinuxSandbox(req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		startOut := ""
		startErr := ""
		if req.AutoStart {
			out, sErr := s.orch.Start(r.Context(), inst.ID)
			startOut = strings.TrimSpace(out)
			if sErr != nil {
				startErr = sErr.Error()
			} else if refreshed, ok := s.store.GetInstance(inst.ID); ok {
				inst = refreshed
			}
		}
		shellInfo, _ := s.orch.ContainerShellInfo(inst.ID)
		writeJSON(w, http.StatusCreated, map[string]any{
			"instance":     inst,
			"shell":        shellInfo,
			"start_output": startOut,
			"start_error":  startErr,
		})
	case rel == "docker/shell-info" && r.Method == http.MethodGet:
		target := strings.TrimSpace(r.URL.Query().Get("container"))
		if target == "" {
			target = strings.TrimSpace(r.URL.Query().Get("id"))
		}
		info, err := s.orch.ContainerShellInfo(target)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, info)
	case rel == "docker/custom-image" && r.Method == http.MethodPost:
		var req docker.CustomImageRequest
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		inst, err := s.orch.CreateCustomImage(req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, inst)
	case rel == "docker/custom-compose" && r.Method == http.MethodPost:
		var req docker.CustomComposeRequest
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		inst, err := s.orch.CreateCustomCompose(req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, inst)
	case rel == "docker/images" && r.Method == http.MethodGet:
		list, err := s.orch.ListImages(r.Context())
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	case rel == "docker/images/pull" && r.Method == http.MethodPost:
		var body struct {
			Image string `json:"image"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		out, err := s.orch.PullImage(r.Context(), body.Image)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"image": body.Image, "output": strings.TrimSpace(out)})
	case rel == "docker/images" && r.Method == http.MethodDelete:
		ref := r.URL.Query().Get("ref")
		force := r.URL.Query().Get("force") == "true"
		out, err := s.orch.RemoveImage(r.Context(), ref, force)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"removed": ref, "output": strings.TrimSpace(out)})
	case rel == "docker/images/prune" && r.Method == http.MethodPost:
		out, err := s.orch.PruneImages(r.Context())
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"output": strings.TrimSpace(out)})
	case rel == "docker/networks" && r.Method == http.MethodGet:
		list, err := s.orch.ListNetworks(r.Context())
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	case rel == "docker/volumes" && r.Method == http.MethodGet:
		list, err := s.orch.ListVolumes(r.Context())
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	case rel == "docker/df" && r.Method == http.MethodGet:
		out, err := s.orch.DiskUsage(r.Context())
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"output": strings.TrimSpace(out)})
	case rel == "docker/exec" && r.Method == http.MethodPost:
		var body struct {
			Container string   `json:"container"`
			WorkDir   string   `json:"workdir,omitempty"`
			Command   []string `json:"command,omitempty"`
			Script    string   `json:"script,omitempty"`
			Shell     string   `json:"shell,omitempty"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		cmd := body.Command
		if len(cmd) == 0 && strings.TrimSpace(body.Script) != "" {
			switch strings.ToLower(strings.TrimSpace(body.Shell)) {
			case "bash":
				cmd = []string{"bash", "-c", body.Script}
			case "sh":
				cmd = []string{"sh", "-c", body.Script}
			default:
				cmd = []string{"sh", "-c", `if command -v bash >/dev/null 2>&1; then exec bash -c "$1"; else exec sh -c "$1"; fi`, "_", body.Script}
			}
		}
		out, err := s.orch.ExecWithOptions(r.Context(), body.Container, body.WorkDir, cmd)
		cleanOut := strings.TrimRight(out, "\r\n")
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				writeJSON(w, http.StatusOK, map[string]any{
					"container": body.Container,
					"workdir":   body.WorkDir,
					"output":    cleanOut,
					"exit_code": exitErr.ExitCode(),
					"ok":        false,
					"error":     err.Error(),
				})
				return
			}
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"container": body.Container,
				"workdir":   body.WorkDir,
				"output":    cleanOut,
				"exit_code": -1,
				"ok":        false,
				"error":     err.Error(),
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"container": body.Container,
			"workdir":   body.WorkDir,
			"output":    cleanOut,
			"exit_code": 0,
			"ok":        true,
		})
	case rel == "docker/shell/sessions" && r.Method == http.MethodPost:
		var body struct {
			Container string `json:"container"`
			WorkDir   string `json:"workdir,omitempty"`
			Shell     string `json:"shell,omitempty"`
			Cols      int    `json:"cols,omitempty"`
			Rows      int    `json:"rows,omitempty"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		info, err := s.shellMgr.Create(body.Container, body.WorkDir, body.Shell, body.Cols, body.Rows)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, info)
	case len(parts) == 5 && parts[0] == "docker" && parts[1] == "shell" && parts[2] == "sessions" && parts[4] == "stream" && r.Method == http.MethodGet:
		s.handleShellSessionStream(w, r, parts[3])
	case len(parts) == 5 && parts[0] == "docker" && parts[1] == "shell" && parts[2] == "sessions" && parts[4] == "input" && r.Method == http.MethodPost:
		var body struct {
			Data string `json:"data"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if len(body.Data) > 64*1024 {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("input payload exceeds 64 KiB limit"))
			return
		}
		if err := s.shellMgr.Write(parts[3], []byte(body.Data)); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case len(parts) == 5 && parts[0] == "docker" && parts[1] == "shell" && parts[2] == "sessions" && parts[4] == "resize" && r.Method == http.MethodPost:
		var body struct {
			Cols int `json:"cols"`
			Rows int `json:"rows"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := s.shellMgr.Resize(parts[3], body.Cols, body.Rows); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case len(parts) == 4 && parts[0] == "docker" && parts[1] == "shell" && parts[2] == "sessions" && r.Method == http.MethodDelete:
		_ = s.shellMgr.Close(parts[3])
		writeJSON(w, http.StatusOK, map[string]any{"closed": true})
	case rel == "docker/sockets" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"sockets": s.orch.ListSockets()})

	case len(parts) == 2 && parts[0] == "logs" && r.Method == http.MethodGet:
		tail, _ := strconv.Atoi(r.URL.Query().Get("tail"))
		filter := r.URL.Query().Get("q")
		out, err := s.orch.Logs(r.Context(), parts[1], tail, filter)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"container": parts[1], "logs": out})
	case len(parts) == 3 && parts[0] == "logs" && parts[2] == "stream" && r.Method == http.MethodGet:
		s.handleLogStream(w, r, parts[1])

	case rel == "nodes" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.store.ListNodes())
	case rel == "nodes" && r.Method == http.MethodPost:
		var n model.ProxyNode
		if err := decodeJSON(r, &n); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if n.ID == "" {
			n.ID = "node-" + config.RandomHex(4)
		}
		if err := s.store.UpsertNode(n); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusCreated, n)
	case len(parts) == 2 && parts[0] == "nodes" && r.Method == http.MethodDelete:
		if err := s.store.DeleteNode(parts[1]); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"deleted": parts[1]})
	case len(parts) == 3 && parts[0] == "nodes" && parts[2] == "link" && r.Method == http.MethodGet:
		found := s.findNode(parts[1])
		if found == nil {
			writeErr(w, http.StatusNotFound, fmt.Errorf("node %q not found", parts[1]))
			return
		}
		uri, err := exporter.ShareLink(*found)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"id": found.ID, "uri": uri})
	case len(parts) == 3 && parts[0] == "nodes" && (parts[2] == "qr" || parts[2] == "qr.svg") && r.Method == http.MethodGet:
		found := s.findNode(parts[1])
		if found == nil {
			writeErr(w, http.StatusNotFound, fmt.Errorf("node %q not found", parts[1]))
			return
		}
		uri, err := exporter.ShareLink(*found)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		qr, err := qrcode.Encode(uri)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if parts[2] == "qr.svg" || r.URL.Query().Get("format") == "svg" {
			w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, qr.ToSVG(6))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":      found.ID,
			"uri":     uri,
			"version": qr.Version,
			"size":    qr.Size,
			"ascii":   qr.ToTerminal(),
			"svg":     qr.ToSVG(6),
		})
	case len(parts) == 2 && parts[0] == "sub" && (r.Method == http.MethodGet || r.Method == http.MethodHead):
		s.serveSubscription(w, r, parts[1])

	default:
		return false
	}
	return true
}
