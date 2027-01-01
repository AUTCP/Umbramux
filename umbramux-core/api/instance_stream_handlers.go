package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/escapehatch"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
)

func (s *Server) handleInstanceSubroute(w http.ResponseWriter, r *http.Request, id string, tail []string) {
	if len(tail) == 0 {
		switch r.Method {
		case http.MethodGet:
			inst, ok := s.store.GetInstance(id)
			if !ok {
				writeErr(w, http.StatusNotFound, fmt.Errorf("instance %q not found", id))
				return
			}
			writeJSON(w, http.StatusOK, inst)
		case http.MethodDelete:
			purge := r.URL.Query().Get("purge") == "true"
			force := r.URL.Query().Get("force") == "true"
			if id == portmgr.MidNginxInstanceID && !force {
				activeMidRoutes := 0
				for _, mr := range s.store.ListMidNginxRoutes() {
					if mr.Enabled {
						activeMidRoutes++
					}
				}
				if activeMidRoutes > 0 {
					writeErr(w, http.StatusConflict, fmt.Errorf("cannot delete shared mid-nginx while %d active L7 site route(s) depend on it (delete sites first or pass ?force=true)", activeMidRoutes))
					return
				}
			}
			if err := s.orch.Remove(r.Context(), id, purge); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"removed": id, "purged": purge})
		default:
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("method %s not allowed", r.Method))
		}
		return
	}

	action := tail[0]
	if action != "cron" && len(tail) != 1 {
		writeErr(w, http.StatusNotFound, fmt.Errorf("unknown instance subroute %q", strings.Join(tail, "/")))
		return
	}
	switch action {
	case "start":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
			return
		}
		out, err := s.orch.Start(r.Context(), id)
		respondAction(w, id, "start", out, err)
	case "stop":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
			return
		}
		out, err := s.orch.Stop(r.Context(), id)
		respondAction(w, id, "stop", out, err)
	case "restart":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
			return
		}
		out, err := s.orch.Restart(r.Context(), id)
		respondAction(w, id, "restart", out, err)
	case "reload":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
			return
		}
		out, err := s.orch.Reload(r.Context(), id)
		respondAction(w, id, "reload", out, err)
	case "validate":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
			return
		}
		res, err := s.orch.Validate(r.Context(), id)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	case "pin":
		if r.Method != http.MethodPut && r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use PUT or POST"))
			return
		}
		var body struct {
			Tag string `json:"tag"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		inst, err := s.orch.PinTag(id, body.Tag)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, inst)
	case "mode":
		if r.Method != http.MethodPut && r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use PUT or POST"))
			return
		}
		var body struct {
			Mode model.ManagementMode `json:"mode"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		inst, err := s.escape.SetMode(id, body.Mode)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, inst)
	case "files":
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use GET"))
			return
		}
		tree, err := s.escape.ListFiles(id)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, tree)
	case "file":
		path := r.URL.Query().Get("path")
		if r.Method == http.MethodGet {
			content, err := s.escape.ReadFile(id, path)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"path": path, "content": content})
			return
		}
		if r.Method == http.MethodPut {
			var body struct {
				Content string `json:"content"`
				Note    string `json:"note"`
				Force   bool   `json:"force"`
			}
			if err := decodeJSON(r, &body); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			diff, err := s.escape.WriteFile(id, path, body.Content, body.Note, body.Force)
			if err != nil {
				var oobErr *escapehatch.SchemaOutOfBoundsError
				if errors.As(err, &oobErr) {
					writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
						"error":      oobErr.Error(),
						"error_code": "SCHEMA_OUT_OF_BOUNDS",
						"warning":    escapehatch.MandatoryOutOfBoundsWarning,
						"hint":       "Unlock Escape Hatch explicitly before writing native kernel files, or use schema-validated Core Studio / core/v1 endpoints.",
					})
					return
				}
				writeErr(w, http.StatusConflict, err)
				return
			}
			persisted, _ := s.store.GetInstance(id)
			writeJSON(w, http.StatusOK, map[string]any{
				"path":          path,
				"diff":          diff,
				"managed_drift": persisted.ManagedDrift,
				"warning":       escapehatch.MandatoryOutOfBoundsWarning,
			})
			return
		}
		writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use GET or PUT"))
	case "restore-managed":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
			return
		}
		var body struct {
			SnapshotID string `json:"snapshot_id"`
		}
		_ = decodeJSON(r, &body)
		inst, snap, err := s.escape.RestoreManaged(id, body.SnapshotID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"instance":      inst,
			"snapshot":      snap,
			"managed_drift": false,
		})
	case "reset-default":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
			return
		}
		if err := s.escape.ResetDefault(id); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"reset": id})
	case "env":
		if r.Method == http.MethodGet {
			env, err := s.escape.GetEnv(id)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			writeJSON(w, http.StatusOK, env)
			return
		}
		if r.Method == http.MethodPut {
			var env map[string]string
			if err := decodeJSON(r, &env); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			updated, err := s.escape.SetEnv(id, env)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			writeJSON(w, http.StatusOK, updated)
			return
		}
		writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use GET or PUT"))
	case "build":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
			return
		}
		res, err := s.runtime.BuildInstance(r.Context(), id)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	case "cron":
		if len(tail) == 1 {
			if r.Method == http.MethodGet {
				inst, ok := s.store.GetInstance(id)
				if !ok {
					writeErr(w, http.StatusNotFound, fmt.Errorf("instance %q not found", id))
					return
				}
				writeJSON(w, http.StatusOK, inst.CronJobs)
				return
			}
			if r.Method == http.MethodPost {
				var job model.CronJob
				if err := decodeJSON(r, &job); err != nil {
					writeErr(w, http.StatusBadRequest, err)
					return
				}
				created, err := s.runtime.AddCronJob(id, job)
				if err != nil {
					writeErr(w, http.StatusBadRequest, err)
					return
				}
				writeJSON(w, http.StatusCreated, created)
				return
			}
		}
		if len(tail) == 2 && r.Method == http.MethodDelete {
			if err := s.runtime.DeleteCronJob(id, tail[1]); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"deleted": tail[1]})
			return
		}
		if len(tail) == 3 && tail[2] == "run" && r.Method == http.MethodPost {
			res, err := s.runtime.RunCronNow(r.Context(), id, tail[1])
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			writeJSON(w, http.StatusOK, res)
			return
		}
		writeErr(w, http.StatusNotFound, fmt.Errorf("unknown cron route"))
	default:
		writeErr(w, http.StatusNotFound, fmt.Errorf("unknown instance action %q", action))
	}
}

