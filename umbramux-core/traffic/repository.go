package traffic

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/store"
)

type IdentityQuery struct {
	InstanceID string `json:"instance_id,omitempty"`
	Search     string `json:"search,omitempty"`
	Status     string `json:"status,omitempty"`
	Protocol   string `json:"protocol,omitempty"`
	Tag        string `json:"tag,omitempty"`
	Page       int    `json:"page,omitempty"`
	PageSize   int    `json:"page_size,omitempty"`
	SortBy     string `json:"sort_by,omitempty"`
	SortDesc   bool   `json:"sort_desc,omitempty"`
}

type IdentityPage struct {
	Items       []model.Identity `json:"items"`
	Total       int              `json:"total"`
	Page        int              `json:"page"`
	PageSize    int              `json:"page_size"`
	TotalPages  int              `json:"total_pages"`
	HasNext     bool             `json:"has_next"`
	NextCursor  string           `json:"next_cursor,omitempty"`
	MaxRevision int64            `json:"max_revision"`
}

type IdentityRepoStats struct {
	Backend     string `json:"backend"`
	Total       int    `json:"total"`
	Active      int    `json:"active"`
	Disabled    int    `json:"disabled"`
	OverQuota   int    `json:"over_quota"`
	Expired     int    `json:"expired"`
	MaxRevision int64  `json:"max_revision"`
}

type DeltaSyncOp struct {
	Op               string                  `json:"op"`
	ID               string                  `json:"id,omitempty"`
	ExternalID       string                  `json:"external_id,omitempty"`
	InstanceID       string                  `json:"instance_id,omitempty"`
	Name             string                  `json:"name,omitempty"`
	Email            string                  `json:"email,omitempty"`
	Protocol         string                  `json:"protocol,omitempty"`
	Credential       string                  `json:"credential,omitempty"`
	Flow             string                  `json:"flow,omitempty"`
	ProtocolBindings []model.IdentityBinding `json:"protocol_bindings,omitempty"`
	QuotaGB          *float64                `json:"quota_gb,omitempty"`
	ResetDay         *int                    `json:"reset_day,omitempty"`
	ExpiryAt         *time.Time              `json:"expiry_at,omitempty"`
	ClearExpiry      bool                    `json:"clear_expiry,omitempty"`
	ExceedAction     string                  `json:"exceed_action,omitempty"`
	Enabled          *bool                   `json:"enabled,omitempty"`
	Tags             []string                `json:"tags,omitempty"`
}

type DeltaSyncRequest struct {
	BatchID string        `json:"batch_id,omitempty"`
	SyncAt  *time.Time    `json:"sync_at,omitempty"`
	Ops     []DeltaSyncOp `json:"ops"`
}

type DeltaSyncReport struct {
	BatchID       string   `json:"batch_id,omitempty"`
	Duplicate     bool     `json:"duplicate,omitempty"`
	Applied       int      `json:"applied"`
	Upserted      int      `json:"upserted"`
	Deleted       int      `json:"deleted"`
	ResetCount    int      `json:"reset_count"`
	Skipped       int      `json:"skipped"`
	Errors        []string `json:"errors,omitempty"`
	MaxRevision   int64    `json:"max_revision"`
	TotalUsers    int      `json:"total_users"`
	SyncedInstIDs []string `json:"synced_instance_ids,omitempty"`
}

type IdentityDeltaFeed struct {
	SinceRevision int64            `json:"since_revision"`
	MaxRevision   int64            `json:"max_revision"`
	Items         []model.Identity `json:"items"`
	DeletedIDs    []string         `json:"deleted_ids,omitempty"`
	HasMore       bool             `json:"has_more"`
}

type IdentityRepository interface {
	Query(q IdentityQuery) IdentityPage
	Get(idOrEmailOrExt string) (model.Identity, bool)
	Upsert(item model.Identity) (model.Identity, error)
	Delete(idOrExt string) (string, string, bool, error)
	AddUsage(id string, upDelta, downDelta int64, eval func(*model.Identity, time.Time), now time.Time) (model.Identity, bool, error)
	ChangesSince(sinceRev int64, limit int) IdentityDeltaFeed
	MarkBatchIfNew(batchID string) bool
	Stats() IdentityRepoStats
}

type deletedTombstone struct {
	ID  string
	Rev int64
}

type StoreIdentityRepository struct {
	store       *store.Store
	mu          sync.RWMutex
	maxRev      int64
	tombstones  []deletedTombstone
	seenBatches map[string]time.Time
	batchOrder  []string
}

