package api

import (
	"bytes"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
)

const (
	sessionCookieName   = "sid"
	sessionDefaultTTL   = 24 * time.Hour
	maxActiveSessions   = 256
	maxRateLimitEntries = 4096
	rateLimitMaxFails   = 5
	rateLimitWindow     = 10 * time.Minute
	rateLimitLockout    = 5 * time.Minute
	maxPending2FA       = 256
	pending2FATTL       = 3 * time.Minute
	pending2FAMaxFails  = 5
	maxPending2FASetups = 32
	pending2FASetupTTL  = 10 * time.Minute
)

var headTagRe = regexp.MustCompile(`(?i)<head\b[^>]*>`)

type sessionEntry struct {
	username     string
	ip           string
	panelPath    string
	passwordHash string
	createdAt    time.Time
	expiresAt    time.Time
}

type sessionStore struct {
	mu    sync.Mutex
	items map[string]sessionEntry
}

func newSessionStore() *sessionStore {
	return &sessionStore{items: make(map[string]sessionEntry)}
}

func (s *sessionStore) Create(username, ip, panelPath, passwordHash string, ttl time.Duration) string {
	if ttl <= 0 {
		ttl = sessionDefaultTTL
	}
	now := time.Now().UTC()
	sid := config.RandomHex(32)
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.items {
		if now.After(v.expiresAt) {
			delete(s.items, k)
		}
	}
	for len(s.items) >= maxActiveSessions {
		var oldestKey string
		var oldestTime time.Time
		for k, v := range s.items {
			if oldestKey == "" || v.createdAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.createdAt
			}
		}
		if oldestKey == "" {
			break
		}
		delete(s.items, oldestKey)
	}
	s.items[sid] = sessionEntry{
		username:     username,
		ip:           ip,
		panelPath:    panelPath,
		passwordHash: passwordHash,
		createdAt:    now,
		expiresAt:    now.Add(ttl),
	}
	return sid
}

func (s *sessionStore) Validate(sid, panelPath, passwordHash string) (string, bool) {
	if sid == "" {
		return "", false
	}
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	ent, ok := s.items[sid]
	if !ok {
		return "", false
	}
	if now.After(ent.expiresAt) || ent.panelPath != panelPath || ent.passwordHash != passwordHash {
		delete(s.items, sid)
		return "", false
	}
	return ent.username, true
}

func (s *sessionStore) Revoke(sid string) {
	if sid == "" {
		return
	}
	s.mu.Lock()
	delete(s.items, sid)
	s.mu.Unlock()
}

func (s *sessionStore) RevokeAll() {
	s.mu.Lock()
	s.items = make(map[string]sessionEntry)
	s.mu.Unlock()
}

func (s *sessionStore) RevokeExcept(keepSID string) {
	s.mu.Lock()
	for k := range s.items {
		if k != keepSID {
			delete(s.items, k)
		}
	}
	s.mu.Unlock()
}

func (s *sessionStore) UpdatePanelPath(sid, newPanelPath string) {
	if sid == "" {
		return
	}
	s.mu.Lock()
	if ent, ok := s.items[sid]; ok {
		ent.panelPath = newPanelPath
		s.items[sid] = ent
	}
	s.mu.Unlock()
}

func (s *sessionStore) UpdatePasswordHash(sid, newPasswordHash string) {
	if sid == "" {
		return
	}
	s.mu.Lock()
	if ent, ok := s.items[sid]; ok {
		ent.passwordHash = newPasswordHash
		s.items[sid] = ent
	}
	s.mu.Unlock()
}

func (s *sessionStore) UpdateUsername(sid, newUsername string) {
	if sid == "" {
		return
	}
	s.mu.Lock()
	if ent, ok := s.items[sid]; ok {
		ent.username = newUsername
		s.items[sid] = ent
	}
	s.mu.Unlock()
}

type failRecord struct {
	times       []time.Time
	lockedUntil time.Time
	lastSeen    time.Time
}

type loginRateLimiter struct {
	mu       sync.Mutex
	records  map[string]*failRecord
	maxFails int
	window   time.Duration
	lockout  time.Duration
}

func newLoginRateLimiter() *loginRateLimiter {
	return newRateLimiterWithPolicy(rateLimitMaxFails, rateLimitWindow, rateLimitLockout)
}

func newAPIRateLimiter() *loginRateLimiter {
	return newRateLimiterWithPolicy(20, 2*time.Minute, 2*time.Minute)
}

func newRateLimiterWithPolicy(maxFails int, window, lockout time.Duration) *loginRateLimiter {
	return &loginRateLimiter{
		records:  make(map[string]*failRecord),
		maxFails: maxFails,
		window:   window,
		lockout:  lockout,
	}
}