func (s *Server) handleShellSessionStream(w http.ResponseWriter, r *http.Request, sessionID string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, fmt.Errorf("streaming unsupported"))
		return
	}
	afterSeq, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("after")), 10, 64)
	replay, ch, unsub, exited, exitCode, err := s.shellMgr.Subscribe(sessionID, afterSeq)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	defer unsub()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	sendEvent := func(name string, payload any) {
		raw, mErr := json.Marshal(payload)
		if mErr != nil {
			return
		}
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, string(raw))
		flusher.Flush()
	}

	for _, ev := range replay {
		sendEvent("data", ev)
	}
	if exited {
		sendEvent("exit", map[string]any{"exit_code": exitCode})
		return
	}

	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			_, _ = io.WriteString(w, ": ping\n\n")
			flusher.Flush()
		case ev, open := <-ch:
			if !open {
				return
			}
			if ev.Exited {
				sendEvent("exit", map[string]any{"seq": ev.Seq, "exit_code": ev.ExitCode})
				return
			}
			sendEvent("data", ev)
		}
	}
}

func (s *Server) handleLogStream(w http.ResponseWriter, r *http.Request, container string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, fmt.Errorf("streaming unsupported"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	pr, pw := io.Pipe()
	defer pr.Close()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	go func() {
		defer pw.Close()
		_ = s.orch.StreamLogs(ctx, container, 50, pw)
	}()

	sc := bufio.NewScanner(pr)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		fmt.Fprintf(w, "data: %s\n\n", sc.Text())
		flusher.Flush()
	}
}
