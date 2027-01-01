package store

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

type Store struct {
	mu          sync.Mutex
	filePath    string
	lastInfo    os.FileInfo
	lastModTime time.Time
	lastSize    int64
	state       model.State
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create store dir: %w", err)
	}
	fp := filepath.Join(dataDir, "state.json")
	s := &Store{filePath: fp}
	if _, err := os.Stat(fp); os.IsNotExist(err) {
		s.state = defaultState()
		if saveErr := s.withWriteLock(func() error {
			return s.saveLocked()
		}); saveErr != nil {
			return nil, saveErr
		}
		return s, nil
	}
	if err := s.loadFromDiskLocked(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) loadFromDiskLocked() error {
	info, err := os.Stat(s.filePath)
	if err != nil {
		return fmt.Errorf("stat state.json: %w", err)
	}
	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		return fmt.Errorf("read state.json: %w", err)
	}
	var st model.State
	if err := json.Unmarshal(raw, &st); err != nil {
		return fmt.Errorf("parse state.json: %w", err)
	}
	if len(st.Servers) == 0 {
		st.Servers = defaultState().Servers
	}
	for i := range st.PortPolicies {
		st.PortPolicies[i] = model.NormalizePortPolicy(st.PortPolicies[i])
	}
	s.state = st
	s.lastInfo = info
	s.lastModTime = info.ModTime()
	s.lastSize = info.Size()
	return nil
}

func (s *Store) reloadIfChangedLocked() {
	info, err := os.Stat(s.filePath)
	if err != nil {
		return
	}
	same := s.lastInfo != nil && os.SameFile(s.lastInfo, info)
	if !same || !info.ModTime().Equal(s.lastModTime) || info.Size() != s.lastSize {
		_ = s.loadFromDiskLocked()
	}
}

func (s *Store) ForceReload() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadFromDiskLocked()
}

func (s *Store) withWriteLock(fn func() error) error {
	lockPath := s.filePath + ".lock"
	deadline := time.Now().Add(3 * time.Second)
	acquired := false
	for time.Now().Before(deadline) {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = fmt.Fprintf(f, "%d\n", os.Getpid())
			_ = f.Close()
			acquired = true
			break
		}

		if info, sErr := os.Stat(lockPath); sErr == nil && time.Since(info.ModTime()) > 10*time.Second {
			_ = os.Remove(lockPath)
			continue
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !acquired {
		return fmt.Errorf("timeout acquiring state.json write lock (%s)", lockPath)
	}
	defer os.Remove(lockPath)

	if err := s.loadFromDiskLocked(); err != nil && !os.IsNotExist(err) {

		if _, statErr := os.Stat(s.filePath); !os.IsNotExist(statErr) {
			return err
		}
	}
	return fn()
}

func defaultState() model.State {
	now := time.Now().UTC()
	host, _ := os.Hostname()
	if host == "" {
		host = "localhost"
	}
	return model.State{
		Version: config.Version,
		Servers: []model.ServerNode{
			{
				ID:         "local",
				Name:       host,
				Host:       "127.0.0.1",
				IsLocal:    true,
				DockerHost: "unix:///var/run/docker.sock",
				Healthy:    true,
				UpdatedAt:  now,
			},
		},
		Instances:      []model.Instance{},
		SNIRoutes:      []model.SNIRoute{},
		PortPolicies:   []model.PortPolicy{},
		PortHopping:    []model.PortHoppingRule{},
		PortGateway:    model.PortGatewayConfig{Mode: "managed"},
		MidNginxRoutes: []model.MidNginxRoute{},
		Certificates:   []model.Certificate{},
		Nodes:          []model.ProxyNode{},
		Identities:     []model.Identity{},
		Snapshots:      []model.Snapshot{},
		UpdatedAt:      now,
	}
}

func cloneInstance(in model.Instance) model.Instance {
	cp := in
	if in.Deprecations != nil {
		cp.Deprecations = append([]model.DeprecationWarning(nil), in.Deprecations...)
	}
	if in.Command != nil {
		cp.Command = append([]string(nil), in.Command...)
	}
	if in.Ports != nil {
		cp.Ports = append([]model.PortMapping(nil), in.Ports...)
	}
	if in.Volumes != nil {
		cp.Volumes = append([]model.VolumeMount(nil), in.Volumes...)
	}
	if in.CronJobs != nil {
		cp.CronJobs = make([]model.CronJob, len(in.CronJobs))
		for i, j := range in.CronJobs {
			j.Command = append([]string(nil), j.Command...)
			cp.CronJobs[i] = j
		}
	}
	if in.Env != nil {
		cp.Env = make(map[string]string, len(in.Env))
		for k, v := range in.Env {
			cp.Env[k] = v
		}
	}
	return cp
}

func clonePortPolicy(in model.PortPolicy) model.PortPolicy {
	cp := in
	if in.Rules != nil {
		cp.Rules = make([]model.PortRule, len(in.Rules))
		for i, r := range in.Rules {
			if r.SourceCIDRs != nil {
				r.SourceCIDRs = append([]string(nil), r.SourceCIDRs...)
			}
			if r.DenyCIDRs != nil {
				r.DenyCIDRs = append([]string(nil), r.DenyCIDRs...)
			}
			cp.Rules[i] = r
		}
	}
	return cp
}

func (s *Store) saveLocked() error {
	s.state.UpdatedAt = time.Now().UTC()
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.tmp.%d", s.filePath, os.Getpid())
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.filePath); err != nil {

		if wErr := os.WriteFile(s.filePath, data, 0o600); wErr != nil {
			_ = os.Remove(tmp)
			return err
		}
		_ = os.Remove(tmp)
	}
	if info, err := os.Stat(s.filePath); err == nil {
		s.lastInfo = info
		s.lastModTime = info.ModTime()
		s.lastSize = info.Size()
	}
	return nil
}