func NewStoreIdentityRepository(st *store.Store) *StoreIdentityRepository {
	r := &StoreIdentityRepository{
		store:       st,
		seenBatches: make(map[string]time.Time),
	}
	if st != nil {
		for _, it := range st.ListIdentities("") {
			if it.Revision > r.maxRev {
				r.maxRev = it.Revision
			}
		}
	}
	return r
}

func (r *StoreIdentityRepository) nextRevLocked() int64 {
	r.maxRev++
	return r.maxRev
}

func (r *StoreIdentityRepository) Get(key string) (model.Identity, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.store == nil {
		return model.Identity{}, false
	}
	return r.store.GetIdentity(strings.TrimSpace(key))
}

func (r *StoreIdentityRepository) Upsert(item model.Identity) (model.Identity, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.store == nil {
		return model.Identity{}, fmt.Errorf("identity store unavailable")
	}
	item.Revision = r.nextRevLocked()
	if err := r.store.UpsertIdentity(item); err != nil {
		return model.Identity{}, err
	}
	return item, nil
}

func (r *StoreIdentityRepository) Delete(idOrExt string) (string, string, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.store == nil {
		return "", "", false, fmt.Errorf("identity store unavailable")
	}
	existing, ok := r.store.GetIdentity(strings.TrimSpace(idOrExt))
	if !ok {
		return "", "", false, nil
	}
	if err := r.store.DeleteIdentity(existing.ID); err != nil {
		return "", "", false, err
	}
	rev := r.nextRevLocked()
	r.tombstones = append(r.tombstones, deletedTombstone{ID: existing.ID, Rev: rev})
	if len(r.tombstones) > 4096 {
		r.tombstones = r.tombstones[len(r.tombstones)-4096:]
	}
	return existing.ID, existing.InstanceID, true, nil
}

func (r *StoreIdentityRepository) AddUsage(id string, upDelta, downDelta int64, eval func(*model.Identity, time.Time), now time.Time) (model.Identity, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.store == nil {
		return model.Identity{}, false, fmt.Errorf("identity store unavailable")
	}
	ident, ok := r.store.GetIdentity(id)
	if !ok {
		return model.Identity{}, false, fmt.Errorf("identity %q not found", id)
	}
	if upDelta > 0 {
		ident.UpBytes += upDelta
	}
	if downDelta > 0 {
		ident.DownBytes += downDelta
	}
	prevEnabled := ident.Enabled
	if eval != nil {
		eval(&ident, now)
	}
	ident.Revision = r.nextRevLocked()
	if err := r.store.UpsertIdentity(ident); err != nil {
		return model.Identity{}, false, err
	}
	return ident, prevEnabled && !ident.Enabled, nil
}

func (r *StoreIdentityRepository) MarkBatchIfNew(batchID string) bool {
	b := strings.TrimSpace(batchID)
	if b == "" {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.seenBatches[b]; exists {
		return false
	}
	r.seenBatches[b] = time.Now().UTC()
	r.batchOrder = append(r.batchOrder, b)
	if len(r.batchOrder) > 1024 {
		old := r.batchOrder[0]
		r.batchOrder = r.batchOrder[1:]
		delete(r.seenBatches, old)
	}
	return true
}

func identityMatchesStatus(it model.Identity, status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "all":
		return true
	case "active":
		return it.Enabled && !it.OverQuota && !it.Expired
	case "disabled":
		return !it.Enabled
	case "over_quota":
		return it.OverQuota
	case "expired":
		return it.Expired
	default:
		return true
	}
}

func identityHasTag(it model.Identity, tag string) bool {
	want := strings.ToLower(strings.TrimSpace(tag))
	if want == "" {
		return true
	}
	for _, t := range it.Tags {
		if strings.ToLower(strings.TrimSpace(t)) == want {
			return true
		}
	}
	return false
}