func (l *loginRateLimiter) effectivePolicy() (int, time.Duration, time.Duration) {
	mf, win, lo := l.maxFails, l.window, l.lockout
	if mf <= 0 {
		mf = rateLimitMaxFails
	}
	if win <= 0 {
		win = rateLimitWindow
	}
	if lo <= 0 {
		lo = rateLimitLockout
	}
	return mf, win, lo
}

func (l *loginRateLimiter) pruneLocked(now time.Time) {
	_, win, _ := l.effectivePolicy()
	cutoff := now.Add(-win)
	for k, rec := range l.records {
		if now.Before(rec.lockedUntil) {
			continue
		}
		if rec.lastSeen.Before(cutoff) {
			delete(l.records, k)
		}
	}
	for len(l.records) >= maxRateLimitEntries {
		var oldestKey string
		var oldestSeen time.Time
		for k, rec := range l.records {
			if oldestKey == "" || rec.lastSeen.Before(oldestSeen) {
				oldestKey = k
				oldestSeen = rec.lastSeen
			}
		}
		if oldestKey == "" {
			break
		}
		delete(l.records, oldestKey)
	}
}

func (l *loginRateLimiter) Allow(ip string) (bool, time.Duration) {
	now := time.Now().UTC()
	_, win, _ := l.effectivePolicy()
	l.mu.Lock()
	defer l.mu.Unlock()
	rec, ok := l.records[ip]
	if !ok {
		return true, 0
	}
	if now.Before(rec.lockedUntil) {
		return false, rec.lockedUntil.Sub(now)
	}
	if rec.lastSeen.Before(now.Add(-win)) {
		delete(l.records, ip)
	}
	return true, 0
}

func (l *loginRateLimiter) RecordFailure(ip string) (bool, int, time.Duration) {
	now := time.Now().UTC()
	maxFails, win, lockout := l.effectivePolicy()
	cutoff := now.Add(-win)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pruneLocked(now)
	rec, ok := l.records[ip]
	if !ok {
		rec = &failRecord{}
		l.records[ip] = rec
	}
	rec.lastSeen = now
	kept := rec.times[:0]
	for _, t := range rec.times {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	kept = append(kept, now)
	rec.times = kept
	if len(rec.times) >= maxFails {
		rec.lockedUntil = now.Add(lockout)
		rec.times = nil
		return true, 0, lockout
	}
	return false, maxFails - len(rec.times), 0
}

func (l *loginRateLimiter) RecordSuccess(ip string) {
	l.mu.Lock()
	delete(l.records, ip)
	l.mu.Unlock()
}

func (l *loginRateLimiter) ResetIP(ip string) {
	l.mu.Lock()
	delete(l.records, ip)
	l.mu.Unlock()
}

func (l *loginRateLimiter) ResetAll() {
	l.mu.Lock()
	l.records = make(map[string]*failRecord)
	l.mu.Unlock()
}

type totpChallengeEntry struct {
	username     string
	ip           string
	panelPath    string
	passwordHash string
	fails        int
	createdAt    time.Time
	expiresAt    time.Time
}

type totpChallengeStore struct {
	mu    sync.Mutex
	items map[string]totpChallengeEntry
}

func newTOTPChallengeStore() *totpChallengeStore {
	return &totpChallengeStore{items: make(map[string]totpChallengeEntry)}
}

func (c *totpChallengeStore) Create(username, ip, panelPath, passwordHash string) string {
	now := time.Now().UTC()
	tok := config.RandomHex(24)
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, v := range c.items {
		if now.After(v.expiresAt) {
			delete(c.items, k)
		}
	}
	for len(c.items) >= maxPending2FA {
		var oldestKey string
		var oldestTime time.Time
		for k, v := range c.items {
			if oldestKey == "" || v.createdAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.createdAt
			}
		}
		if oldestKey == "" {
			break
		}
		delete(c.items, oldestKey)
	}
	c.items[tok] = totpChallengeEntry{
		username:     username,
		ip:           ip,
		panelPath:    panelPath,
		passwordHash: passwordHash,
		createdAt:    now,
		expiresAt:    now.Add(pending2FATTL),
	}
	return tok
}

func (c *totpChallengeStore) Validate(token, ip, panelPath, passwordHash string) (string, bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", false
	}
	now := time.Now().UTC()
	c.mu.Lock()
	defer c.mu.Unlock()
	ent, ok := c.items[token]
	if !ok {
		return "", false
	}
	if now.After(ent.expiresAt) || ent.panelPath != panelPath || ent.passwordHash != passwordHash {
		delete(c.items, token)
		return "", false
	}
	if ent.ip != ip {
		return "", false
	}
	return ent.username, true
}

