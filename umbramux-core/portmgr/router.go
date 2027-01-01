package portmgr

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
)

type OuterListenerStatus struct {
	Port        int                    `json:"port"`
	Protocol    string                 `json:"protocol"`
	BindAddr    string                 `json:"bind_addr"`
	Mode        model.PortTakeoverMode `json:"mode"`
	Active      bool                   `json:"active"`
	Error       string                 `json:"error,omitempty"`
	RuleCount   int                    `json:"rule_count"`
	Connections int64                  `json:"connections"`
}

type OuterRouterStatus struct {
	Running     bool                  `json:"running"`
	Engine      string                `json:"engine"`
	Error       string                `json:"error,omitempty"`
	ActiveConns int64                 `json:"active_conns"`
	TotalConns  int64                 `json:"total_conns"`
	Listeners   []OuterListenerStatus `json:"listeners"`
	UpdatedAt   time.Time             `json:"updated_at"`
}

type tcpPortListener struct {
	port     int
	bindAddr string
	ln       net.Listener
	policy   atomic.Pointer[model.PortPolicy]
	conns    atomic.Int64
	errMsg   string
	cancel   context.CancelFunc
}

type udpSession struct {
	upstream   *net.UDPConn
	lastActive atomic.Int64
	bytesRx    atomic.Int64
	bytesTx    atomic.Int64
	target     string
}

type udpPortListener struct {
	port     int
	bindAddr string
	pc       net.PacketConn
	policy   atomic.Pointer[model.PortPolicy]
	conns    atomic.Int64
	errMsg   string
	cancel   context.CancelFunc
	sessMu   sync.Mutex
	sessions map[string]*udpSession
}

type OuterRouter struct {
	mgr         *Manager
	mu          sync.Mutex
	started     bool
	bindHost    string
	ctx         context.Context
	cancel      context.CancelFunc
	tcpMap      map[int]*tcpPortListener
	udpMap      map[int]*udpPortListener
	logMu       sync.Mutex
	activeConns atomic.Int64
	totalConns  atomic.Int64
}

func NewOuterRouter(mgr *Manager, bindHost string) *OuterRouter {
	return &OuterRouter{
		mgr:      mgr,
		bindHost: strings.TrimSpace(bindHost),
		tcpMap:   make(map[int]*tcpPortListener),
		udpMap:   make(map[int]*udpPortListener),
	}
}

func (r *OuterRouter) Start(ctx context.Context) error {
	r.mu.Lock()
	if r.started {
		r.mu.Unlock()
		return r.Sync(ctx)
	}
	rctx, cancel := context.WithCancel(ctx)
	r.ctx = rctx
	r.cancel = cancel
	r.started = true
	r.mu.Unlock()
	return r.Sync(rctx)
}

func (r *OuterRouter) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.started {
		return
	}
	r.started = false
	if r.cancel != nil {
		r.cancel()
	}
	for port, l := range r.tcpMap {
		if l.cancel != nil {
			l.cancel()
		}
		if l.ln != nil {
			_ = l.ln.Close()
		}
		delete(r.tcpMap, port)
	}
	for port, l := range r.udpMap {
		if l.cancel != nil {
			l.cancel()
		}
		if l.pc != nil {
			_ = l.pc.Close()
		}
		l.closeAllSessions()
		delete(r.udpMap, port)
	}
}

func (r *OuterRouter) IsRunning() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.started
}