func (r *StoreIdentityRepository) Query(q IdentityQuery) IdentityPage {
	r.mu.RLock()
	maxRev := r.maxRev
	var all []model.Identity
	if r.store != nil {
		all = r.store.ListIdentities(strings.TrimSpace(q.InstanceID))
	}
	r.mu.RUnlock()

	search := strings.ToLower(strings.TrimSpace(q.Search))
	proto := strings.ToLower(strings.TrimSpace(q.Protocol))
	filtered := make([]model.Identity, 0, len(all))
	for _, it := range all {
		if it.Revision > maxRev {
			maxRev = it.Revision
		}
		if proto != "" && !strings.EqualFold(it.Protocol, proto) {
			continue
		}
		if !identityMatchesStatus(it, q.Status) {
			continue
		}
		if !identityHasTag(it, q.Tag) {
			continue
		}
		if search != "" {
			hay := strings.ToLower(it.ID + " " + it.ExternalID + " " + it.Name + " " + it.Email + " " + it.InstanceID + " " + strings.Join(it.Tags, " "))
			if !strings.Contains(hay, search) {
				continue
			}
		}
		filtered = append(filtered, it)
	}

	sortBy := strings.ToLower(strings.TrimSpace(q.SortBy))
	sort.Slice(filtered, func(i, j int) bool {
		a, b := filtered[i], filtered[j]
		var cmp int
		switch sortBy {
		case "name":
			cmp = strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		case "usage":
			ua, ub := a.UpBytes+a.DownBytes, b.UpBytes+b.DownBytes
			if ua < ub {
				cmp = -1
			} else if ua > ub {
				cmp = 1
			}
		case "created_at":
			if a.CreatedAt.Before(b.CreatedAt) {
				cmp = -1
			} else if a.CreatedAt.After(b.CreatedAt) {
				cmp = 1
			}
		case "revision":
			if a.Revision < b.Revision {
				cmp = -1
			} else if a.Revision > b.Revision {
				cmp = 1
			}
		default:
			if a.UpdatedAt.Before(b.UpdatedAt) {
				cmp = -1
			} else if a.UpdatedAt.After(b.UpdatedAt) {
				cmp = 1
			}
		}
		if cmp == 0 {
			return a.ID < b.ID
		}
		if q.SortDesc {
			return cmp > 0
		}
		return cmp < 0
	})

	page := q.Page
	if page < 1 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 500 {
		pageSize = 500
	}
	total := len(filtered)
	totalPages := (total + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	items := filtered[start:end]
	hasNext := end < total
	nextCursor := ""
	if hasNext {
		nextCursor = strconv.Itoa(page + 1)
	}
	return IdentityPage{
		Items:       items,
		Total:       total,
		Page:        page,
		PageSize:    pageSize,
		TotalPages:  totalPages,
		HasNext:     hasNext,
		NextCursor:  nextCursor,
		MaxRevision: maxRev,
	}
}

func (r *StoreIdentityRepository) ChangesSince(sinceRev int64, limit int) IdentityDeltaFeed {
	r.mu.RLock()
	maxRev := r.maxRev
	var all []model.Identity
	if r.store != nil {
		all = r.store.ListIdentities("")
	}
	tombs := append([]deletedTombstone(nil), r.tombstones...)
	r.mu.RUnlock()

	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}

	var changed []model.Identity
	for _, it := range all {
		if it.Revision > maxRev {
			maxRev = it.Revision
		}
		if it.Revision > sinceRev {
			changed = append(changed, it)
		}
	}
	sort.Slice(changed, func(i, j int) bool { return changed[i].Revision < changed[j].Revision })
	hasMore := false
	if len(changed) > limit {
		changed = changed[:limit]
		hasMore = true
	}

	var deleted []string
	seenDel := map[string]bool{}
	for _, t := range tombs {
		if t.Rev > sinceRev && !seenDel[t.ID] {
			seenDel[t.ID] = true
			deleted = append(deleted, t.ID)
		}
	}
	return IdentityDeltaFeed{
		SinceRevision: sinceRev,
		MaxRevision:   maxRev,
		Items:         changed,
		DeletedIDs:    deleted,
		HasMore:       hasMore,
	}
}

func (r *StoreIdentityRepository) Stats() IdentityRepoStats {
	r.mu.RLock()
	maxRev := r.maxRev
	var all []model.Identity
	if r.store != nil {
		all = r.store.ListIdentities("")
	}
	r.mu.RUnlock()

	st := IdentityRepoStats{
		Backend:     "embedded-indexed-store",
		Total:       len(all),
		MaxRevision: maxRev,
	}
	for _, it := range all {
		if it.Revision > st.MaxRevision {
			st.MaxRevision = it.Revision
		}
		if it.OverQuota {
			st.OverQuota++
		}
		if it.Expired {
			st.Expired++
		}
		if it.Enabled {
			st.Active++
		} else {
			st.Disabled++
		}
	}
	return st
}

func (m *Manager) SetRepository(repo IdentityRepository) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.repo = repo
}