func (s *Store) SnapshotState() model.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	raw, _ := json.Marshal(s.state)
	var cp model.State
	_ = json.Unmarshal(raw, &cp)
	return cp
}

func (s *Store) AllocateLoopbackPort() int {
	ports := s.AllocateLoopbackPorts(1)
	if len(ports) > 0 {
		return ports[0]
	}
	return 28100
}

func (s *Store) AllocateLoopbackPorts(n int, exclude ...int) []int {
	if n <= 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	used := map[int]bool{}
	for _, p := range exclude {
		if p > 0 {
			used[p] = true
		}
	}
	for _, inst := range s.state.Instances {
		if inst.LoopbackPort > 0 {
			used[inst.LoopbackPort] = true
		}
		if hp := strings.TrimSpace(inst.Env["MID_HTTP_LOOPBACK"]); hp != "" {
			if p, err := strconv.Atoi(hp); err == nil && p > 0 {
				used[p] = true
			}
		}
	}
	out := make([]int, 0, n)
	for p := 28100; p <= 29999 && len(out) < n; p++ {
		if used[p] {
			continue
		}
		if ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); err == nil {
			_ = ln.Close()
			used[p] = true
			out = append(out, p)
		}
	}

	for p := 28100; p <= 29999 && len(out) < n; p++ {
		if !used[p] {
			used[p] = true
			out = append(out, p)
		}
	}
	return out
}

func (s *Store) UpdateInstanceStatus(id string, status model.InstanceStatus) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		for i := range s.state.Instances {
			if s.state.Instances[i].ID == id || s.state.Instances[i].Name == id {
				if s.state.Instances[i].Status == status {
					return nil
				}
				s.state.Instances[i].Status = status
				s.state.Instances[i].UpdatedAt = time.Now().UTC()
				return s.saveLocked()
			}
		}
		return fmt.Errorf("instance %q not found", id)
	})
}