func (r *OuterRouter) Sync(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.started {
		return nil
	}

	if r.mgr != nil && r.mgr.cfg != nil {
		r.mgr.cfg.ReloadIfChanged()
	}

	gw := r.mgr.store.GetPortGateway()
	policies := r.mgr.EnsureDefaultPolicies()

	if r.mgr.usesNginxOverride(gw, policies) {
		for port, l := range r.tcpMap {
			if l.cancel != nil {
				l.cancel()
			}
			if l.ln != nil {
				_ = l.ln.Close()
			}
			delete(r.tcpMap, port)
		}
		for port, l := range r.udpMap {
			if l.cancel != nil {
				l.cancel()
			}
			if l.pc != nil {
				_ = l.pc.Close()
			}
			l.closeAllSessions()
			delete(r.udpMap, port)
		}
		return nil
	}

	wantTCP := map[int]model.PortPolicy{}
	wantUDP := map[int]model.PortPolicy{}
	for _, p := range policies {
		if model.IsDirectPortMode(p.Mode) {
			continue
		}
		if p.Protocol == "udp" {
			wantUDP[p.Port] = p
		} else {
			wantTCP[p.Port] = p
		}
	}

	for port, l := range r.tcpMap {
		if _, ok := wantTCP[port]; !ok {
			if l.cancel != nil {
				l.cancel()
			}
			if l.ln != nil {
				_ = l.ln.Close()
			}
			delete(r.tcpMap, port)
		}
	}

	for port, l := range r.udpMap {
		if _, ok := wantUDP[port]; !ok {
			if l.cancel != nil {
				l.cancel()
			}
			if l.pc != nil {
				_ = l.pc.Close()
			}
			l.closeAllSessions()
			delete(r.udpMap, port)
		}
	}

	var firstErr error

	for port, pol := range wantTCP {
		cp := pol
		if existing, ok := r.tcpMap[port]; ok && existing.ln != nil {
			existing.policy.Store(&cp)
			existing.errMsg = ""
			continue
		}
		bindAddr := net.JoinHostPort(r.bindHost, strconv.Itoa(port))
		ln, err := net.Listen("tcp", bindAddr)
		lctx, lcancel := context.WithCancel(r.ctx)
		entry := &tcpPortListener{
			port:     port,
			bindAddr: bindAddr,
			ln:       ln,
			cancel:   lcancel,
		}
		entry.policy.Store(&cp)
		if err != nil {
			entry.errMsg = err.Error()
			lcancel()
			r.tcpMap[port] = entry
			if firstErr == nil {
				firstErr = fmt.Errorf("bind host tcp %s: %w", bindAddr, err)
			}
			continue
		}
		r.tcpMap[port] = entry
		go r.serveTCP(lctx, entry)
	}

	for port, pol := range wantUDP {
		cp := pol
		if existing, ok := r.udpMap[port]; ok && existing.pc != nil {
			existing.policy.Store(&cp)
			existing.errMsg = ""
			continue
		}
		bindAddr := net.JoinHostPort(r.bindHost, strconv.Itoa(port))
		pc, err := net.ListenPacket("udp", bindAddr)
		lctx, lcancel := context.WithCancel(r.ctx)
		entry := &udpPortListener{
			port:     port,
			bindAddr: bindAddr,
			pc:       pc,
			cancel:   lcancel,
			sessions: make(map[string]*udpSession),
		}
		entry.policy.Store(&cp)
		if err != nil {
			entry.errMsg = err.Error()
			lcancel()
			r.udpMap[port] = entry
			if firstErr == nil {
				firstErr = fmt.Errorf("bind host udp %s: %w", bindAddr, err)
			}
			continue
		}
		r.udpMap[port] = entry
		go r.serveUDP(lctx, entry)
	}

	return firstErr
}

func (r *OuterRouter) Status() OuterRouterStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	gw := r.mgr.store.GetPortGateway()
	policies := r.mgr.store.ListPortPolicies()
	engine := "host-go-l4"
	if r.mgr.usesNginxOverride(gw, policies) {
		engine = "nginx-override"
	}
	st := OuterRouterStatus{
		Running:     r.started,
		Engine:      engine,
		ActiveConns: r.activeConns.Load(),
		TotalConns:  r.totalConns.Load(),
		Listeners:   make([]OuterListenerStatus, 0, len(r.tcpMap)+len(r.udpMap)),
		UpdatedAt:   time.Now().UTC(),
	}
	for _, l := range r.tcpMap {
		pol := l.policy.Load()
		var mode model.PortTakeoverMode
		ruleCount := 0
		if pol != nil {
			mode = pol.Mode
			ruleCount = len(pol.Rules)
		}
		st.Listeners = append(st.Listeners, OuterListenerStatus{
			Port:        l.port,
			Protocol:    "tcp",
			BindAddr:    l.bindAddr,
			Mode:        mode,
			Active:      l.ln != nil && l.errMsg == "",
			Error:       l.errMsg,
			RuleCount:   ruleCount,
			Connections: l.conns.Load(),
		})
	}
	for _, l := range r.udpMap {
		pol := l.policy.Load()
		var mode model.PortTakeoverMode
		ruleCount := 0
		if pol != nil {
			mode = pol.Mode
			ruleCount = len(pol.Rules)
		}
		st.Listeners = append(st.Listeners, OuterListenerStatus{
			Port:        l.port,
			Protocol:    "udp",
			BindAddr:    l.bindAddr,
			Mode:        mode,
			Active:      l.pc != nil && l.errMsg == "",
			Error:       l.errMsg,
			RuleCount:   ruleCount,
			Connections: l.conns.Load(),
		})
	}
	sort.Slice(st.Listeners, func(i, j int) bool {
		if st.Listeners[i].Port != st.Listeners[j].Port {
			return st.Listeners[i].Port < st.Listeners[j].Port
		}
		return st.Listeners[i].Protocol < st.Listeners[j].Protocol
	})
	return st
}

func (r *OuterRouter) ListenerError(port int, proto string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if proto == "udp" {
		if l, ok := r.udpMap[port]; ok {
			return l.errMsg
		}
		return ""
	}
	if l, ok := r.tcpMap[port]; ok {
		return l.errMsg
	}
	return ""
}

