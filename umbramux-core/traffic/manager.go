package traffic

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/escapehatch"
	"github.com/umbramux/umbramux/umbramux-core/exporter"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/store"
)

const bytesPerGiB = int64(1024 * 1024 * 1024)

type CreateIdentityRequest struct {
	InstanceID       string                  `json:"instance_id"`
	ExternalID       string                  `json:"external_id,omitempty"`
	Name             string                  `json:"name"`
	Email            string                  `json:"email,omitempty"`
	Credential       string                  `json:"credential,omitempty"`
	Flow             string                  `json:"flow,omitempty"`
	ProtocolBindings []model.IdentityBinding `json:"protocol_bindings,omitempty"`
	QuotaGB          float64                 `json:"quota_gb"`
	ResetDay         int                     `json:"reset_day"`
	ExpiryAt         *time.Time              `json:"expiry_at,omitempty"`
	ExceedAction     string                  `json:"exceed_action,omitempty"`
	Enabled          *bool                   `json:"enabled,omitempty"`
	Tags             []string                `json:"tags,omitempty"`
}

type UpdateIdentityRequest struct {
	Name             *string                 `json:"name,omitempty"`
	ExternalID       *string                 `json:"external_id,omitempty"`
	ProtocolBindings []model.IdentityBinding `json:"protocol_bindings,omitempty"`
	QuotaGB          *float64                `json:"quota_gb,omitempty"`
	ResetDay         *int                    `json:"reset_day,omitempty"`
	ExpiryAt         *time.Time              `json:"expiry_at,omitempty"`
	ClearExpiry      bool                    `json:"clear_expiry,omitempty"`
	ExceedAction     *string                 `json:"exceed_action,omitempty"`
	Enabled          *bool                   `json:"enabled,omitempty"`
	Tags             []string                `json:"tags,omitempty"`
}

type PollReport struct {
	PolledInstances int       `json:"polled_instances"`
	UpdatedIDs      []string  `json:"updated_identities,omitempty"`
	DisabledIDs     []string  `json:"disabled_identities,omitempty"`
	ResetIDs        []string  `json:"reset_identities,omitempty"`
	PolledAt        time.Time `json:"polled_at"`
}

type Manager struct {
	cfg    *config.Config
	store  *store.Store
	orch   *docker.Orchestrator
	escape *escapehatch.Manager
	repo   IdentityRepository

	mu            sync.Mutex
	lastNetTotals map[string][2]int64
}

func NewManager(cfg *config.Config, st *store.Store, orch *docker.Orchestrator, esc *escapehatch.Manager) *Manager {
	return &Manager{
		cfg:           cfg,
		store:         st,
		orch:          orch,
		escape:        esc,
		repo:          NewStoreIdentityRepository(st),
		lastNetTotals: make(map[string][2]int64),
	}
}

func IsBuiltinProxy(inst model.Instance) bool {
	if inst.SourceType == model.SourceTypeCustomImage || inst.SourceType == model.SourceTypeCustomCompose || inst.Category == model.CategoryCustom {
		return false
	}
	if inst.UISchema == model.UISchemaDockerRaw {
		return false
	}
	return inst.Category == model.CategoryProxy || inst.Category == model.CategoryLegacy
}

