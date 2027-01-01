package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

func isScopeForbiddenSurface(rawRel, mappedRel string) bool {
	for _, rel := range []string{strings.Trim(rawRel, "/"), strings.Trim(mappedRel, "/")} {
		if rel == "" {
			continue
		}
		if rel == "admin" || strings.HasPrefix(rel, "admin/") ||
			rel == "servers" || strings.HasPrefix(rel, "servers/") ||
			strings.HasPrefix(rel, "fleet/sub/") ||
			rel == "fleet/batch-apply" ||
			rel == "fleet/certs/distribute" ||
			rel == "panel-config" ||
			rel == "auth" || strings.HasPrefix(rel, "auth/") ||
			rel == "backup" || strings.HasPrefix(rel, "backup/") ||
			rel == "languages" || strings.HasPrefix(rel, "languages/") ||
			rel == "theme" || strings.HasPrefix(rel, "theme/") ||
			rel == "rescue" || strings.HasPrefix(rel, "rescue/") {
			return true
		}
		if strings.HasPrefix(rel, "instances/") {
			if strings.HasSuffix(rel, "/mode") ||
				strings.HasSuffix(rel, "/file") ||
				strings.HasSuffix(rel, "/env") ||
				strings.HasSuffix(rel, "/reset-default") ||
				strings.HasSuffix(rel, "/terminal") ||
				strings.Contains(rel, "/shell") {
				return true
			}
		}
		if strings.HasPrefix(rel, "docker/") && (strings.Contains(rel, "exec") || strings.Contains(rel, "shell") || strings.Contains(rel, "terminal")) {
			return true
		}
	}
	return false
}

func isReadOnlyAllowed(method, mappedRel string) bool {
	rel := strings.Trim(mappedRel, "/")
	if method == http.MethodGet || method == http.MethodHead {
		if rel == "spec/export" || rel == "spec/schema" || rel == "spec/history" ||
			rel == "metrics" || rel == "version" || rel == "components" || rel == "health" ||
			rel == "fleet/info" ||
			rel == "instances" || rel == "nodes" || rel == "modules" ||
			rel == "proxy/kernels" || rel == "runtime/supplement" ||
			rel == "ports" || strings.HasPrefix(rel, "ports/") ||
			rel == "certs" || strings.HasPrefix(rel, "certs/") ||
			rel == "ai/bundle" || rel == "ai/guide" || rel == "ai/kickoff" ||
			rel == "console/commands" ||
			rel == "templates" || rel == "webstacks" || rel == "webroot/templates" ||
			rel == "identities/stats" ||
			strings.HasPrefix(rel, "security/") || strings.HasPrefix(rel, "diagnostics/") ||
			(strings.HasPrefix(rel, "proxy/instances/") && strings.HasSuffix(rel, "/config")) {
			return true
		}
		return false
	}
	if method == http.MethodPost {
		switch rel {
		case "proxy/preview", "proxy/preflight", "spec/validate", "spec/diff", "templates/preflight", "webstacks/preview", "console/exec":
			return true
		}
	}
	return false
}

func isSpecOnlyAllowed(method, mappedRel string) bool {
	if isReadOnlyAllowed(method, mappedRel) {
		return true
	}
	rel := strings.Trim(mappedRel, "/")
	if method == http.MethodPost {
		if rel == "spec/apply" || rel == "spec/rollback" || rel == "proxy/build" {
			return true
		}
		if strings.HasPrefix(rel, "instances/") && strings.HasSuffix(rel, "/restore-managed") {
			return true
		}
		if strings.HasPrefix(rel, "proxy/instances/") && strings.HasSuffix(rel, "/tls-bind") {
			return true
		}
	}
	if method == http.MethodPut {
		if strings.HasPrefix(rel, "proxy/instances/") && strings.HasSuffix(rel, "/config") {
			return true
		}
	}
	return false
}