func (r *OuterRouter) IsPortBound(port int, proto string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if proto == "udp" {
		l, ok := r.udpMap[port]
		return ok && l.pc != nil && l.errMsg == ""
	}
	l, ok := r.tcpMap[port]
	return ok && l.ln != nil && l.errMsg == ""
}

func (r *OuterRouter) serveTCP(ctx context.Context, l *tcpPortListener) {
	for {
		conn, err := l.ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return
			default:
				if errors.Is(err, net.ErrClosed) {
					return
				}
				time.Sleep(25 * time.Millisecond)
				continue
			}
		}
		l.conns.Add(1)
		r.totalConns.Add(1)
		r.activeConns.Add(1)
		go r.handleTCPConn(ctx, l, conn)
	}
}

func (r *OuterRouter) handleTCPConn(ctx context.Context, l *tcpPortListener, client net.Conn) {
	start := time.Now()
	defer func() {
		_ = client.Close()
		r.activeConns.Add(-1)
	}()

	polPtr := l.policy.Load()
	if polPtr == nil {
		return
	}
	pol := *polPtr

	remoteIP := extractRemoteIP(client.RemoteAddr())

	peeked, peekErr := peekInitialClientHello(client, 2*time.Second)
	if peekErr != nil && len(peeked) == 0 {

		var ne net.Error
		if errors.As(peekErr, &ne) && ne.Timeout() && hasCatchAllNonDropRule(pol) {

		} else {
			if pol.ProbeMonitoring {
				r.appendStreamLog(start, remoteIP, pol.Port, "TCP", "-", "-", 400, 0, 0, time.Since(start), "-")
			}
			return
		}
	}

	sni, alpnList, isTLS := ParseTLSClientHello(peeked)
	alpnStr := "-"
	if len(alpnList) > 0 {
		alpnStr = strings.Join(alpnList, ",")
	}
	httpHost := ""
	httpPath := ""
	if !isTLS {
		httpHost, httpPath = ParseHTTPRequestInfo(peeked)
	}
	matchedHost := sni
	if matchedHost == "" {
		matchedHost = httpHost
	}

	targetType, target, blocked := matchTCPRule(pol, remoteIP, sni, alpnList, httpHost, httpPath, isTLS)
	if blocked || strings.EqualFold(targetType, "drop") {
		if pol.ProbeMonitoring {
			r.appendStreamLog(start, remoteIP, pol.Port, "TCP", dashIfEmpty(matchedHost), alpnStr, 444, int64(len(peeked)), 0, time.Since(start), "drop")
		}
		return
	}

	dialNet, dialAddr := r.resolveHostDialTarget(ctx, "tcp", pol.Port, targetType, target)
	if dialNet == "" || dialAddr == "" {
		if pol.ProbeMonitoring {
			r.appendStreamLog(start, remoteIP, pol.Port, "TCP", dashIfEmpty(matchedHost), alpnStr, 502, int64(len(peeked)), 0, time.Since(start), "unresolved")
		}
		return
	}

	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	backend, err := dialer.DialContext(ctx, dialNet, dialAddr)
	if err != nil {
		if pol.ProbeMonitoring {
			r.appendStreamLog(start, remoteIP, pol.Port, "TCP", dashIfEmpty(matchedHost), alpnStr, 502, int64(len(peeked)), 0, time.Since(start), dialAddr)
		}
		return
	}
	defer backend.Close()

	var bytesRx int64
	if len(peeked) > 0 {
		n, wErr := backend.Write(peeked)
		bytesRx += int64(n)
		if wErr != nil {
			if pol.ProbeMonitoring {
				r.appendStreamLog(start, remoteIP, pol.Port, "TCP", dashIfEmpty(matchedHost), alpnStr, 502, bytesRx, 0, time.Since(start), dialAddr)
			}
			return
		}
	}

	var bytesTx int64
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		n, _ := io.Copy(client, backend)
		bytesTx = n
		closeWrite(client)
	}()

	nRx, _ := io.Copy(backend, client)
	bytesRx += nRx
	closeWrite(backend)
	wg.Wait()

	if pol.ProbeMonitoring {
		r.appendStreamLog(start, remoteIP, pol.Port, "TCP", dashIfEmpty(matchedHost), alpnStr, 200, bytesRx, bytesTx, time.Since(start), dialAddr)
	}
}

func (l *udpPortListener) closeAllSessions() {
	l.sessMu.Lock()
	defer l.sessMu.Unlock()
	for k, s := range l.sessions {
		if s.upstream != nil {
			_ = s.upstream.Close()
		}
		delete(l.sessions, k)
	}
}

