package recipes

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

var (
	diskCertSubdirRe = regexp.MustCompile(`/etc/umbramux/certs/([^/\s"']+)/`)
	diskPrivKeyRe    = regexp.MustCompile(`"(?:privateKey|private_key)"\s*:\s*"([^"]+)"`)
	diskObfsPassRe   = regexp.MustCompile(`salamander:\s*\r?\n\s*password:\s*"?([^"\r\n]+)"?`)
)

func cloneProxyBuildRequest(req model.ProxyBuildRequest) *model.ProxyBuildRequest {
	raw, err := json.Marshal(req)
	if err != nil {
		cp := req
		return &cp
	}
	var out model.ProxyBuildRequest
	if err := json.Unmarshal(raw, &out); err != nil {
		cp := req
		return &cp
	}
	return &out
}

func (e *Engine) saveResultProxyConfig(req model.ProxyBuildRequest, res *DeployResult) {
	if res == nil || len(res.Instances) == 0 {
		return
	}
	for i := range res.Instances {
		inst := res.Instances[i]
		cp := cloneProxyBuildRequest(req)
		if cp.NodeName == "" {
			cp.NodeName = inst.Name
		}
		if cp.PinnedTag == "" {
			cp.PinnedTag = inst.PinnedTag
		}
		if len(res.Nodes) > 0 {
			n := res.Nodes[0]
			if cp.Port <= 0 && n.Port > 0 {
				cp.Port = n.Port
			}
			if cp.Domain == "" && n.Address != "" {
				cp.Domain = n.Address
			}
			if cp.SNI == "" && n.SNI != "" {
				cp.SNI = n.SNI
			}
			if cp.Params == nil {
				cp.Params = map[string]any{}
			}
			if cp.SNI != "" && cp.Params["sni"] == nil {
				cp.Params["sni"] = cp.SNI
			}
			if n.UUID != "" && cp.Params["custom_uuid"] == nil {
				cp.Params["custom_uuid"] = n.UUID
			}
			if n.Password != "" && cp.Params["custom_password"] == nil {
				cp.Params["custom_password"] = n.Password
			}
			if n.ShortID != "" && cp.Params["short_id"] == nil {
				cp.Params["short_id"] = n.ShortID
			}
			if n.Extra != nil {
				if u := strings.TrimSpace(n.Extra["username"]); u != "" && cp.Params["username"] == nil {
					cp.Params["username"] = u
				}
				if pr := strings.TrimSpace(n.Extra["probe_resistance"]); pr != "" && cp.Params["probe_resistance"] == nil {
					cp.Params["probe_resistance"] = pr
				}
			}
		}
		inst.ProxyConfig = cp
		_ = e.store.UpsertInstance(inst)
		res.Instances[i] = inst
	}
}

func (e *Engine) GetInstanceProxyConfig(instanceID string) (model.ProxyBuildRequest, error) {
	inst, ok := e.store.GetInstance(instanceID)
	if !ok {
		return model.ProxyBuildRequest{}, fmt.Errorf("instance %q not found", instanceID)
	}
	if inst.ProxyConfig != nil {
		cp := *cloneProxyBuildRequest(*inst.ProxyConfig)
		if cp.Kernel == "" {
			cp.Kernel = inst.ModuleID
		}
		if cp.NodeName == "" {
			cp.NodeName = inst.Name
		}
		if cp.PinnedTag == "" {
			cp.PinnedTag = inst.PinnedTag
		}
		return cp, nil
	}
	req := model.ProxyBuildRequest{
		Kernel:    inst.ModuleID,
		NodeName:  inst.Name,
		PinnedTag: inst.PinnedTag,
		Params:    map[string]any{},
	}
	for _, n := range e.store.ListNodes() {
		if n.InstanceID == inst.ID {
			req.Domain = n.Address
			req.Port = n.Port
			req.Network = n.Network
			req.SNI = n.SNI
			req.Path = n.Path
			req.Fingerprint = n.Fingerprint
			req.CustomUUID = n.UUID
			req.CustomPassword = n.Password
			req.Method = n.Method
			if n.Protocol == "vless" && n.Security == "reality" {
				req.ProtocolID = "vless-reality"
			} else if n.Protocol == "vless" {
				req.ProtocolID = "vless-tls"
			} else if n.Protocol == "naive" {
				req.ProtocolID = "naive-https"
			} else {
				req.ProtocolID = n.Protocol
			}
			if n.SNI != "" {
				req.Params["sni"] = n.SNI
			}
			if n.UUID != "" {
				req.Params["custom_uuid"] = n.UUID
			}
			if n.Password != "" {
				req.Params["custom_password"] = n.Password
			}
			if n.ShortID != "" {
				req.Params["short_id"] = n.ShortID
			}
			if n.Network != "" {
				req.Params["network"] = n.Network
			}
			if n.Path != "" {
				req.Params["path"] = n.Path
			}
			if n.Extra != nil {
				for k, v := range n.Extra {
					if v != "" {
						req.Params[k] = v
					}
				}
			}
			break
		}
	}
	return req, nil
}