func (m *Manager) CreateIdentity(ctx context.Context, req CreateIdentityRequest) (model.Identity, error) {
	inst, ok := m.store.GetInstance(strings.TrimSpace(req.InstanceID))
	if !ok {
		return model.Identity{}, fmt.Errorf("instance %q not found", req.InstanceID)
	}
	if !IsBuiltinProxy(inst) {
		return model.Identity{}, fmt.Errorf("instance %q is an external/non-proxy component (%s); Identity & monthly traffic quotas are exclusively for built-in proxy kernels", inst.ID, inst.UISchema)
	}
	if inst.ManagementMode == model.ModeUnlocked {
		return model.Identity{}, fmt.Errorf("instance %q is unlocked in Escape Hatch; lock it back before managing proxy identities so credentials can be enforced", inst.ID)
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "user-" + config.RandomHex(2)
	}
	proto := m.inferProtocol(inst)

	cred := strings.TrimSpace(req.Credential)
	if cred == "" {
		if proto == "vless" || proto == "vmess" || proto == "tuic" {
			cred = config.RandomUUID()
		} else {
			cred = config.RandomHex(12)
		}
	} else if (proto == "vless" || proto == "vmess") && !config.IsValidUUID(cred) {
		return model.Identity{}, fmt.Errorf("invalid UUID credential %q for %s identity", cred, proto)
	}

	email := strings.TrimSpace(req.Email)
	if email == "" {
		email = fmt.Sprintf("%s@%s.umb", sanitizeEmailLocal(name), inst.ID)
	}
	if _, dup := m.store.GetIdentity(email); dup {
		email = fmt.Sprintf("%s-%s@%s.umb", sanitizeEmailLocal(name), config.RandomHex(2), inst.ID)
	}

	resetDay := req.ResetDay
	if resetDay < 1 || resetDay > 28 {
		resetDay = 1
	}
	exceed := strings.ToLower(strings.TrimSpace(req.ExceedAction))
	if exceed != "alert" {
		exceed = "disable"
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	flow := strings.TrimSpace(req.Flow)
	if flow == "" && proto == "vless" {
		flow = m.inferDefaultFlow(inst)
	}
	quotaGB := req.QuotaGB
	if quotaGB < 0 {
		quotaGB = 0
	}

	now := time.Now().UTC()
	ident := model.Identity{
		ID:               "id-" + config.RandomHex(4),
		ExternalID:       strings.TrimSpace(req.ExternalID),
		InstanceID:       inst.ID,
		Name:             name,
		Email:            email,
		Protocol:         proto,
		Credential:       cred,
		Flow:             flow,
		ProtocolBindings: req.ProtocolBindings,
		Enabled:          enabled,
		QuotaGB:          math.Round(quotaGB*100) / 100,
		QuotaBytes:       int64(quotaGB * float64(bytesPerGiB)),
		ResetDay:         resetDay,
		LastResetMonth:   now.Format("2006-01"),
		ExpiryAt:         req.ExpiryAt,
		ExceedAction:     exceed,
		Tags:             cleanIdentityTags(req.Tags),
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	m.evaluateStatus(&ident, now)
	saved, err := m.Repository().Upsert(ident)
	if err != nil {
		return model.Identity{}, err
	}
	_ = m.syncInstanceConfig(ctx, inst)
	return saved, nil
}

func (m *Manager) UpdateIdentity(ctx context.Context, id string, req UpdateIdentityRequest) (model.Identity, error) {
	ident, ok := m.Repository().Get(id)
	if !ok {
		return model.Identity{}, fmt.Errorf("identity %q not found", id)
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		ident.Name = strings.TrimSpace(*req.Name)
	}
	if req.ExternalID != nil {
		ident.ExternalID = strings.TrimSpace(*req.ExternalID)
	}
	if req.ProtocolBindings != nil {
		ident.ProtocolBindings = req.ProtocolBindings
	}
	if req.Tags != nil {
		ident.Tags = cleanIdentityTags(req.Tags)
	}
	if req.QuotaGB != nil {
		q := *req.QuotaGB
		if q < 0 {
			q = 0
		}
		ident.QuotaGB = math.Round(q*100) / 100
		ident.QuotaBytes = int64(q * float64(bytesPerGiB))
	}
	if req.ResetDay != nil && *req.ResetDay >= 1 && *req.ResetDay <= 28 {
		ident.ResetDay = *req.ResetDay
	}
	if req.ClearExpiry {
		ident.ExpiryAt = nil
		ident.Expired = false
	} else if req.ExpiryAt != nil {
		t := req.ExpiryAt.UTC()
		ident.ExpiryAt = &t
	}
	if req.ExceedAction != nil {
		act := strings.ToLower(strings.TrimSpace(*req.ExceedAction))
		if act == "alert" || act == "disable" {
			ident.ExceedAction = act
		}
	}
	if req.Enabled != nil {
		ident.Enabled = *req.Enabled
	}
	m.evaluateStatus(&ident, time.Now().UTC())
	saved, err := m.Repository().Upsert(ident)
	if err != nil {
		return model.Identity{}, err
	}
	if inst, ok := m.store.GetInstance(saved.InstanceID); ok {
		_ = m.syncInstanceConfig(ctx, inst)
	}
	return saved, nil
}

func (m *Manager) DeleteIdentity(ctx context.Context, id string) error {
	_, instID, removed, err := m.Repository().Delete(id)
	if err != nil {
		return err
	}
	if !removed {
		return fmt.Errorf("identity %q not found", id)
	}
	if inst, ok := m.store.GetInstance(instID); ok {
		_ = m.syncInstanceConfig(ctx, inst)
	}
	return nil
}

func (m *Manager) ResetTraffic(ctx context.Context, id string, archiveMonth string) (model.Identity, error) {
	return m.resetTrafficAt(ctx, id, archiveMonth, time.Now().UTC())
}

func (m *Manager) resetTrafficAt(ctx context.Context, id string, archiveMonth string, resetAt time.Time) (model.Identity, error) {
	ident, ok := m.Repository().Get(id)
	if !ok {
		return model.Identity{}, fmt.Errorf("identity %q not found", id)
	}
	resetAt = resetAt.UTC()
	if archiveMonth == "" {
		archiveMonth = resetAt.Format("2006-01")
	}
	if ident.UpBytes > 0 || ident.DownBytes > 0 {
		ident.History = append(ident.History, model.MonthlyUsage{
			Month:     archiveMonth,
			UpBytes:   ident.UpBytes,
			DownBytes: ident.DownBytes,
		})
		if len(ident.History) > 12 {
			ident.History = ident.History[len(ident.History)-12:]
		}
	}
	wasOver := ident.OverQuota
	ident.UpBytes = 0
	ident.DownBytes = 0
	ident.OverQuota = false
	ident.LastResetMonth = resetAt.Format("2006-01")

	ident.Expired = ident.ExpiryAt != nil && resetAt.After(*ident.ExpiryAt)
	if wasOver && !ident.Expired {
		ident.Enabled = true
	} else if ident.Expired && ident.ExceedAction == "disable" {
		ident.Enabled = false
	}
	saved, err := m.Repository().Upsert(ident)
	if err != nil {
		return model.Identity{}, err
	}
	if inst, ok := m.store.GetInstance(saved.InstanceID); ok {
		_ = m.syncInstanceConfig(ctx, inst)
	}
	return saved, nil
}

func (m *Manager) RecordUsage(ctx context.Context, id string, upDelta, downDelta int64) (model.Identity, bool, error) {
	ident, autoDisabled, err := m.Repository().AddUsage(id, upDelta, downDelta, m.evaluateStatus, time.Now().UTC())
	if err != nil {
		return model.Identity{}, false, err
	}
	if autoDisabled {
		if inst, ok := m.store.GetInstance(ident.InstanceID); ok {
			_ = m.syncInstanceConfig(ctx, inst)
		}
	}
	return ident, autoDisabled, nil
}

func (m *Manager) ProcessMonthlyResets(ctx context.Context, now time.Time) []string {
	now = now.UTC()
	curYM := now.Format("2006-01")
	curDay := now.Day()
	var resetIDs []string

	for _, ident := range m.store.ListIdentities("") {
		rDay := ident.ResetDay
		if rDay < 1 || rDay > 28 {
			rDay = 1
		}
		if ident.LastResetMonth == curYM || curDay < rDay {
			continue
		}
		prevMonth := ident.LastResetMonth
		if prevMonth == "" {
			prevMonth = now.AddDate(0, -1, 0).Format("2006-01")
		}
		if _, err := m.resetTrafficAt(ctx, ident.ID, prevMonth, now); err == nil {
			resetIDs = append(resetIDs, ident.ID)
		}
	}
	return resetIDs
}

func (m *Manager) PollTraffic(ctx context.Context) PollReport {
	now := time.Now().UTC()
	rep := PollReport{
		PolledAt: now,
	}

	for _, inst := range m.store.ListInstances() {
		if !inst.Enabled || !IsBuiltinProxy(inst) {
			continue
		}
		for _, ident := range m.store.ListIdentities(inst.ID) {
			if ident.ExpiryAt != nil && now.After(*ident.ExpiryAt) {
				wasExpired, wasEnabled := ident.Expired, ident.Enabled
				m.evaluateStatus(&ident, now)
				if ident.Expired != wasExpired || ident.Enabled != wasEnabled {
					_, _ = m.Repository().Upsert(ident)
					if wasEnabled && !ident.Enabled {
						rep.DisabledIDs = append(rep.DisabledIDs, ident.ID)
						_ = m.syncInstanceConfig(ctx, inst)
					}
				}
			}
		}
	}

	rep.ResetIDs = m.ProcessMonthlyResets(ctx, now)

	for _, inst := range m.store.ListInstances() {
		if !inst.Enabled || !IsBuiltinProxy(inst) {
			continue
		}
		idents := m.store.ListIdentities(inst.ID)
		if len(idents) == 0 {
			continue
		}
		rep.PolledInstances++

		if inst.Status != model.StatusRunning {
			continue
		}

		if isXrayModule(inst.ModuleID) {
			if deltas, ok := m.pollXrayStats(ctx, inst); ok {
				for email, pair := range deltas {
					if ident, found := m.store.GetIdentity(email); found && ident.InstanceID == inst.ID {
						if pair[0] > 0 || pair[1] > 0 {
							_, dis, err := m.RecordUsage(ctx, ident.ID, pair[0], pair[1])
							if err == nil {
								rep.UpdatedIDs = append(rep.UpdatedIDs, ident.ID)
								if dis {
									rep.DisabledIDs = append(rep.DisabledIDs, ident.ID)
								}
							}
						}
					}
				}
				continue
			}
		}

		if rxDelta, txDelta, ok := m.pollContainerNetDelta(ctx, inst.ID); ok && (rxDelta > 0 || txDelta > 0) {
			effDown := rxDelta / 2
			effUp := txDelta / 2
			var active []model.Identity
			for _, ident := range idents {
				if ident.Enabled {
					active = append(active, ident)
				}
			}
			if len(active) > 0 && (effUp > 0 || effDown > 0) {
				shareUp := effUp / int64(len(active))
				shareDown := effDown / int64(len(active))
				for _, ident := range active {
					_, dis, err := m.RecordUsage(ctx, ident.ID, shareUp, shareDown)
					if err == nil {
						rep.UpdatedIDs = append(rep.UpdatedIDs, ident.ID)
						if dis {
							rep.DisabledIDs = append(rep.DisabledIDs, ident.ID)
						}
					}
				}
			}
		}
	}
	return rep
}

func (m *Manager) IdentityNode(id string) (model.ProxyNode, error) {
	ident, ok := m.store.GetIdentity(id)
	if !ok {
		return model.ProxyNode{}, fmt.Errorf("identity %q not found", id)
	}

	var base *model.ProxyNode
	for _, n := range m.store.ListNodes() {
		if n.InstanceID == ident.InstanceID {
			cp := n
			base = &cp
			break
		}
	}
	node := model.ProxyNode{
		ID:         ident.ID,
		InstanceID: ident.InstanceID,
		Tag:        fmt.Sprintf("%s-%s", ident.InstanceID, ident.Name),
		Protocol:   ident.Protocol,
		Address:    "YOUR_SERVER_IP",
		Port:       443,
		Flow:       ident.Flow,
	}
	if base != nil {
		node = *base
		node.ID = ident.ID
		node.Tag = fmt.Sprintf("%s-%s", base.Tag, ident.Name)
		if ident.Flow != "" {
			node.Flow = ident.Flow
		}
	}
	switch strings.ToLower(node.Protocol) {
	case "vless", "vmess", "tuic":
		node.UUID = ident.Credential
	case "hysteria2", "hy2":
		if m.usesHysteriaUserpass(ident.InstanceID) {
			node.Password = m.uniqueHy2UserKey(ident.InstanceID, ident) + ":" + ident.Credential
		} else {
			node.Password = ident.Credential
		}
	default:
		node.Password = ident.Credential
	}
	return node, nil
}

func (m *Manager) IdentityShareLink(id string) (string, error) {
	n, err := m.IdentityNode(id)
	if err != nil {
		return "", err
	}
	return exporter.ShareLink(n)
}

func (m *Manager) evaluateStatus(ident *model.Identity, now time.Time) {
	total := ident.UpBytes + ident.DownBytes
	ident.OverQuota = ident.QuotaBytes > 0 && total >= ident.QuotaBytes
	ident.Expired = ident.ExpiryAt != nil && now.After(*ident.ExpiryAt)
	if (ident.OverQuota || ident.Expired) && ident.ExceedAction == "disable" {
		ident.Enabled = false
	}
}

func (m *Manager) usesHysteriaUserpass(instanceID string) bool {
	return len(m.store.ListIdentities(instanceID)) > 0
}

func (m *Manager) syncInstanceConfig(ctx context.Context, inst model.Instance) error {
	if inst.ManagementMode == model.ModeUnlocked {
		return nil
	}
	idents := m.store.ListIdentities(inst.ID)
	if isXrayModule(inst.ModuleID) {
		if err := m.syncXrayIdentities(inst, idents); err != nil {
			return err
		}
		if inst.Status == model.StatusRunning {
			_, _ = m.orch.Reload(ctx, inst.ID)
		}
		return nil
	}
	if inst.ModuleID == "sing-box" {
		if err := m.syncSingBoxIdentities(inst, idents); err != nil {
			return err
		}
		if inst.Status == model.StatusRunning {
			_, _ = m.orch.Reload(ctx, inst.ID)
		}
		return nil
	}
	if inst.ModuleID == "hysteria2" {
		if err := m.syncHysteria2Identities(inst, idents); err != nil {
			return err
		}
		if inst.Status == model.StatusRunning {
			_, _ = m.orch.Reload(ctx, inst.ID)
		}
		return nil
	}
	return nil
}

func (m *Manager) syncXrayIdentities(inst model.Instance, idents []model.Identity) error {
	cfgPath := filepath.Join(m.orch.InstanceDir(inst.ID), "config.json")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return err
	}

	if _, ok := doc["stats"]; !ok {
		doc["stats"] = map[string]any{}
	}
	if _, ok := doc["api"]; !ok {
		doc["api"] = map[string]any{
			"tag":      "api",
			"services": []string{"StatsService"},
		}
	}
	if _, ok := doc["policy"]; !ok {
		doc["policy"] = map[string]any{
			"levels": map[string]any{
				"0": map[string]any{
					"statsUserUplink":   true,
					"statsUserDownlink": true,
				},
			},
			"system": map[string]any{
				"statsInboundUplink":   true,
				"statsInboundDownlink": true,
			},
		}
	}

	inbounds, _ := doc["inbounds"].([]any)
	hasAPIIn := false
	for _, inb := range inbounds {
		if im, ok := inb.(map[string]any); ok && fmt.Sprint(im["tag"]) == "api-in" {
			hasAPIIn = true
			break
		}
	}
	if !hasAPIIn {
		inbounds = append(inbounds, map[string]any{
			"tag":      "api-in",
			"listen":   "127.0.0.1",
			"port":     10085,
			"protocol": "dokodemo-door",
			"settings": map[string]any{"address": "127.0.0.1"},
		})
	}

	routing, _ := doc["routing"].(map[string]any)
	if routing == nil {
		routing = map[string]any{"domainStrategy": "IPIfNonMatch"}
	}
	rules, _ := routing["rules"].([]any)
	hasAPIRule := false
	for _, r := range rules {
		if rm, ok := r.(map[string]any); ok && fmt.Sprint(rm["outboundTag"]) == "api" {
			hasAPIRule = true
			break
		}
	}
	if !hasAPIRule {
		rules = append([]any{
			map[string]any{"type": "field", "inboundTag": []string{"api-in"}, "outboundTag": "api"},
		}, rules...)
		routing["rules"] = rules
		doc["routing"] = routing
	}

	baseNodes := m.baseNodesForInstance(inst.ID)
	for _, inb := range inbounds {
		im, ok := inb.(map[string]any)
		if !ok || fmt.Sprint(im["tag"]) == "api-in" {
			continue
		}
		proto := strings.ToLower(fmt.Sprint(im["protocol"]))
		if proto != "vless" && proto != "vmess" && proto != "trojan" {
			continue
		}
		clients := make([]map[string]any, 0, len(idents)+len(baseNodes))
		seenCred := map[string]bool{}
		for _, id := range idents {
			seenCred[id.Credential] = true
			if !id.Enabled {
				continue
			}
			var c map[string]any
			if proto == "trojan" {
				c = map[string]any{"password": id.Credential, "email": id.Email, "level": 0}
			} else {
				c = map[string]any{"id": id.Credential, "email": id.Email, "level": 0}
				if id.Flow != "" && proto == "vless" {
					c["flow"] = id.Flow
				}
			}
			clients = append(clients, c)
		}
		for _, bn := range baseNodes {
			cred := bn.UUID
			if proto == "trojan" {
				cred = bn.Password
			}
			if cred == "" || seenCred[cred] {
				continue
			}
			seenCred[cred] = true
			var c map[string]any
			if proto == "trojan" {
				c = map[string]any{"password": cred, "email": bn.ID + "@base.umb", "level": 0}
			} else {
				c = map[string]any{"id": cred, "email": bn.ID + "@base.umb", "level": 0}
				if bn.Flow != "" && proto == "vless" {
					c["flow"] = bn.Flow
				}
			}
			clients = append(clients, c)
		}
		settings, _ := im["settings"].(map[string]any)
		if settings == nil {
			settings = map[string]any{}
		}
		settings["clients"] = clients
		im["settings"] = settings
		break
	}
	doc["inbounds"] = inbounds

	pretty, _ := json.MarshalIndent(doc, "", "  ")
	_, err = m.escape.WriteFile(inst.ID, "config.json", string(pretty)+"\n", "sync proxy identities & stats", true)
	return err
}

func (m *Manager) syncSingBoxIdentities(inst model.Instance, idents []model.Identity) error {
	cfgPath := filepath.Join(m.orch.InstanceDir(inst.ID), "config.json")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return err
	}
	baseNodes := m.baseNodesForInstance(inst.ID)
	users := make([]map[string]any, 0, len(idents)+len(baseNodes))
	seenCred := map[string]bool{}
	for _, id := range idents {
		seenCred[id.Credential] = true
		if !id.Enabled {
			continue
		}
		u := map[string]any{"name": id.Email, "uuid": id.Credential}
		if id.Flow != "" {
			u["flow"] = id.Flow
		}
		users = append(users, u)
	}
	for _, bn := range baseNodes {
		if bn.UUID == "" || seenCred[bn.UUID] {
			continue
		}
		seenCred[bn.UUID] = true
		u := map[string]any{"name": bn.ID + "@base.umb", "uuid": bn.UUID}
		if bn.Flow != "" {
			u["flow"] = bn.Flow
		}
		users = append(users, u)
	}
	inbounds, _ := doc["inbounds"].([]any)
	for _, inb := range inbounds {
		if im, ok := inb.(map[string]any); ok {
			t := strings.ToLower(fmt.Sprint(im["type"]))
			if t == "vless" || t == "vmess" {
				im["users"] = users
			}
		}
	}
	pretty, _ := json.MarshalIndent(doc, "", "  ")
	_, err = m.escape.WriteFile(inst.ID, "config.json", string(pretty)+"\n", "sync sing-box identities", true)
	return err
}