func (r *OuterRouter) serveUDP(ctx context.Context, l *udpPortListener) {

	go func() {
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cutoff := time.Now().Add(-60 * time.Second).UnixNano()
				l.sessMu.Lock()
				for key, s := range l.sessions {
					if s.lastActive.Load() < cutoff {
						_ = s.upstream.Close()
						delete(l.sessions, key)
					}
				}
				l.sessMu.Unlock()
			}
		}
	}()

	type udpDialCache struct {
		updatedAt  time.Time
		targetType string
		target     string
		dialNet    string
		dialAddr   string
		resolvedAt time.Time
	}
	var cached udpDialCache

	buf := make([]byte, 65535)
	for {
		n, clientAddr, err := l.pc.ReadFrom(buf)
		if err != nil {
			select {
			case <-ctx.Done():
				return
			default:
				if errors.Is(err, net.ErrClosed) {
					return
				}
				continue
			}
		}
		polPtr := l.policy.Load()
		if polPtr == nil {
			continue
		}
		pol := *polPtr
		remoteIP := extractRemoteIP(clientAddr)
		targetType, target, blocked := matchUDPRule(pol, remoteIP)
		if blocked || strings.EqualFold(targetType, "drop") {
			continue
		}

		var dialNet, dialAddr string
		now := time.Now()
		if cached.dialAddr != "" && cached.updatedAt.Equal(pol.UpdatedAt) &&
			cached.targetType == targetType && cached.target == target &&
			now.Sub(cached.resolvedAt) < 3*time.Second {
			dialNet, dialAddr = cached.dialNet, cached.dialAddr
		} else {
			dialNet, dialAddr = r.resolveHostDialTarget(ctx, "udp", pol.Port, targetType, target)
			cached = udpDialCache{
				updatedAt:  pol.UpdatedAt,
				targetType: targetType,
				target:     target,
				dialNet:    dialNet,
				dialAddr:   dialAddr,
				resolvedAt: now,
			}
		}
		if dialNet == "" || dialAddr == "" {
			continue
		}

		clientKey := clientAddr.String()
		l.sessMu.Lock()
		sess, exists := l.sessions[clientKey]

		if exists && sess.target != dialAddr {
			_ = sess.upstream.Close()
			delete(l.sessions, clientKey)
			exists = false
		}
		l.sessMu.Unlock()

		if !exists {
			const maxUDPSessions = 4096
			raddr, rErr := net.ResolveUDPAddr("udp", dialAddr)
			if rErr != nil {
				continue
			}
			upConn, dErr := net.DialUDP("udp", nil, raddr)
			if dErr != nil {
				continue
			}
			sess = &udpSession{upstream: upConn, target: dialAddr}
			sess.lastActive.Store(time.Now().UnixNano())

			l.sessMu.Lock()
			if len(l.sessions) >= maxUDPSessions {

				var oldestKey string
				var oldestTS int64 = 1<<63 - 1
				for k, s := range l.sessions {
					if ts := s.lastActive.Load(); ts < oldestTS {
						oldestTS = ts
						oldestKey = k
					}
				}
				if oldestKey != "" {
					_ = l.sessions[oldestKey].upstream.Close()
					delete(l.sessions, oldestKey)
				}
			}
			l.sessions[clientKey] = sess
			l.sessMu.Unlock()

			l.conns.Add(1)
			r.totalConns.Add(1)
			r.activeConns.Add(1)

			if pol.ProbeMonitoring {
				go r.appendStreamLog(time.Now(), remoteIP, pol.Port, "UDP", "-", "-", 200, int64(n), 0, 0, dialAddr)
			}

			go func(cAddr net.Addr, cKey string, s *udpSession) {
				defer func() {
					_ = s.upstream.Close()
					l.sessMu.Lock()
					if cur, ok := l.sessions[cKey]; ok && cur == s {
						delete(l.sessions, cKey)
					}
					l.sessMu.Unlock()
					r.activeConns.Add(-1)
				}()
				rbuf := make([]byte, 65535)
				for {
					_ = s.upstream.SetReadDeadline(time.Now().Add(65 * time.Second))
					rn, rErr := s.upstream.Read(rbuf)
					if rErr != nil {
						return
					}
					s.lastActive.Store(time.Now().UnixNano())
					s.bytesTx.Add(int64(rn))
					_, _ = l.pc.WriteTo(rbuf[:rn], cAddr)
				}
			}(clientAddr, clientKey, sess)
		}

		sess.lastActive.Store(time.Now().UnixNano())
		sess.bytesRx.Add(int64(n))
		_, _ = sess.upstream.Write(buf[:n])
	}
}