func (s *Store) UpdateCronJobRun(instID, jobID string, ranAt time.Time, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		for i := range s.state.Instances {
			if s.state.Instances[i].ID == instID || s.state.Instances[i].Name == instID {
				for j := range s.state.Instances[i].CronJobs {
					if s.state.Instances[i].CronJobs[j].ID == jobID {
						ts := ranAt
						s.state.Instances[i].CronJobs[j].LastRunAt = &ts
						s.state.Instances[i].CronJobs[j].LastStatus = status
						s.state.Instances[i].UpdatedAt = time.Now().UTC()
						return s.saveLocked()
					}
				}
				return fmt.Errorf("cron job %q not found on instance %q", jobID, instID)
			}
		}
		return fmt.Errorf("instance %q not found", instID)
	})
}

func (s *Store) ListInstances() []model.Instance {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	out := make([]model.Instance, len(s.state.Instances))
	for i, inst := range s.state.Instances {
		out[i] = cloneInstance(inst)
	}
	return out
}

func (s *Store) GetInstance(id string) (model.Instance, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	for _, inst := range s.state.Instances {
		if inst.ID == id || inst.Name == id {
			return cloneInstance(inst), true
		}
	}
	return model.Instance{}, false
}

func (s *Store) UpsertInstance(inst model.Instance) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		now := time.Now().UTC()
		if inst.CreatedAt.IsZero() {
			inst.CreatedAt = now
		}
		inst.UpdatedAt = now
		inst = cloneInstance(inst)
		for i := range s.state.Instances {
			if s.state.Instances[i].ID == inst.ID {
				s.state.Instances[i] = inst
				return s.saveLocked()
			}
		}
		s.state.Instances = append(s.state.Instances, inst)
		return s.saveLocked()
	})
}

func (s *Store) DeleteInstance(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		next := make([]model.Instance, 0, len(s.state.Instances))
		found := false
		for _, inst := range s.state.Instances {
			if inst.ID == id || inst.Name == id {
				found = true
				continue
			}
			next = append(next, inst)
		}
		if !found {
			return fmt.Errorf("instance %q not found", id)
		}
		s.state.Instances = next
		return s.saveLocked()
	})
}

func cloneServerNode(srv model.ServerNode) model.ServerNode {
	if srv.Tags != nil {
		srv.Tags = append([]string(nil), srv.Tags...)
	}
	return srv
}

func (s *Store) ListServers() []model.ServerNode {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	out := make([]model.ServerNode, len(s.state.Servers))
	for i, srv := range s.state.Servers {
		out[i] = cloneServerNode(srv)
	}
	return out
}

func (s *Store) GetServer(id string) (model.ServerNode, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	for _, srv := range s.state.Servers {
		if srv.ID == id {
			return cloneServerNode(srv), true
		}
	}
	return model.ServerNode{}, false
}

func (s *Store) UpsertServer(srv model.ServerNode) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		srv = cloneServerNode(srv)
		srv.UpdatedAt = time.Now().UTC()
		if srv.Role == "" && !srv.IsLocal {
			srv.Role = model.ServerRoleChild
		}
		if srv.DisclosureLevel == "" {
			srv.DisclosureLevel = model.DisclosureNone
		}
		if srv.ReverseControlScope == "" {
			srv.ReverseControlScope = model.ReverseScopeNone
		}
		srv.AllowReverseControl = srv.ReverseControlScope != model.ReverseScopeNone
		for i := range s.state.Servers {
			if s.state.Servers[i].ID == srv.ID {
				if srv.APIToken == "" && s.state.Servers[i].APIToken != "" {
					srv.APIToken = s.state.Servers[i].APIToken
				}
				s.state.Servers[i] = srv
				return s.saveLocked()
			}
		}
		s.state.Servers = append(s.state.Servers, srv)
		return s.saveLocked()
	})
}

func (s *Store) DeleteServer(id string) error {
	if id == "local" {
		return fmt.Errorf("cannot delete built-in local server node")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		next := make([]model.ServerNode, 0, len(s.state.Servers))
		found := false
		for _, srv := range s.state.Servers {
			if srv.ID == id {
				found = true
				continue
			}
			next = append(next, srv)
		}
		if !found {
			return fmt.Errorf("server %q not found", id)
		}
		s.state.Servers = next
		return s.saveLocked()
	})
}