func (m *Manager) Repository() IdentityRepository {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.repo == nil {
		m.repo = NewStoreIdentityRepository(m.store)
	}
	return m.repo
}

func (m *Manager) QueryIdentities(q IdentityQuery) IdentityPage {
	return m.Repository().Query(q)
}

func (m *Manager) IdentityRepoStats() IdentityRepoStats {
	return m.Repository().Stats()
}

func (m *Manager) DeltaChangesSince(sinceRev int64, limit int) IdentityDeltaFeed {
	return m.Repository().ChangesSince(sinceRev, limit)
}

func cleanIdentityTags(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(raw))
	for _, t := range raw {
		s := strings.TrimSpace(t)
		if s == "" || seen[strings.ToLower(s)] {
			continue
		}
		seen[strings.ToLower(s)] = true
		out = append(out, s)
	}
	return out
}

func (m *Manager) ApplyDeltaSync(ctx context.Context, req DeltaSyncRequest) DeltaSyncReport {
	repo := m.Repository()
	rep := DeltaSyncReport{BatchID: strings.TrimSpace(req.BatchID)}
	if rep.BatchID != "" && !repo.MarkBatchIfNew(rep.BatchID) {
		st := repo.Stats()
		rep.Duplicate = true
		rep.MaxRevision = st.MaxRevision
		rep.TotalUsers = st.Total
		return rep
	}

	now := time.Now().UTC()
	if req.SyncAt != nil && !req.SyncAt.IsZero() {
		now = req.SyncAt.UTC()
	}
	dirtyInstances := map[string]bool{}

	for idx, op := range req.Ops {
		action := strings.ToLower(strings.TrimSpace(op.Op))
		lookupKey := strings.TrimSpace(op.ID)
		if lookupKey == "" {
			lookupKey = strings.TrimSpace(op.ExternalID)
		}
		if lookupKey == "" {
			lookupKey = strings.TrimSpace(op.Email)
		}

		switch action {
		case "delete":
			if lookupKey == "" {
				rep.Skipped++
				continue
			}
			_, instID, removed, err := repo.Delete(lookupKey)
			if err != nil {
				rep.Errors = append(rep.Errors, fmt.Sprintf("op[%d] delete %q: %v", idx, lookupKey, err))
				continue
			}
			if !removed {
				rep.Skipped++
				continue
			}
			rep.Deleted++
			rep.Applied++
			if instID != "" {
				dirtyInstances[instID] = true
			}

		case "reset_usage":
			if lookupKey == "" {
				rep.Skipped++
				continue
			}
			ident, ok := repo.Get(lookupKey)
			if !ok {
				rep.Skipped++
				continue
			}
			ident.UpBytes = 0
			ident.DownBytes = 0
			ident.OverQuota = false
			ident.LastResetMonth = now.Format("2006-01")
			m.evaluateStatus(&ident, now)
			if _, err := repo.Upsert(ident); err != nil {
				rep.Errors = append(rep.Errors, fmt.Sprintf("op[%d] reset %q: %v", idx, lookupKey, err))
				continue
			}
			rep.ResetCount++
			rep.Applied++
			if ident.InstanceID != "" {
				dirtyInstances[ident.InstanceID] = true
			}

		case "", "upsert":
			var existing model.Identity
			found := false
			if lookupKey != "" {
				existing, found = repo.Get(lookupKey)
			}
			if found {
				if strings.TrimSpace(op.Name) != "" {
					existing.Name = strings.TrimSpace(op.Name)
				}
				if strings.TrimSpace(op.ExternalID) != "" {
					existing.ExternalID = strings.TrimSpace(op.ExternalID)
				}
				if strings.TrimSpace(op.Credential) != "" {
					existing.Credential = strings.TrimSpace(op.Credential)
				}
				if strings.TrimSpace(op.Flow) != "" {
					existing.Flow = strings.TrimSpace(op.Flow)
				}
				if op.ProtocolBindings != nil {
					existing.ProtocolBindings = op.ProtocolBindings
				}
				if op.QuotaGB != nil {
					q := *op.QuotaGB
					if q < 0 {
						q = 0
					}
					existing.QuotaGB = math.Round(q*100) / 100
					existing.QuotaBytes = int64(q * float64(bytesPerGiB))
				}
				if op.ResetDay != nil && *op.ResetDay >= 1 && *op.ResetDay <= 28 {
					existing.ResetDay = *op.ResetDay
				}
				if op.ClearExpiry {
					existing.ExpiryAt = nil
					existing.Expired = false
				} else if op.ExpiryAt != nil {
					t := op.ExpiryAt.UTC()
					existing.ExpiryAt = &t
				}
				if act := strings.ToLower(strings.TrimSpace(op.ExceedAction)); act == "alert" || act == "disable" {
					existing.ExceedAction = act
				}
				if op.Enabled != nil {
					existing.Enabled = *op.Enabled
				}
				if op.Tags != nil {
					existing.Tags = cleanIdentityTags(op.Tags)
				}
				m.evaluateStatus(&existing, now)
				if _, err := repo.Upsert(existing); err != nil {
					rep.Errors = append(rep.Errors, fmt.Sprintf("op[%d] upsert %q: %v", idx, existing.ID, err))
					continue
				}
				rep.Upserted++
				rep.Applied++
				if existing.InstanceID != "" {
					dirtyInstances[existing.InstanceID] = true
				}
				continue
			}

			instID := strings.TrimSpace(op.InstanceID)
			inst, ok := m.store.GetInstance(instID)
			if !ok || !IsBuiltinProxy(inst) {
				rep.Errors = append(rep.Errors, fmt.Sprintf("op[%d] invalid proxy instance_id %q", idx, instID))
				continue
			}
			proto := strings.TrimSpace(op.Protocol)
			if proto == "" {
				proto = m.inferProtocol(inst)
			}
			cred := strings.TrimSpace(op.Credential)
			if cred == "" {
				if proto == "vless" || proto == "vmess" || proto == "tuic" {
					cred = config.RandomUUID()
				} else {
					cred = config.RandomHex(12)
				}
			}
			name := strings.TrimSpace(op.Name)
			if name == "" {
				name = "user-" + config.RandomHex(2)
			}
			email := strings.TrimSpace(op.Email)
			if email == "" {
				email = fmt.Sprintf("%s@%s.umb", sanitizeEmailLocal(name), inst.ID)
			}
			idVal := strings.TrimSpace(op.ID)
			if idVal == "" {
				idVal = "id-" + config.RandomHex(4)
			}
			qGB := 0.0
			if op.QuotaGB != nil && *op.QuotaGB > 0 {
				qGB = math.Round(*op.QuotaGB*100) / 100
			}
			rDay := 1
			if op.ResetDay != nil && *op.ResetDay >= 1 && *op.ResetDay <= 28 {
				rDay = *op.ResetDay
			}
			exceed := strings.ToLower(strings.TrimSpace(op.ExceedAction))
			if exceed != "alert" {
				exceed = "disable"
			}
			enabled := true
			if op.Enabled != nil {
				enabled = *op.Enabled
			}
			ident := model.Identity{
				ID:               idVal,
				ExternalID:       strings.TrimSpace(op.ExternalID),
				InstanceID:       inst.ID,
				Name:             name,
				Email:            email,
				Protocol:         proto,
				Credential:       cred,
				Flow:             strings.TrimSpace(op.Flow),
				ProtocolBindings: op.ProtocolBindings,
				Enabled:          enabled,
				QuotaGB:          qGB,
				QuotaBytes:       int64(qGB * float64(bytesPerGiB)),
				ResetDay:         rDay,
				LastResetMonth:   now.Format("2006-01"),
				ExpiryAt:         op.ExpiryAt,
				ExceedAction:     exceed,
				Tags:             cleanIdentityTags(op.Tags),
				CreatedAt:        now,
				UpdatedAt:        now,
			}
			m.evaluateStatus(&ident, now)
			if _, err := repo.Upsert(ident); err != nil {
				rep.Errors = append(rep.Errors, fmt.Sprintf("op[%d] create %q: %v", idx, ident.ID, err))
				continue
			}
			rep.Upserted++
			rep.Applied++
			dirtyInstances[inst.ID] = true

		default:
			rep.Errors = append(rep.Errors, fmt.Sprintf("op[%d] unsupported op %q", idx, op.Op))
		}
	}

	for instID := range dirtyInstances {
		if inst, ok := m.store.GetInstance(instID); ok {
			_ = m.syncInstanceConfig(ctx, inst)
			rep.SyncedInstIDs = append(rep.SyncedInstIDs, instID)
		}
	}
	sort.Strings(rep.SyncedInstIDs)
	st := repo.Stats()
	rep.MaxRevision = st.MaxRevision
	rep.TotalUsers = st.Total
	return rep
}