func (c *totpChallengeStore) RecordFail(token string) (remaining int, exhausted bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ent, ok := c.items[token]
	if !ok {
		return 0, true
	}
	ent.fails++
	if ent.fails >= pending2FAMaxFails {
		delete(c.items, token)
		return 0, true
	}
	c.items[token] = ent
	return pending2FAMaxFails - ent.fails, false
}

func (c *totpChallengeStore) TryAttempt(token, ip, panelPath, passwordHash string, verify func() bool) (validChal, verified bool, remaining int, exhausted bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return false, false, 0, true
	}
	now := time.Now().UTC()
	c.mu.Lock()
	defer c.mu.Unlock()
	ent, ok := c.items[token]
	if !ok {
		return false, false, 0, true
	}
	if now.After(ent.expiresAt) || ent.panelPath != panelPath || ent.passwordHash != passwordHash {
		delete(c.items, token)
		return false, false, 0, true
	}
	if ent.ip != ip {
		return false, false, 0, true
	}
	if verify != nil && verify() {
		delete(c.items, token)
		return true, true, pending2FAMaxFails - ent.fails, false
	}
	ent.fails++
	if ent.fails >= pending2FAMaxFails {
		delete(c.items, token)
		return true, false, 0, true
	}
	c.items[token] = ent
	return true, false, pending2FAMaxFails - ent.fails, false
}

func (c *totpChallengeStore) Consume(token string) {
	c.mu.Lock()
	delete(c.items, token)
	c.mu.Unlock()
}

func (c *totpChallengeStore) ClearAll() {
	c.mu.Lock()
	c.items = make(map[string]totpChallengeEntry)
	c.mu.Unlock()
}

type totpSetupEntry struct {
	secret    string
	username  string
	owner     string
	fails     int
	createdAt time.Time
	expiresAt time.Time
}

type totpSetupStore struct {
	mu    sync.Mutex
	items map[string]totpSetupEntry
}

func newTOTPSetupStore() *totpSetupStore {
	return &totpSetupStore{items: make(map[string]totpSetupEntry)}
}

func (s *totpSetupStore) Create(secret, username, owner string) string {
	now := time.Now().UTC()
	tok := config.RandomHex(20)
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.items {
		if now.After(v.expiresAt) {
			delete(s.items, k)
		}
	}
	for len(s.items) >= maxPending2FASetups {
		var oldestKey string
		var oldestTime time.Time
		for k, v := range s.items {
			if oldestKey == "" || v.createdAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.createdAt
			}
		}
		if oldestKey == "" {
			break
		}
		delete(s.items, oldestKey)
	}
	s.items[tok] = totpSetupEntry{
		secret:    secret,
		username:  username,
		owner:     owner,
		createdAt: now,
		expiresAt: now.Add(pending2FASetupTTL),
	}
	return tok
}

func (s *totpSetupStore) Peek(token, owner string) (string, bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", false
	}
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	ent, ok := s.items[token]
	if !ok {
		return "", false
	}
	if now.After(ent.expiresAt) {
		delete(s.items, token)
		return "", false
	}
	if ent.owner != owner {
		return "", false
	}
	return ent.secret, true
}

func (s *totpSetupStore) RecordFail(token string) (remaining int, exhausted bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ent, ok := s.items[token]
	if !ok {
		return 0, true
	}
	ent.fails++
	if ent.fails >= pending2FAMaxFails {
		delete(s.items, token)
		return 0, true
	}
	s.items[token] = ent
	return pending2FAMaxFails - ent.fails, false
}

func (s *totpSetupStore) TryVerifyAndClaim(token, owner string, verify func(secret string) (int64, bool)) (secret string, matchedStep int64, validSetup, codeOK bool, remaining int, exhausted bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", 0, false, false, 0, true
	}
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	ent, ok := s.items[token]
	if !ok {
		return "", 0, false, false, 0, true
	}
	if now.After(ent.expiresAt) {
		delete(s.items, token)
		return "", 0, false, false, 0, true
	}
	if ent.owner != owner {
		return "", 0, false, false, 0, true
	}
	step, okCode := verify(ent.secret)
	if okCode {
		delete(s.items, token)
		return ent.secret, step, true, true, pending2FAMaxFails - ent.fails, false
	}
	ent.fails++
	if ent.fails >= pending2FAMaxFails {
		delete(s.items, token)
		return "", 0, true, false, 0, true
	}
	s.items[token] = ent
	return "", 0, true, false, pending2FAMaxFails - ent.fails, false
}

func (s *totpSetupStore) Consume(token string) {
	s.mu.Lock()
	delete(s.items, token)
	s.mu.Unlock()
}

func (s *totpSetupStore) ClearAll() {
	s.mu.Lock()
	s.items = make(map[string]totpSetupEntry)
	s.mu.Unlock()
}