func (s *Store) ListSNIRoutes() []model.SNIRoute {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	out := make([]model.SNIRoute, len(s.state.SNIRoutes))
	copy(out, s.state.SNIRoutes)
	return out
}

func (s *Store) UpsertSNIRoute(route model.SNIRoute) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		for i := range s.state.SNIRoutes {
			if s.state.SNIRoutes[i].ID == route.ID {
				s.state.SNIRoutes[i] = route
				return s.saveLocked()
			}
		}
		s.state.SNIRoutes = append(s.state.SNIRoutes, route)
		return s.saveLocked()
	})
}

func (s *Store) DeleteSNIRoute(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		next := make([]model.SNIRoute, 0, len(s.state.SNIRoutes))
		found := false
		for _, r := range s.state.SNIRoutes {
			if r.ID == id {
				found = true
				continue
			}
			next = append(next, r)
		}
		if !found {
			return fmt.Errorf("sni route %q not found", id)
		}
		s.state.SNIRoutes = next
		return s.saveLocked()
	})
}

func (s *Store) ListPortPolicies() []model.PortPolicy {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	out := make([]model.PortPolicy, len(s.state.PortPolicies))
	for i, p := range s.state.PortPolicies {
		out[i] = clonePortPolicy(p)
	}
	return out
}

func (s *Store) GetPortPolicy(port int, protocol string) (model.PortPolicy, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	for _, p := range s.state.PortPolicies {
		if p.Port == port && p.Protocol == protocol {
			return clonePortPolicy(p), true
		}
	}
	return model.PortPolicy{}, false
}

func (s *Store) UpsertPortPolicy(p model.PortPolicy) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		p = model.NormalizePortPolicy(p)
		p.UpdatedAt = time.Now().UTC()
		if p.ID == "" {
			p.ID = fmt.Sprintf("port-%d-%s", p.Port, p.Protocol)
		}
		p = clonePortPolicy(p)
		for i := range s.state.PortPolicies {
			if s.state.PortPolicies[i].Port == p.Port && s.state.PortPolicies[i].Protocol == p.Protocol {
				s.state.PortPolicies[i] = p
				return s.saveLocked()
			}
		}
		s.state.PortPolicies = append(s.state.PortPolicies, p)
		return s.saveLocked()
	})
}

func (s *Store) DeletePortPolicy(port int, protocol string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		next := make([]model.PortPolicy, 0, len(s.state.PortPolicies))
		found := false
		for _, p := range s.state.PortPolicies {
			if p.Port == port && p.Protocol == protocol {
				found = true
				continue
			}
			next = append(next, p)
		}
		if !found {
			return fmt.Errorf("port policy %d/%s not found", port, protocol)
		}
		s.state.PortPolicies = next
		return s.saveLocked()
	})
}

func (s *Store) GetPortGateway() model.PortGatewayConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	gw := s.state.PortGateway
	if gw.Mode == "" {
		gw.Mode = "managed"
	}
	return gw
}

func (s *Store) SavePortGateway(gw model.PortGatewayConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		if gw.Mode == "" {
			gw.Mode = "managed"
		}
		gw.UpdatedAt = time.Now().UTC()
		s.state.PortGateway = gw
		return s.saveLocked()
	})
}

func (s *Store) ListPortHopping() []model.PortHoppingRule {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	out := make([]model.PortHoppingRule, len(s.state.PortHopping))
	copy(out, s.state.PortHopping)
	return out
}

func (s *Store) GetPortHopping(id string) (model.PortHoppingRule, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	for _, h := range s.state.PortHopping {
		if h.ID == id {
			return h, true
		}
	}
	return model.PortHoppingRule{}, false
}

func (s *Store) UpsertPortHopping(rule model.PortHoppingRule) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		rule.UpdatedAt = time.Now().UTC()
		for i := range s.state.PortHopping {
			if s.state.PortHopping[i].ID == rule.ID {
				s.state.PortHopping[i] = rule
				return s.saveLocked()
			}
		}
		s.state.PortHopping = append(s.state.PortHopping, rule)
		return s.saveLocked()
	})
}