func (r *OuterRouter) resolveHostDialTarget(ctx context.Context, proto string, listenPort int, targetType, target string) (string, string) {
	t := strings.TrimSpace(target)
	switch strings.ToLower(strings.TrimSpace(targetType)) {
	case "drop":
		return "", ""
	case "panel_backend":

		if listenPort == 80 && r.mgr.cfg.UsesTLS() {
			sockPath := filepath.Join(r.mgr.cfg.SocketsDir(), "panel.sock")
			if _, sErr := os.Stat(sockPath); sErr == nil {
				return "unix", sockPath
			}
			return "", ""
		}

		if listenPort != 80 && !r.mgr.cfg.UsesTLS() {
			if mid, ok := r.mgr.store.GetInstance(MidNginxInstanceID); ok {
				if mid.LoopbackPort > 0 {
					return "tcp", fmt.Sprintf("127.0.0.1:%d", mid.LoopbackPort)
				}
				if ip := r.mgr.orch.ContainerBridgeIP(ctx, mid.ID); ip != "" {
					return "tcp", net.JoinHostPort(ip, "443")
				}
			}

			return "", ""
		}
		panelPort := config.SplitListenPort(r.mgr.cfg.Snapshot().ListenAddr)
		return "tcp", "127.0.0.1:" + panelPort
	case "mid_nginx", "camouflage_static", "https_proxy":
		if mid, ok := r.mgr.store.GetInstance(MidNginxInstanceID); ok {
			if listenPort == 80 {
				if hp := strings.TrimSpace(mid.Env["MID_HTTP_LOOPBACK"]); hp != "" {
					return "tcp", "127.0.0.1:" + hp
				}
				if ip := r.mgr.orch.ContainerBridgeIP(ctx, mid.ID); ip != "" {
					return "tcp", net.JoinHostPort(ip, "80")
				}
			}
			if mid.LoopbackPort > 0 {
				return "tcp", fmt.Sprintf("127.0.0.1:%d", mid.LoopbackPort)
			}
			if ip := r.mgr.orch.ContainerBridgeIP(ctx, mid.ID); ip != "" {
				return "tcp", net.JoinHostPort(ip, "443")
			}
		}

		if t != "" && strings.Contains(t, ":") {
			return proto, strings.TrimPrefix(strings.TrimPrefix(t, "https://"), "http://")
		}
		return "", ""
	case "unix_socket":
		t = strings.TrimPrefix(t, "unix:")
		if !strings.HasPrefix(t, "/") {
			t = filepath.Join(r.mgr.cfg.SocketsDir(), t)
		}
		return "unix", t
	case "instance", "default_backend":
		instID := t
		explicitPort := ""
		if host, portPart, err := net.SplitHostPort(t); err == nil {
			instID = host
			explicitPort = portPart
		}
		instID = strings.TrimPrefix(instID, "umbramux-")
		if inst, ok := r.mgr.store.GetInstance(instID); ok {

			primaryInternal := inst.InternalPort
			if primaryInternal <= 0 && len(inst.Ports) > 0 && inst.Ports[0].ContainerPort > 0 {
				primaryInternal = inst.Ports[0].ContainerPort
			}
			loopbackSupportsProto := proto != "udp" || modulePublishesUDPLoopback(inst.ModuleID)
			if loopbackSupportsProto && inst.LoopbackPort > 0 && (explicitPort == "" || explicitPort == strconv.Itoa(primaryInternal)) {
				return proto, fmt.Sprintf("127.0.0.1:%d", inst.LoopbackPort)
			}
			if ip := r.mgr.orch.ContainerBridgeIP(ctx, inst.ID); ip != "" {
				p := explicitPort
				if p == "" {
					if primaryInternal > 0 {
						p = strconv.Itoa(primaryInternal)
					} else {
						p = "8443"
					}
				}
				return proto, net.JoinHostPort(ip, p)
			}
			if loopbackSupportsProto && inst.LoopbackPort > 0 {
				return proto, fmt.Sprintf("127.0.0.1:%d", inst.LoopbackPort)
			}
			return "", ""
		}

		if _, _, err := net.SplitHostPort(t); err == nil {
			return proto, t
		}
		return "", ""
	case "internal_http", "external_site":
		clean := normalizeStreamHostPort(t, strings.EqualFold(targetType, "external_site"))
		if clean == "" {
			return "", ""
		}
		return proto, clean
	default:
		if _, _, err := net.SplitHostPort(t); err == nil {
			return proto, t
		}
		return "", ""
	}
}

func hasCatchAllNonDropRule(pol model.PortPolicy) bool {
	if def := effectiveDefaultAction(pol); (def == "default_backend" || def == "instance") && strings.TrimSpace(pol.DefaultTarget) != "" {
		return true
	}
	for _, r := range pol.Rules {
		if r.Enabled && strings.TrimSpace(r.SNI) == "" && strings.TrimSpace(r.HTTPHost) == "" && !strings.EqualFold(r.TargetType, "drop") {
			return true
		}
	}
	return false
}

func modulePublishesUDPLoopback(moduleID string) bool {
	switch strings.ToLower(strings.TrimSpace(moduleID)) {
	case "hysteria2", "tuic", "wireguard", "sing-box", "naiveproxy", "openvpn", "shadowsocks-rust", "mihomo", "custom-image", docker.SandboxModuleID:
		return true
	default:
		return false
	}
}

