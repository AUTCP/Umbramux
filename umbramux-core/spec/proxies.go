package spec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/recipes"
	"github.com/umbramux/umbramux/umbramux-core/store"
)

type ProxySpec struct {
	ID             string         `json:"id"`
	Kernel         string         `json:"kernel"`
	ProtocolID     string         `json:"protocol_id"`
	PinnedTag      string         `json:"pinned_tag,omitempty"`
	Domain         string         `json:"domain,omitempty"`
	Port           int            `json:"port,omitempty"`
	SNI            string         `json:"sni,omitempty"`
	Network        string         `json:"network,omitempty"`
	Path           string         `json:"path,omitempty"`
	TLSCertDomain  string         `json:"tls_cert_domain,omitempty"`
	FallbackTarget string         `json:"fallback_target,omitempty"`
	ManagementMode string         `json:"management_mode,omitempty"`
	ManagedDrift   bool           `json:"managed_drift,omitempty"`
	Params         map[string]any `json:"params,omitempty"`
}

var proxySecretParamKeys = map[string]bool{
	"custom_uuid":      true,
	"custom_password":  true,
	"password":         true,
	"username":         true,
	"obfs_password":    true,
	"private_key":      true,
	"privatekey":       true,
	"secret":           true,
	"token":            true,
	"api_token":        true,
	"root_key":         true,
	"sub_token":        true,
	"probe_resistance": true,
}

func isSecretProxyKey(k string) bool {
	low := strings.ToLower(strings.TrimSpace(k))
	if proxySecretParamKeys[low] {
		return true
	}
	return strings.Contains(low, "password") || strings.Contains(low, "secret") || strings.Contains(low, "privkey") || strings.Contains(low, "private_key") || strings.Contains(low, "token")
}

func sanitizeExportProxyParams(in map[string]any) map[string]any {
	if len(in) == 0 {
		return nil
	}
	out := map[string]any{}
	for k, v := range in {
		if isSecretProxyKey(k) {
			continue
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func ExportProxies(st *store.Store) []ProxySpec {
	if st == nil {
		return nil
	}
	nodesByInst := map[string]model.ProxyNode{}
	for _, n := range st.ListNodes() {
		if _, exists := nodesByInst[n.InstanceID]; !exists {
			nodesByInst[n.InstanceID] = n
		}
	}
	var out []ProxySpec
	for _, inst := range st.ListInstances() {
		if inst.Category != model.CategoryProxy && inst.Category != model.CategoryLegacy {
			continue
		}
		ps := ProxySpec{
			ID:             inst.ID,
			Kernel:         inst.ModuleID,
			PinnedTag:      inst.PinnedTag,
			TLSCertDomain:  inst.TLSCertDomain,
			FallbackTarget: inst.FallbackTarget,
			ManagementMode: string(inst.ManagementMode),
			ManagedDrift:   inst.ManagedDrift,
		}
		if inst.ProxyConfig != nil {
			ps.ProtocolID = inst.ProxyConfig.ProtocolID
			ps.Domain = inst.ProxyConfig.Domain
			ps.Port = inst.ProxyConfig.Port
			ps.SNI = inst.ProxyConfig.SNI
			ps.Network = inst.ProxyConfig.Network
			ps.Path = inst.ProxyConfig.Path
			ps.Params = sanitizeExportProxyParams(inst.ProxyConfig.Params)
		} else if n, ok := nodesByInst[inst.ID]; ok {
			ps.ProtocolID = n.Protocol
			ps.Domain = n.Address
			ps.Port = n.Port
			ps.SNI = n.SNI
			ps.Network = n.Network
			ps.Path = n.Path
		}
		if ps.ManagementMode == "" {
			ps.ManagementMode = string(model.ModeManaged)
		}
		out = append(out, ps)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func ValidateProxies(doc Document, rep *ValidationReport) {
	seenIDs := map[string]bool{}
	seenPortSNI := map[string]string{}
	for i, px := range doc.Proxies {
		prefix := fmt.Sprintf("proxies[%d]", i)
		id := strings.TrimSpace(px.ID)
		if id == "" {
			rep.Errors = append(rep.Errors, prefix+".id is required")
		} else if seenIDs[id] {
			rep.Errors = append(rep.Errors, fmt.Sprintf("%s.id duplicate %q", prefix, id))
		} else {
			seenIDs[id] = true
		}
		if px.Port < 0 || px.Port > 65535 {
			rep.Errors = append(rep.Errors, fmt.Sprintf("%s.port invalid: %d", prefix, px.Port))
		}
		if px.ManagementMode != "" && px.ManagementMode != string(model.ModeManaged) && px.ManagementMode != string(model.ModeUnlocked) {
			rep.Errors = append(rep.Errors, fmt.Sprintf("%s.management_mode invalid: %q", prefix, px.ManagementMode))
		}
		for pk := range px.Params {
			if isSecretProxyKey(pk) {
				rep.Errors = append(rep.Errors, fmt.Sprintf("%s.params.%s must not store secrets/tokens/private keys in core/v1 spec", prefix, pk))
			}
		}
		if err := recipes.ValidateProxyParamsStrict(px.Kernel, px.ProtocolID, px.Params); err != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("%s: %v", prefix, err))
		}
		if px.Port > 0 && strings.TrimSpace(px.SNI) != "" {
			lockKey := fmt.Sprintf("%d:%s", px.Port, strings.ToLower(strings.TrimSpace(px.SNI)))
			if owner, dup := seenPortSNI[lockKey]; dup {
				rep.Errors = append(rep.Errors, fmt.Sprintf("%s duplicates (port,sni) lock %s already held by %q", prefix, lockKey, owner))
			} else {
				seenPortSNI[lockKey] = id
			}
		}
		if px.ManagedDrift {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s (%s) is flagged managed_drift=true (unlocked native edits)", prefix, id))
		}
	}
}

func DiffProxies(cur, des []ProxySpec, add func(section, key, action, detail string)) {
	curMap := map[string]ProxySpec{}
	for _, p := range cur {
		curMap[p.ID] = p
	}
	for _, dp := range des {
		cp, exists := curMap[dp.ID]
		if !exists {
			add("proxies", dp.ID, "add", fmt.Sprintf("%s/%s :%d", dp.Kernel, dp.ProtocolID, dp.Port))
			continue
		}
		if cp.Kernel != dp.Kernel || cp.ProtocolID != dp.ProtocolID || cp.Port != dp.Port || cp.SNI != dp.SNI || cp.TLSCertDomain != dp.TLSCertDomain || cp.PinnedTag != dp.PinnedTag {
			add("proxies", dp.ID, "update", fmt.Sprintf("%s/%s :%d (sni=%s)", dp.Kernel, dp.ProtocolID, dp.Port, dp.SNI))
		}
	}
}

func DecodeStrictDocument(raw []byte) (Document, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var doc Document
	if err := dec.Decode(&doc); err != nil {
		return Document{}, err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return Document{}, fmt.Errorf("unexpected trailing JSON data")
	}
	return doc, nil
}