func (s *Store) DeletePortHopping(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		next := make([]model.PortHoppingRule, 0, len(s.state.PortHopping))
		found := false
		for _, h := range s.state.PortHopping {
			if h.ID == id {
				found = true
				continue
			}
			next = append(next, h)
		}
		if !found {
			return fmt.Errorf("port hopping rule %q not found", id)
		}
		s.state.PortHopping = next
		return s.saveLocked()
	})
}

func (s *Store) ListMidNginxRoutes() []model.MidNginxRoute {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	out := make([]model.MidNginxRoute, len(s.state.MidNginxRoutes))
	copy(out, s.state.MidNginxRoutes)
	return out
}

func (s *Store) GetMidNginxRoute(id string) (model.MidNginxRoute, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	for _, r := range s.state.MidNginxRoutes {
		if r.ID == id || r.Domain == id {
			return r, true
		}
	}
	return model.MidNginxRoute{}, false
}

func (s *Store) UpsertMidNginxRoute(route model.MidNginxRoute) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		route.UpdatedAt = time.Now().UTC()
		for i := range s.state.MidNginxRoutes {
			if s.state.MidNginxRoutes[i].ID == route.ID {
				s.state.MidNginxRoutes[i] = route
				return s.saveLocked()
			}
		}
		s.state.MidNginxRoutes = append(s.state.MidNginxRoutes, route)
		return s.saveLocked()
	})
}

func (s *Store) DeleteMidNginxRoute(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		next := make([]model.MidNginxRoute, 0, len(s.state.MidNginxRoutes))
		found := false
		for _, r := range s.state.MidNginxRoutes {
			if r.ID == id || r.Domain == id {
				found = true
				continue
			}
			next = append(next, r)
		}
		if !found {
			return fmt.Errorf("mid-nginx route %q not found", id)
		}
		s.state.MidNginxRoutes = next
		return s.saveLocked()
	})
}

func cloneCertificate(in model.Certificate) model.Certificate {
	cp := in
	if in.SANs != nil {
		cp.SANs = append([]string(nil), in.SANs...)
	}
	return cp
}

func (s *Store) ListCertificates() []model.Certificate {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	out := make([]model.Certificate, len(s.state.Certificates))
	for i, c := range s.state.Certificates {
		out[i] = cloneCertificate(c)
	}
	return out
}

func (s *Store) UpsertCertificate(cert model.Certificate) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		cert = cloneCertificate(cert)
		for i := range s.state.Certificates {
			if s.state.Certificates[i].ID == cert.ID {
				s.state.Certificates[i] = cert
				return s.saveLocked()
			}
		}
		s.state.Certificates = append(s.state.Certificates, cert)
		return s.saveLocked()
	})
}

func (s *Store) DeleteCertificate(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		next := make([]model.Certificate, 0, len(s.state.Certificates))
		found := false
		for _, c := range s.state.Certificates {
			if c.ID == id || c.Domain == id {
				found = true
				continue
			}
			next = append(next, c)
		}
		if !found {
			return fmt.Errorf("certificate %q not found", id)
		}
		s.state.Certificates = next
		return s.saveLocked()
	})
}

func cloneNode(in model.ProxyNode) model.ProxyNode {
	cp := in
	if in.ALPN != nil {
		cp.ALPN = append([]string(nil), in.ALPN...)
	}
	if in.Extra != nil {
		cp.Extra = make(map[string]string, len(in.Extra))
		for k, v := range in.Extra {
			cp.Extra[k] = v
		}
	}
	return cp
}

func (s *Store) ListNodes() []model.ProxyNode {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	out := make([]model.ProxyNode, len(s.state.Nodes))
	for i, n := range s.state.Nodes {
		out[i] = cloneNode(n)
	}
	return out
}

func (s *Store) UpsertNode(node model.ProxyNode) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		node = cloneNode(node)
		for i := range s.state.Nodes {
			if s.state.Nodes[i].ID == node.ID {
				s.state.Nodes[i] = node
				return s.saveLocked()
			}
		}
		s.state.Nodes = append(s.state.Nodes, node)
		return s.saveLocked()
	})
}