func (m *Manager) syncHysteria2Identities(inst model.Instance, idents []model.Identity) error {
	cfgPath := filepath.Join(m.orch.InstanceDir(inst.ID), "config.yaml")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return err
	}
	var authLines strings.Builder
	if len(idents) == 0 {

		basePass := ""
		for _, bn := range m.baseNodesForInstance(inst.ID) {
			if bn.Password != "" {
				basePass = bn.Password
				break
			}
		}
		if basePass == "" {
			basePass = config.RandomHex(16)
		}
		authLines.WriteString(fmt.Sprintf("auth:\n  type: password\n  password: %q\n", basePass))
	} else {

		authLines.WriteString("auth:\n  type: userpass\n  userpass:\n")
		count := 0
		for _, id := range idents {
			if !id.Enabled {
				continue
			}
			authLines.WriteString(fmt.Sprintf("    %q: %q\n", m.uniqueHy2UserKey(inst.ID, id), id.Credential))
			count++
		}
		if count == 0 {

			authLines.WriteString(fmt.Sprintf("    \"_locked\": %q\n", config.RandomHex(16)))
		}
	}

	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	var out []string
	inAuth := false
	replaced := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		isTop := len(line) > 0 && line[0] != ' ' && line[0] != '\t' && !strings.HasPrefix(trimmed, "#")
		if isTop && strings.HasPrefix(trimmed, "auth:") {
			inAuth = true
			replaced = true
			out = append(out, strings.TrimRight(authLines.String(), "\n"))
			continue
		}
		if inAuth {
			if isTop {
				inAuth = false
			} else {
				continue
			}
		}
		out = append(out, line)
	}
	if !replaced {
		out = append(out, strings.TrimRight(authLines.String(), "\n"))
	}
	_, err = m.escape.WriteFile(inst.ID, "config.yaml", strings.Join(out, "\n")+"\n", "sync hysteria2 userpass identities", true)
	return err
}