func ruleDomainSpecificity(rule model.PortRule) (tier int, depth int) {
	d := netutil.NormalizeDomain(rule.SNI)
	if d == "" {
		d = netutil.NormalizeDomain(rule.HTTPHost)
	}
	if d == "" {
		return 0, 0
	}
	if strings.HasPrefix(d, "**.") {
		return 1, netutil.DomainDepth(d)
	}
	if strings.HasPrefix(d, "*.") {
		return 2, netutil.DomainDepth(d)
	}
	return 3, netutil.DomainDepth(d)
}

func sortPortRulesBySpecificity(rules []model.PortRule) {
	sortPortRules(rules)
	sort.SliceStable(rules, func(i, j int) bool {
		ti, di := ruleDomainSpecificity(rules[i])
		tj, dj := ruleDomainSpecificity(rules[j])
		if ti != tj {
			return ti > tj
		}
		if di != dj {
			return di > dj
		}
		return false
	})
}

func matchTCPRule(pol model.PortPolicy, remoteIP, sni string, alpnList []string, httpHost, httpPath string, isTLS bool) (targetType, target string, blocked bool) {
	rules := append([]model.PortRule(nil), pol.Rules...)
	sortPortRulesBySpecificity(rules)

	sniLow := strings.ToLower(strings.TrimSpace(sni))
	hostLow := strings.ToLower(strings.TrimSpace(httpHost))

	for _, rule := range rules {
		if !rule.Enabled || !strings.EqualFold(rule.TargetType, "drop") {
			continue
		}
		if strings.TrimSpace(rule.SNI) != "" || strings.TrimSpace(rule.HTTPHost) != "" || strings.TrimSpace(rule.HTTPPath) != "" {
			continue
		}
		if len(rule.SourceCIDRs) == 0 && len(rule.DenyCIDRs) == 0 {
			continue
		}
		if len(rule.DenyCIDRs) > 0 && ipInCIDRList(remoteIP, rule.DenyCIDRs) {
			return "drop", "", true
		}
		if len(rule.SourceCIDRs) > 0 && ipInCIDRList(remoteIP, rule.SourceCIDRs) {
			return "drop", "", true
		}
	}

	for _, rule := range rules {
		if !rule.Enabled {
			continue
		}
		ruleDomain := strings.ToLower(strings.TrimSpace(rule.SNI))
		if ruleDomain == "" {
			ruleDomain = strings.ToLower(strings.TrimSpace(rule.HTTPHost))
		}
		rulePath := strings.TrimSpace(rule.HTTPPath)
		ruleALPN := strings.ToLower(strings.TrimSpace(rule.ALPN))

		matched := false
		if ruleDomain == "" {
			if rulePath != "" {

				matched = !isTLS && httpPath != "" && strings.HasPrefix(httpPath, rulePath)
			} else {
				matched = true
			}
		} else if isTLS && sniLow != "" {
			matched = matchDomainPattern(ruleDomain, sniLow)
		} else if isTLS && sniLow == "" && net.ParseIP(ruleDomain) != nil {

			matched = true
		} else if !isTLS && hostLow != "" {
			matched = matchDomainPattern(ruleDomain, hostLow)
			if matched && rulePath != "" {
				matched = httpPath != "" && strings.HasPrefix(httpPath, rulePath)
			}
		}
		if !matched {
			continue
		}
		if ruleALPN != "" {
			alpnOK := false
			for _, a := range alpnList {
				if strings.EqualFold(strings.TrimSpace(a), ruleALPN) {
					alpnOK = true
					break
				}
			}
			if !alpnOK {
				continue
			}
		}

		if ipDeniedByRule(remoteIP, rule) {
			return "drop", "", true
		}
		if !ipInSourceCIDRs(remoteIP, rule) {
			if ruleDomain == "" {
				continue
			}
			return "drop", "", true
		}
		return rule.TargetType, rule.Target, false
	}

	return effectiveDefaultAction(pol), pol.DefaultTarget, false
}

func matchUDPRule(pol model.PortPolicy, remoteIP string) (targetType, target string, blocked bool) {
	rules := append([]model.PortRule(nil), pol.Rules...)
	sortPortRules(rules)
	for _, rule := range rules {
		if !rule.Enabled {
			continue
		}
		if ipDeniedByRule(remoteIP, rule) {
			return "drop", "", true
		}
		if !ipInSourceCIDRs(remoteIP, rule) {
			continue
		}
		return rule.TargetType, rule.Target, false
	}
	return effectiveDefaultAction(pol), pol.DefaultTarget, false
}

func ipInCIDRList(remoteIP string, cidrs []string) bool {
	if len(cidrs) == 0 {
		return false
	}
	ip := net.ParseIP(remoteIP)
	if ip == nil {
		return false
	}
	for _, entry := range cidrs {
		if ipInCIDROrIP(ip, entry) {
			return true
		}
	}
	return false
}

func ipDeniedByRule(remoteIP string, rule model.PortRule) bool {
	return ipInCIDRList(remoteIP, rule.DenyCIDRs)
}