func isTrustedUnixProxy(r *http.Request) bool {
	if r.TLS != nil {
		return false
	}
	remoteHost := strings.TrimSpace(r.RemoteAddr)
	if h, _, err := net.SplitHostPort(remoteHost); err == nil {
		remoteHost = h
	}
	return remoteHost == "" || remoteHost == "@"
}

func isSecureCookieRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return isTrustedUnixProxy(r) && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func clientIP(r *http.Request) string {
	remoteHost := strings.TrimSpace(r.RemoteAddr)
	if h, _, err := net.SplitHostPort(remoteHost); err == nil {
		remoteHost = h
	}

	if isTrustedUnixProxy(r) {
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			return xri
		}
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			if idx := strings.IndexByte(xff, ','); idx >= 0 {
				return strings.TrimSpace(xff[:idx])
			}
			return xff
		}
	}
	if remoteHost == "" {
		return "unknown"
	}
	return remoteHost
}

func applyPanelSecurityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'self'")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Robots-Tag", "noindex, nofollow")
}


func hasPathTraversal(p string) bool {
	if p == "" {
		return false
	}
	low := strings.ToLower(p)
	return strings.Contains(low, "..") || strings.Contains(low, "%2e%2e") || strings.Contains(low, "\\") || strings.Contains(low, "%5c") || strings.Contains(low, "%00") || strings.ContainsRune(p, 0)
}

func isAllowedHost(r *http.Request, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	host := strings.TrimSpace(r.Host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(strings.ToLower(host), "[]")
	if host == "127.0.0.1" || host == "localhost" || host == "::1" {

		if r.TLS == nil && strings.TrimSpace(r.Header.Get("X-Forwarded-For")) == "" && strings.TrimSpace(r.Header.Get("X-Real-IP")) == "" {
			peer := strings.TrimSpace(r.RemoteAddr)
			if ph, _, err := net.SplitHostPort(peer); err == nil {
				peer = ph
			}
			peer = strings.Trim(strings.ToLower(peer), "[]")
			if peer == "127.0.0.1" || peer == "::1" {
				return true
			}
		}
	}
	for _, a := range allowed {
		cand := strings.TrimSpace(a)
		if h, _, err := net.SplitHostPort(cand); err == nil {
			cand = h
		}
		cand = strings.Trim(strings.ToLower(cand), "[]")
		if cand != "" && host == cand {
			return true
		}
	}
	return false
}

type htmlInjectWriter struct {
	w          http.ResponseWriter
	method     string
	status     int
	buf        bytes.Buffer
	isHTML     bool
	decided    bool
	basePath   string
	isDeepLink bool
}

func (h *htmlInjectWriter) Header() http.Header {
	return h.w.Header()
}

func (h *htmlInjectWriter) WriteHeader(code int) {
	if h.decided {
		return
	}
	h.decided = true
	h.status = code
	ct := strings.ToLower(h.w.Header().Get("Content-Type"))
	if h.method != http.MethodHead && code == http.StatusOK && strings.Contains(ct, "text/html") {
		h.isHTML = true
		h.w.Header().Del("Content-Length")
		return
	}
	h.w.WriteHeader(code)
}

func (h *htmlInjectWriter) Write(p []byte) (int, error) {
	if !h.decided {
		h.WriteHeader(http.StatusOK)
	}
	if h.isHTML {
		return h.buf.Write(p)
	}
	return h.w.Write(p)
}

func (h *htmlInjectWriter) FlushHTML() {
	if !h.isHTML {
		return
	}
	body := h.buf.String()
	base := strings.TrimRight(h.basePath, "/")
	if h.isDeepLink && base != "" {
		body = strings.ReplaceAll(body, `href="./`, `href="`+base+`/`)
		body = strings.ReplaceAll(body, `src="./`, `src="`+base+`/`)
	}
	if !strings.Contains(body, `name="app-base"`) {
		inject := `<base href="` + base + `/"><meta name="app-base" content="` + base + `">`
		if loc := headTagRe.FindStringIndex(body); loc != nil {
			body = body[:loc[1]] + inject + body[loc[1]:]
		} else {
			body = inject + body
		}
	}
	h.w.WriteHeader(h.status)
	_, _ = h.w.Write([]byte(body))
}

func serveUIWithBasePath(w http.ResponseWriter, r *http.Request, ui http.Handler, basePath string) {
	p := strings.TrimSpace(r.URL.Path)
	deep := p != "" && p != "/" && p != "/index.html"
	iw := &htmlInjectWriter{w: w, method: r.Method, status: http.StatusOK, basePath: basePath, isDeepLink: deep}
	ui.ServeHTTP(iw, r)
	iw.FlushHTML()
}