func (s *Store) DeleteNode(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		next := make([]model.ProxyNode, 0, len(s.state.Nodes))
		found := false
		for _, n := range s.state.Nodes {
			if n.ID == id {
				found = true
				continue
			}
			next = append(next, n)
		}
		if !found {
			return fmt.Errorf("node %q not found", id)
		}
		s.state.Nodes = next
		return s.saveLocked()
	})
}

func cloneIdentity(in model.Identity) model.Identity {
	cp := in
	if in.ExpiryAt != nil {
		t := *in.ExpiryAt
		cp.ExpiryAt = &t
	}
	if in.History != nil {
		cp.History = append([]model.MonthlyUsage(nil), in.History...)
	}
	if in.Tags != nil {
		cp.Tags = append([]string(nil), in.Tags...)
	}
	if in.ProtocolBindings != nil {
		cp.ProtocolBindings = make([]model.IdentityBinding, len(in.ProtocolBindings))
		for i, b := range in.ProtocolBindings {
			bc := b
			if b.Extra != nil {
				bc.Extra = make(map[string]string, len(b.Extra))
				for k, v := range b.Extra {
					bc.Extra[k] = v
				}
			}
			cp.ProtocolBindings[i] = bc
		}
	}
	return cp
}

func (s *Store) ListIdentities(instanceID string) []model.Identity {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	out := make([]model.Identity, 0, len(s.state.Identities))
	for _, id := range s.state.Identities {
		if instanceID == "" || id.InstanceID == instanceID {
			out = append(out, cloneIdentity(id))
		}
	}
	return out
}

func (s *Store) GetIdentity(id string) (model.Identity, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	for _, item := range s.state.Identities {
		if item.ID == id || item.Email == id || (item.ExternalID != "" && item.ExternalID == id) {
			return cloneIdentity(item), true
		}
	}
	return model.Identity{}, false
}

func (s *Store) UpsertIdentity(item model.Identity) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		now := time.Now().UTC()
		if item.CreatedAt.IsZero() {
			item.CreatedAt = now
		}
		item.UpdatedAt = now
		item = cloneIdentity(item)
		for i := range s.state.Identities {
			if s.state.Identities[i].ID == item.ID {
				s.state.Identities[i] = item
				return s.saveLocked()
			}
		}
		s.state.Identities = append(s.state.Identities, item)
		return s.saveLocked()
	})
}

func (s *Store) DeleteIdentity(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		next := make([]model.Identity, 0, len(s.state.Identities))
		found := false
		for _, item := range s.state.Identities {
			if item.ID == id {
				found = true
				continue
			}
			next = append(next, item)
		}
		if !found {
			return fmt.Errorf("identity %q not found", id)
		}
		s.state.Identities = next
		return s.saveLocked()
	})
}

func cloneSnapshot(in model.Snapshot) model.Snapshot {
	cp := in
	if in.Files != nil {
		cp.Files = make(map[string]string, len(in.Files))
		for k, v := range in.Files {
			cp.Files[k] = v
		}
	}
	return cp
}

func (s *Store) ListSnapshots(instanceID string) []model.Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	out := make([]model.Snapshot, 0, len(s.state.Snapshots))
	for _, snap := range s.state.Snapshots {
		if instanceID == "" || snap.InstanceID == instanceID {
			out = append(out, cloneSnapshot(snap))
		}
	}
	return out
}

func (s *Store) GetSnapshot(id string) (model.Snapshot, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadIfChangedLocked()
	for _, snap := range s.state.Snapshots {
		if snap.ID == id {
			return cloneSnapshot(snap), true
		}
	}
	return model.Snapshot{}, false
}

func (s *Store) AddSnapshot(snap model.Snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withWriteLock(func() error {
		snap = cloneSnapshot(snap)
		s.state.Snapshots = append([]model.Snapshot{snap}, s.state.Snapshots...)

		if len(s.state.Snapshots) > 100 {
			s.state.Snapshots = s.state.Snapshots[:100]
		}
		return s.saveLocked()
	})
}