func extractDiskMaterial(oldText string) (privKey, certSubdir, obfsPass string) {
	if m := diskPrivKeyRe.FindStringSubmatch(oldText); len(m) == 2 && !strings.HasPrefix(m[1], "<auto-") {
		privKey = strings.TrimSpace(m[1])
	}
	if m := diskCertSubdirRe.FindStringSubmatch(oldText); len(m) == 2 && m[1] != "<cert>" {
		certSubdir = strings.TrimSpace(m[1])
	}
	if m := diskObfsPassRe.FindStringSubmatch(oldText); len(m) == 2 && !strings.HasPrefix(m[1], "<auto-") {
		obfsPass = strings.TrimSpace(m[1])
	}
	return
}

func parseEnvLines(text string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out
}

func (e *Engine) UpdateInstanceProxyConfig(ctx context.Context, instanceID string, req model.ProxyBuildRequest, autoReload bool) (DeployResult, error) {
	inst, ok := e.store.GetInstance(instanceID)
	if !ok {
		return DeployResult{}, fmt.Errorf("instance %q not found", instanceID)
	}
	if req.Kernel == "" {
		req.Kernel = inst.ModuleID
	}
	if !strings.EqualFold(strings.TrimSpace(req.Kernel), strings.TrimSpace(inst.ModuleID)) {
		return DeployResult{}, fmt.Errorf("cannot change container kernel from %q to %q in-place (create a new instance instead)", inst.ModuleID, req.Kernel)
	}
	if req.Port < 0 || req.Port > 65535 {
		return DeployResult{}, fmt.Errorf("invalid port %d (expected 0..65535)", req.Port)
	}
	ad, kernelSpec, protoSpec, err := e.lookupProxyAdapter(req.Kernel, req.ProtocolID)
	if err != nil {
		return DeployResult{}, err
	}
	if req.Params == nil {
		req.Params = map[string]any{}
	}

	var existingNode *model.ProxyNode
	for _, n := range e.store.ListNodes() {
		if n.InstanceID == inst.ID {
			cp := n
			existingNode = &cp
			break
		}
	}

	if inst.ProxyConfig != nil && inst.ProxyConfig.Params != nil {
		for _, secretKey := range []string{"custom_uuid", "custom_password", "username", "probe_resistance", "obfs_password", "short_id"} {
			if paramStr(req, secretKey, "") == "" {
				if prev := strings.TrimSpace(fmt.Sprintf("%v", inst.ProxyConfig.Params[secretKey])); prev != "" && prev != "<nil>" {
					req.Params[secretKey] = prev
				}
			}
		}
	}
	if existingNode != nil {
		if paramStr(req, "custom_uuid", req.CustomUUID) == "" && existingNode.UUID != "" {
			req.Params["custom_uuid"] = existingNode.UUID
		}
		if paramStr(req, "custom_password", req.CustomPassword) == "" && existingNode.Password != "" {
			req.Params["custom_password"] = existingNode.Password
		}
		if paramStr(req, "short_id", "") == "" && existingNode.ShortID != "" {
			req.Params["short_id"] = existingNode.ShortID
		}
		if existingNode.Extra != nil {
			if paramStr(req, "username", "") == "" && existingNode.Extra["username"] != "" {
				req.Params["username"] = existingNode.Extra["username"]
			}
			if paramStr(req, "probe_resistance", "") == "" && existingNode.Extra["probe_resistance"] != "" {
				req.Params["probe_resistance"] = existingNode.Extra["probe_resistance"]
			}
		}
	}
	if req.CustomUUID == "" {
		req.CustomUUID = paramStr(req, "custom_uuid", "")
	}
	if req.CustomPassword == "" {
		req.CustomPassword = paramStr(req, "custom_password", "")
	}
	if protoSpec.SupportsUUID && req.CustomUUID == "" {
		u, uErr := resolveUUID("")
		if uErr != nil {
			return DeployResult{}, uErr
		}
		req.CustomUUID = u
		req.Params["custom_uuid"] = u
	}
	if protoSpec.SupportsPassword && req.CustomPassword == "" {
		pw := config.RandomHex(12)
		req.CustomPassword = pw
		req.Params["custom_password"] = pw
	}
	if inst.ManagementMode != model.ModeUnlocked {
		if err := ValidateProxyParamsStrict(req.Kernel, protoSpec.ID, req.Params); err != nil {
			return DeployResult{}, err
		}
	}
	if err := ad.Validate(req, protoSpec); err != nil {
		return DeployResult{}, err
	}

	prev, err := ad.Preview(e, req, protoSpec)
	if err != nil {
		return DeployResult{}, err
	}
	instDir := e.orch.InstanceDir(inst.ID)
	if err := os.MkdirAll(instDir, 0o755); err != nil {
		return DeployResult{}, err
	}
	cfgPath := filepath.Join(instDir, prev.ConfigFile)
	oldText := ""
	if oldBytes, rErr := os.ReadFile(cfgPath); rErr == nil && len(oldBytes) > 0 {
		oldText = string(oldBytes)
		_ = e.store.AddSnapshot(model.Snapshot{
			ID:         "snap-" + config.RandomHex(4),
			InstanceID: inst.ID,
			Note:       "auto-backup before config edit",
			Files:      map[string]string{prev.ConfigFile: oldText},
			CreatedAt:  time.Now().UTC(),
		})
	}

	diskPriv, diskCertSubdir, diskObfs := extractDiskMaterial(oldText)
	content := prev.ConfigContent
	newPubKey := ""
	if strings.Contains(content, "<auto-x25519-privkey>") {
		priv := diskPriv
		if priv == "" {
			genPriv, genPub, kErr := GenerateX25519KeyPair()
			if kErr != nil {
				return DeployResult{}, fmt.Errorf("generate x25519 keypair: %w", kErr)
			}
			priv = genPriv
			newPubKey = genPub
		}
		content = strings.ReplaceAll(content, "<auto-x25519-privkey>", priv)
	}
	if strings.Contains(content, "<auto-obfs>") {
		ob := paramStr(req, "obfs_password", req.ObfsPassword)
		if ob == "" {
			ob = diskObfs
		}
		if ob == "" {
			ob = config.RandomHex(8)
		}
		req.ObfsPassword = ob
		req.Params["obfs_password"] = ob
		content = strings.ReplaceAll(content, "<auto-obfs>", ob)
	}
	if strings.Contains(content, "<auto-generated-secret>") {
		pw := req.CustomPassword
		if pw == "" {
			pw = config.RandomHex(12)
			req.CustomPassword = pw
			req.Params["custom_password"] = pw
		}
		content = strings.ReplaceAll(content, "<auto-generated-secret>", pw)
	}
	if strings.Contains(content, "/etc/umbramux/certs/<cert>/") {
		certSubdir := diskCertSubdir
		sni := paramStr(req, "sni", req.SNI)
		sharedHost := paramStr(req, "shared_cert_host", req.SharedCertHost)
		if sharedHost != "" || certSubdir == "" {
			if dirName, resolvedHost, _, _, cErr := e.resolveHY2Cert(sharedHost, sni, req.Domain); cErr == nil && dirName != "" {
				certSubdir = dirName
				if resolvedHost != "" {
					inst.TLSCertDomain = resolvedHost
				}
			}
		}
		if certSubdir == "" {
			certSubdir = "default"
		}
		content = strings.ReplaceAll(content, "/etc/umbramux/certs/<cert>/", "/etc/umbramux/certs/"+certSubdir+"/")
	}
	if strings.Contains(content, "<auto-") || strings.Contains(content, "/<cert>/") {
		return DeployResult{}, fmt.Errorf("refusing to write live config containing unresolved preview placeholders")
	}

	if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
		return DeployResult{}, err
	}

	if prev.ConfigFile == ".env" {
		if inst.Env == nil {
			inst.Env = map[string]string{}
		}
		for k, v := range parseEnvLines(content) {
			inst.Env[k] = v
		}
	}

	portChanged := false
	if req.Port > 0 && len(inst.Ports) > 0 && inst.Ports[0].HostPort != req.Port {
		portChanged = true
	}

	cp := cloneProxyBuildRequest(req)
	cp.NodeName = inst.Name
	if cp.PinnedTag == "" {
		cp.PinnedTag = inst.PinnedTag
	}
	inst.PinnedTag = cp.PinnedTag
	inst.ProxyConfig = cp
	inst.UpdatedAt = time.Now().UTC()
	if err := e.store.UpsertInstance(inst); err != nil {
		return DeployResult{}, err
	}

	var updatedNodes []model.ProxyNode
	for _, n := range e.store.ListNodes() {
		if n.InstanceID == inst.ID {
			if req.Port > 0 {
				n.Port = req.Port
			}
			if s := paramStr(req, "sni", req.SNI); s != "" {
				n.SNI = s
			}
			if d := strings.TrimSpace(req.Domain); d != "" {
				n.Address = d
			}
			if netw := paramStr(req, "network", req.Network); netw != "" {
				n.Network = netw
			}
			if p := paramStr(req, "path", req.Path); p != "" {
				n.Path = p
			}
			if u := paramStr(req, "custom_uuid", req.CustomUUID); u != "" {
				n.UUID = u
			}
			if pw := paramStr(req, "custom_password", req.CustomPassword); pw != "" {
				n.Password = pw
			}
			if newPubKey != "" {
				n.PublicKey = newPubKey
			}
			if sid := paramStr(req, "short_id", ""); sid != "" {
				n.ShortID = strings.Split(sid, ",")[0]
			}
			if n.Extra == nil {
				n.Extra = map[string]string{}
			}
			if un := paramStr(req, "username", ""); un != "" {
				n.Extra["username"] = sanitizeCaddyToken(un)
			}
			if pr := paramStr(req, "probe_resistance", ""); pr != "" {
				n.Extra["probe_resistance"] = sanitizeCaddyToken(pr)
			}
			if _, ok := req.Params["padding"]; ok {
				if paramBool(req, "padding", true) {
					n.Extra["padding"] = "1"
				} else {
					n.Extra["padding"] = "0"
				}
			}
			_ = e.store.UpsertNode(n)
			updatedNodes = append(updatedNodes, n)
		}
	}

	stages := []StageReport{
		{Stage: "edit-config", Status: "done", Message: fmt.Sprintf("Updated managed config %s for %s", prev.ConfigFile, inst.ID)},
	}
	if portChanged {
		stages = append(stages, StageReport{Stage: "port-notice", Status: "warn", Message: fmt.Sprintf("Host port changed to %d; stop and restart/recreate container to apply Docker port mappings.", req.Port)})
	}
	res := DeployResult{
		RecipeID:   fmt.Sprintf("edit:%s:%s", kernelSpec.ID, protoSpec.ID),
		Instances:  []model.Instance{inst},
		Nodes:      updatedNodes,
		DeployedAt: time.Now().UTC(),
		Stages:     stages,
	}
	if autoReload {
		if _, err := e.orch.Reload(ctx, inst.ID); err != nil {
			res.Stages = append(res.Stages, StageReport{Stage: "reload", Status: "warn", Message: err.Error()})
		} else {
			res.Stages = append(res.Stages, StageReport{Stage: "reload", Status: "done", Message: "Reloaded instance " + inst.ID})
		}
	}
	return res, nil
}