func (m *Manager) pollXrayStats(ctx context.Context, inst model.Instance) (map[string][2]int64, bool) {
	out, err := m.orch.Runner().Run(ctx, "", m.cfg.GetDockerBin(), "exec", "umbramux-"+inst.ID, "xray", "api", "statsquery", "--server=127.0.0.1:10085", "-reset")
	if err != nil || strings.TrimSpace(out) == "" {
		return nil, false
	}
	var payload struct {
		Stat []struct {
			Name  string `json:"name"`
			Value any    `json:"value"`
		} `json:"stat"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		return nil, false
	}
	res := make(map[string][2]int64)
	for _, item := range payload.Stat {

		parts := strings.Split(item.Name, ">>>")
		if len(parts) != 4 || parts[0] != "user" || parts[2] != "traffic" {
			continue
		}
		email := parts[1]
		val := parseAnyInt64(item.Value)
		pair := res[email]
		if parts[3] == "uplink" {
			pair[0] += val
		} else if parts[3] == "downlink" {
			pair[1] += val
		}
		res[email] = pair
	}
	return res, true
}

func (m *Manager) pollContainerNetDelta(ctx context.Context, instanceID string) (rxDelta, txDelta int64, ok bool) {
	out, err := m.orch.Runner().Run(ctx, "", m.cfg.GetDockerBin(), "stats", "--no-stream", "--format", "{{.NetIO}}", "umbramux-"+instanceID)
	if err != nil {
		return 0, 0, false
	}
	line := strings.TrimSpace(out)
	rxStr, txStr, found := strings.Cut(line, "/")
	if !found {
		return 0, 0, false
	}
	rx := parseHumanBytes(rxStr)
	tx := parseHumanBytes(txStr)
	if rx < 0 || tx < 0 {
		return 0, 0, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	prev, seen := m.lastNetTotals[instanceID]
	m.lastNetTotals[instanceID] = [2]int64{rx, tx}
	if !seen {
		return 0, 0, true
	}
	if rx >= prev[0] {
		rxDelta = rx - prev[0]
	}
	if tx >= prev[1] {
		txDelta = tx - prev[1]
	}
	return rxDelta, txDelta, true
}

func (m *Manager) inferProtocol(inst model.Instance) string {
	for _, n := range m.store.ListNodes() {
		if n.InstanceID == inst.ID && n.Protocol != "" {
			return strings.ToLower(n.Protocol)
		}
	}
	switch inst.ModuleID {
	case "hysteria2":
		return "hysteria2"
	case "shadowsocks-rust":
		return "shadowsocks"
	case "tuic":
		return "tuic"
	case "wireguard":
		return "wireguard"
	case "v2ray-v4", "v2ray-v5":
		return "vmess"
	default:
		return "vless"
	}
}

func (m *Manager) inferDefaultFlow(inst model.Instance) string {
	for _, n := range m.store.ListNodes() {
		if n.InstanceID == inst.ID && n.Flow != "" {
			return n.Flow
		}
	}
	if isXrayModule(inst.ModuleID) {
		return "xtls-rprx-vision"
	}
	return ""
}

func isXrayModule(mod string) bool {
	return mod == "xray" || mod == "xray-prepqc" || mod == "xray-pqc" || mod == "xray-1x"
}

func (m *Manager) baseNodesForInstance(instanceID string) []model.ProxyNode {
	var out []model.ProxyNode
	for _, n := range m.store.ListNodes() {
		if n.InstanceID == instanceID {
			out = append(out, n)
		}
	}
	return out
}

func (m *Manager) uniqueHy2UserKey(instanceID string, target model.Identity) string {
	base := hy2UserKey(target)
	hasEarlierDuplicate := false
	for _, other := range m.store.ListIdentities(instanceID) {
		if other.ID == target.ID || hy2UserKey(other) != base {
			continue
		}
		if other.CreatedAt.Before(target.CreatedAt) || (other.CreatedAt.Equal(target.CreatedAt) && other.ID < target.ID) {
			hasEarlierDuplicate = true
			break
		}
	}
	if !hasEarlierDuplicate {
		return base
	}
	suffix := strings.TrimPrefix(target.ID, "id-")
	if len(suffix) > 4 {
		suffix = suffix[:4]
	}
	return base + "_" + suffix
}

func hy2UserKey(ident model.Identity) string {
	s := strings.Map(func(r rune) rune {
		if r == ':' || r == '@' || r == '/' || r == '?' || r == '#' || r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			return '_'
		}
		return r
	}, strings.TrimSpace(ident.Name))
	if s == "" {
		return ident.ID
	}
	return s
}

func sanitizeEmailLocal(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "user"
	}
	return b.String()
}

func parseAnyInt64(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case int64:
		return x
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n
	default:
		return 0
	}
}

func parseHumanBytes(raw string) int64 {
	s := strings.TrimSpace(raw)
	if s == "" {
		return -1
	}
	var numPart, unitPart string
	for i, r := range s {
		if (r >= '0' && r <= '9') || r == '.' {
			numPart = s[:i+1]
			unitPart = strings.TrimSpace(s[i+1:])
		} else {
			break
		}
	}
	val, err := strconv.ParseFloat(numPart, 64)
	if err != nil {
		return -1
	}
	switch strings.ToUpper(unitPart) {
	case "B", "":
		return int64(val)
	case "KB", "KIB":
		return int64(val * 1024)
	case "MB", "MIB":
		return int64(val * 1024 * 1024)
	case "GB", "GIB":
		return int64(val * 1024 * 1024 * 1024)
	case "TB", "TIB":
		return int64(val * 1024 * 1024 * 1024 * 1024)
	default:
		return int64(val)
	}
}