func ipInSourceCIDRs(remoteIP string, rule model.PortRule) bool {
	if len(rule.SourceCIDRs) == 0 {
		return true
	}
	ip := net.ParseIP(remoteIP)
	if ip == nil {
		return true
	}
	for _, allow := range rule.SourceCIDRs {
		if ipInCIDROrIP(ip, allow) {
			return true
		}
	}
	return false
}

func matchDomainPattern(pattern, host string) bool {
	p := netutil.NormalizeDomain(pattern)
	h := netutil.NormalizeDomain(host)
	if p == "" || h == "" {
		return false
	}
	if p == h {
		return true
	}
	if strings.HasPrefix(p, "**.") {
		suffix := p[2:]
		return strings.HasSuffix(h, suffix) && len(h) > len(suffix)
	}
	if strings.HasPrefix(p, "*.") {
		suffix := p[1:]
		if strings.HasSuffix(h, suffix) && len(h) > len(suffix) {
			prefix := h[:len(h)-len(suffix)]
			return len(prefix) > 0 && !strings.Contains(prefix, ".")
		}
	}
	return false
}

func ipAllowedByRule(remoteIP string, rule model.PortRule) bool {
	ip := net.ParseIP(remoteIP)
	if ip == nil {
		return true
	}
	for _, deny := range rule.DenyCIDRs {
		if ipInCIDROrIP(ip, deny) {
			return false
		}
	}
	if len(rule.SourceCIDRs) > 0 {
		for _, allow := range rule.SourceCIDRs {
			if ipInCIDROrIP(ip, allow) {
				return true
			}
		}
		return false
	}
	return true
}

func ipInCIDROrIP(ip net.IP, spec string) bool {
	s := strings.TrimSpace(spec)
	if s == "" {
		return false
	}
	if strings.Contains(s, "/") {
		_, ipNet, err := net.ParseCIDR(s)
		return err == nil && ipNet.Contains(ip)
	}
	other := net.ParseIP(s)
	return other != nil && other.Equal(ip)
}

func peekInitialClientHello(conn net.Conn, timeout time.Duration) ([]byte, error) {
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	defer conn.SetReadDeadline(time.Time{})

	buf := make([]byte, 16384)
	n, err := conn.Read(buf)
	if n == 0 {
		return nil, err
	}
	if n >= 1 && buf[0] == 0x16 {

		offset := 0
		hsCollected := 0
		hsNeed := -1
		for err == nil && n < len(buf) {
			for n-offset < 5 && err == nil {
				m, rErr := conn.Read(buf[n : offset+5])
				n += m
				err = rErr
			}
			if n-offset < 5 || buf[offset] != 0x16 || buf[offset+1] != 0x03 {
				break
			}
			recLen := int(binary.BigEndian.Uint16(buf[offset+3 : offset+5]))
			recEnd := offset + 5 + recLen
			if recEnd > len(buf) {
				recEnd = len(buf)
			}
			for n < recEnd && err == nil {
				m, rErr := conn.Read(buf[n:recEnd])
				n += m
				err = rErr
			}
			if n < offset+5+recLen {
				break
			}
			hsCollected += recLen
			if hsNeed < 0 && hsCollected >= 4 {
				hs := extractTLSHandshakePayload(buf[:n])
				if len(hs) >= 4 && hs[0] == 0x01 {
					hsNeed = 4 + (int(hs[1])<<16 | int(hs[2])<<8 | int(hs[3]))
				} else {
					break
				}
			}
			offset = recEnd
			if hsNeed > 0 && hsCollected >= hsNeed {
				break
			}
		}
	}
	out := make([]byte, n)
	copy(out, buf[:n])
	return out, err
}

func extractTLSHandshakePayload(data []byte) []byte {
	var hs []byte
	pos := 0
	for pos+5 <= len(data) {
		if data[pos] != 0x16 || data[pos+1] != 0x03 {
			break
		}
		recLen := int(binary.BigEndian.Uint16(data[pos+3 : pos+5]))
		if recLen <= 0 {
			break
		}
		end := pos + 5 + recLen
		if end > len(data) {
			hs = append(hs, data[pos+5:]...)
			break
		}
		hs = append(hs, data[pos+5:end]...)
		pos = end
		if len(hs) >= 16384 {
			break
		}
	}
	return hs
}