func enforceTokenScope(w http.ResponseWriter, r *http.Request, rawRel, mappedRel, scope string) bool {
	if scope == "" || scope == config.TokenScopeFull {
		return true
	}
	if isScopeForbiddenSurface(rawRel, mappedRel) {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error":          fmt.Sprintf("token scope %q is forbidden on %s %s", scope, r.Method, rawRel),
			"error_code":     "FORBIDDEN_SCOPE",
			"scope":          scope,
			"required_scope": config.TokenScopeFull,
		})
		return false
	}
	if scope == config.TokenScopeReadOnly {
		if isReadOnlyAllowed(r.Method, mappedRel) {
			return true
		}
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error":          fmt.Sprintf("readonly token cannot access %s %s", r.Method, rawRel),
			"error_code":     "FORBIDDEN_SCOPE",
			"scope":          scope,
			"required_scope": config.TokenScopeSpecOnly,
		})
		return false
	}
	if scope == config.TokenScopeSpecOnly {
		if isSpecOnlyAllowed(r.Method, mappedRel) {
			return true
		}
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error":          fmt.Sprintf("spec-only token cannot access %s %s", r.Method, rawRel),
			"error_code":     "FORBIDDEN_SCOPE",
			"scope":          scope,
			"required_scope": config.TokenScopeFull,
		})
		return false
	}
	writeJSON(w, http.StatusForbidden, map[string]any{
		"error":      fmt.Sprintf("unknown token scope %q", scope),
		"error_code": "FORBIDDEN_SCOPE",
	})
	return false
}

func tokenScopeRank(scope string) int {
	switch scope {
	case config.TokenScopeReadOnly:
		return 1
	case config.TokenScopeSpecOnly:
		return 2
	case config.TokenScopeFull:
		return 3
	default:
		return 0
	}
}

func clampTokenScope(current, limit string) string {
	if limit == "" || limit == model.ReverseScopeNone {
		return model.ReverseScopeNone
	}
	if current == "" {
		current = config.TokenScopeFull
	}
	if tokenScopeRank(limit) < tokenScopeRank(current) {
		return limit
	}
	return current
}

func (s *Server) findPeerByCallerID(callerID string) (model.ServerNode, bool) {
	cid := strings.TrimSpace(callerID)
	if cid == "" {
		return model.ServerNode{}, false
	}
	for _, srv := range s.store.ListServers() {
		if srv.IsLocal {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(srv.PeerID), cid) || strings.EqualFold(strings.TrimSpace(srv.ID), cid) {
			return srv, true
		}
	}
	return model.ServerNode{}, false
}

func (s *Server) enforceVerticalPeerPolicy(w http.ResponseWriter, r *http.Request, rawRel, mappedRel string, scope *string) bool {
	boundPeer := boundPeerIDFromContext(r.Context())
	callerID := strings.TrimSpace(r.Header.Get("X-Umbramux-Caller-ID"))
	relation := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Umbramux-Relation")))
	effectiveCaller := callerID
	isBound := boundPeer != ""
	if isBound {
		effectiveCaller = boundPeer
	}
	peer, found := s.findPeerByCallerID(effectiveCaller)
	isReverse := isBound || relation == "reverse" || (found && model.NormalizeServerRole(peer.Role) == model.ServerRoleChild)
	if !isReverse {
		return true
	}
	if r.Method == http.MethodGet && strings.Trim(mappedRel, "/") == "fleet/info" {
		return true
	}
	revScope := model.ReverseScopeNone
	if found {
		revScope = model.NormalizeReverseControlScope(peer.ReverseControlScope)
	}
	if revScope == model.ReverseScopeNone {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error":         fmt.Sprintf("reverse control from child node %q is disabled by master policy", effectiveCaller),
			"error_code":    "REVERSE_CONTROL_FORBIDDEN",
			"caller_id":     effectiveCaller,
			"allowed_scope": model.ReverseScopeNone,
		})
		return false
	}
	clamped := clampTokenScope(*scope, revScope)
	*scope = clamped
	return true
}
