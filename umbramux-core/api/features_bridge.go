package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/config"
)

type FeatureRouter interface {
	HandleFeature(w http.ResponseWriter, r *http.Request, rel string) bool
}

type FeatureRPCPayload struct {
	Method   string            `json:"method"`
	Path     string            `json:"path"`
	Query    map[string]string `json:"query,omitempty"`
	Body     json.RawMessage   `json:"body,omitempty"`
	Language string            `json:"language,omitempty"`
}

type FeatureRPCResult struct {
	Status int             `json:"status"`
	Body   json.RawMessage `json:"body"`
}

type RPCFeatureBridge struct {
	loader   *contract.Loader
	cfg      *config.Config
	onMutate func(context.Context)
}

func (b *RPCFeatureBridge) SetOnMutate(fn func(context.Context)) {
	b.onMutate = fn
}

func NewRPCFeatureBridge(loader *contract.Loader, cfg *config.Config) *RPCFeatureBridge {
	if loader == nil {
		dataDir := ""
		if cfg != nil {
			dataDir = cfg.DataDir
		}
		loader = contract.NewLoader(dataDir)
	}
	return &RPCFeatureBridge{loader: loader, cfg: cfg}
}

func IsFeatureRoute(rel string) bool {
	if strings.HasPrefix(rel, "security/") {
		return true
	}
	if strings.HasPrefix(rel, "probe/") {
		return true
	}
	if strings.HasPrefix(rel, "diagnostics/") && rel != "diagnostics/keys" {
		return true
	}
	return false
}

func (b *RPCFeatureBridge) HandleFeature(w http.ResponseWriter, r *http.Request, rel string) bool {
	if !IsFeatureRoute(rel) {
		return false
	}

	q := make(map[string]string)
	for k, vals := range r.URL.Query() {
		if len(vals) > 0 {
			q[k] = vals[0]
		}
	}
	var bodyRaw json.RawMessage
	if r.Body != nil {
		defer r.Body.Close()
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch {
			raw, _ := io.ReadAll(io.LimitReader(r.Body, 2<<20))
			trimmed := strings.TrimSpace(string(raw))
			if len(trimmed) > 0 {
				if !json.Valid([]byte(trimmed)) {
					writeErrCode(w, http.StatusBadRequest, "INVALID_JSON", fmt.Errorf("invalid JSON request body"))
					return true
				}
				bodyRaw = json.RawMessage(trimmed)
			}
		}
	}
	lang := "zh-TW"
	if b.cfg != nil {
		lang = b.cfg.GetLanguage()
	}

	callCtx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()

	var res FeatureRPCResult
	err := b.loader.InvokeComponent(callCtx, contract.CompUmbramuxFeatures, contract.BinFeatures, rel, FeatureRPCPayload{
		Method:   r.Method,
		Path:     rel,
		Query:    q,
		Body:     bodyRaw,
		Language: lang,
	}, &res)
	if err != nil {
		if errors.Is(err, contract.ErrComponentNotInstalled) {
			writeJSON(w, http.StatusNotImplemented, map[string]any{
				"error":      "optional component umbramux-features is not installed (umbramux-core operates normally)",
				"error_code": "FEATURE_NOT_INSTALLED",
				"component":  contract.CompUmbramuxFeatures,
				"installed":  false,
				"action":     rel,
			})
			return true
		}
		if errors.Is(err, contract.ErrContractMismatch) {
			writeJSON(w, http.StatusConflict, map[string]any{
				"error":      err.Error(),
				"error_code": "CONTRACT_MISMATCH",
				"component":  contract.CompUmbramuxFeatures,
				"action":     rel,
			})
			return true
		}
		writeErr(w, http.StatusBadGateway, err)
		return true
	}

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if b.cfg != nil {
			b.cfg.ReloadIfChanged()
		}
		if b.onMutate != nil {
			b.onMutate(r.Context())
		}
	}

	status := res.Status
	if status <= 0 {
		status = http.StatusOK
	}
	if len(res.Body) == 0 {
		writeJSON(w, status, map[string]any{"ok": true})
		return true
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(res.Body)
	return true
}