func ParseTLSClientHello(data []byte) (sni string, alpn []string, isTLS bool) {
	if len(data) < 5 {
		return "", nil, false
	}

	if data[0] != 0x16 || data[1] != 0x03 {
		return "", nil, false
	}
	isTLS = true
	hs := extractTLSHandshakePayload(data)

	if len(hs) < 4 || hs[0] != 0x01 {
		return "", nil, true
	}
	hsLen := int(hs[1])<<16 | int(hs[2])<<8 | int(hs[3])
	pos := 4
	hsEnd := pos + hsLen
	if hsEnd > len(hs) {
		hsEnd = len(hs)
	}

	if pos+34 > hsEnd {
		return "", nil, true
	}
	pos += 34

	if pos+1 > hsEnd {
		return "", nil, true
	}
	sessLen := int(hs[pos])
	pos += 1 + sessLen

	if pos+2 > hsEnd {
		return "", nil, true
	}
	csLen := int(binary.BigEndian.Uint16(hs[pos : pos+2]))
	pos += 2 + csLen

	if pos+1 > hsEnd {
		return "", nil, true
	}
	compLen := int(hs[pos])
	pos += 1 + compLen

	if pos+2 > hsEnd {
		return "", nil, true
	}
	extTotal := int(binary.BigEndian.Uint16(hs[pos : pos+2]))
	pos += 2
	extEnd := pos + extTotal
	if extEnd > hsEnd {
		extEnd = hsEnd
	}
	for pos+4 <= extEnd {
		extType := binary.BigEndian.Uint16(hs[pos : pos+2])
		extLen := int(binary.BigEndian.Uint16(hs[pos+2 : pos+4]))
		pos += 4
		if pos+extLen > extEnd {
			break
		}
		extData := hs[pos : pos+extLen]
		pos += extLen

		switch extType {
		case 0x0000:
			if len(extData) >= 5 {
				listLen := int(binary.BigEndian.Uint16(extData[0:2]))
				if listLen+2 <= len(extData) {
					p := 2
					for p+3 <= 2+listLen {
						nameType := extData[p]
						nameLen := int(binary.BigEndian.Uint16(extData[p+1 : p+3]))
						p += 3
						if p+nameLen > 2+listLen {
							break
						}
						if nameType == 0x00 && nameLen > 0 {
							sni = strings.ToLower(string(extData[p : p+nameLen]))
							break
						}
						p += nameLen
					}
				}
			}
		case 0x0010:
			if len(extData) >= 2 {
				listLen := int(binary.BigEndian.Uint16(extData[0:2]))
				if listLen+2 <= len(extData) {
					p := 2
					for p < 2+listLen {
						plen := int(extData[p])
						p++
						if plen == 0 || p+plen > 2+listLen {
							break
						}
						alpn = append(alpn, string(extData[p:p+plen]))
						p += plen
					}
				}
			}
		}
	}
	return sni, alpn, true
}

func ParseHTTPHost(data []byte) string {
	host, _ := ParseHTTPRequestInfo(data)
	return host
}

func ParseHTTPRequestInfo(data []byte) (host, reqPath string) {
	if len(data) < 12 {
		return "", ""
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	if !sc.Scan() {
		return "", ""
	}
	firstLine := sc.Text()
	if !strings.Contains(firstLine, "HTTP/") {
		return "", ""
	}
	if fields := strings.Fields(firstLine); len(fields) >= 2 {
		reqPath = fields[1]
		if q := strings.IndexByte(reqPath, '?'); q >= 0 {
			reqPath = reqPath[:q]
		}
	}
	for i := 0; i < 40 && sc.Scan(); i++ {
		line := sc.Text()
		if line == "" {
			break
		}
		if len(line) > 5 && strings.EqualFold(line[:5], "Host:") {
			hVal := strings.TrimSpace(line[5:])
			if h, _, err := net.SplitHostPort(hVal); err == nil {
				hVal = h
			}
			host = strings.ToLower(strings.TrimSpace(hVal))
			break
		}
	}
	return host, reqPath
}

func (r *OuterRouter) appendStreamLog(ts time.Time, remoteIP string, port int, proto, sni, alpn string, status int, bytesRx, bytesTx int64, dur time.Duration, upstream string) {
	r.logMu.Lock()
	defer r.logMu.Unlock()

	logDir := r.mgr.cfg.LogsDir()
	_ = os.MkdirAll(logDir, 0o755)
	logPath := filepath.Join(logDir, "port-gateway-stream.log")

	if info, err := os.Stat(logPath); err == nil && info.Size() > 20*1024*1024 {
		_ = os.Rename(logPath, logPath+".1")
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()

	line := fmt.Sprintf("%s|%s|%d|%s|%s|%s|%d|%d|%d|%.3f|%s\n",
		ts.UTC().Format(time.RFC3339),
		dashIfEmpty(remoteIP),
		port,
		proto,
		dashIfEmpty(sni),
		dashIfEmpty(alpn),
		status,
		bytesRx,
		bytesTx,
		dur.Seconds(),
		dashIfEmpty(upstream),
	)
	_, _ = f.WriteString(line)
}

func extractRemoteIP(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return normalizeIP(addr.String())
	}
	return normalizeIP(host)
}

func dashIfEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func closeWrite(c net.Conn) {
	type halfCloser interface {
		CloseWrite() error
	}
	if hc, ok := c.(halfCloser); ok {
		_ = hc.CloseWrite()
	}
}
