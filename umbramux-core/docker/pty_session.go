package docker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
)

const (
	maxShellSessions  = 16
	shellIdleTimeout  = 30 * time.Minute
	shellReapInterval = 5 * time.Minute
	shellReplayBytes  = 256 * 1024
)

type ptyHandle interface {
	io.ReadWriteCloser
	Resize(cols, rows int) error
	IsPTY() bool
}

type ShellEvent struct {
	Seq      int64  `json:"seq"`
	Chunk    string `json:"chunk,omitempty"`
	Exited   bool   `json:"exited,omitempty"`
	ExitCode int    `json:"exit_code,omitempty"`
}

type ShellSessionInfo struct {
	SessionID  string    `json:"session_id"`
	Container  string    `json:"container"`
	InstanceID string    `json:"instance_id,omitempty"`
	WorkDir    string    `json:"workdir"`
	Shell      string    `json:"shell"`
	PTY        bool      `json:"pty"`
	Running    bool      `json:"running"`
	ExitCode   int       `json:"exit_code"`
	CreatedAt  time.Time `json:"created_at"`
	LastActive time.Time `json:"last_active"`
}

type ShellSession struct {
	id         string
	container  string
	instanceID string
	workdir    string
	shell      string
	createdAt  time.Time
	cmd        *exec.Cmd
	cancel     context.CancelFunc
	handle     ptyHandle

	writeMu sync.Mutex

	mu         sync.Mutex
	lastActive time.Time
	seq        int64
	replay     []ShellEvent
	replaySize int
	subs       map[int]chan ShellEvent
	nextSubID  int
	exited     bool
	exitCode   int
	closed     bool
}

type ShellSessionManager struct {
	orch     *Orchestrator
	mu       sync.Mutex
	sessions map[string]*ShellSession
	stopOnce sync.Once
	stopCh   chan struct{}
}

func NewShellSessionManager(orch *Orchestrator) *ShellSessionManager {
	m := &ShellSessionManager{
		orch:     orch,
		sessions: make(map[string]*ShellSession),
		stopCh:   make(chan struct{}),
	}
	go m.reapLoop()
	return m
}

func (m *ShellSessionManager) reapLoop() {
	ticker := time.NewTicker(shellReapInterval)
	defer ticker.Stop()
	for {
		select {
		case <-m.stopCh:
			return
		case <-ticker.C:
			m.reapStale()
		}
	}
}

func (m *ShellSessionManager) Create(container, workdir, shell string, cols, rows int) (ShellSessionInfo, error) {
	cname, instID, err := m.orch.ResolveContainerTarget(container)
	if err != nil {
		return ShellSessionInfo{}, err
	}
	wd := strings.TrimSpace(workdir)
	if wd == "" && instID != "" {
		if inst, ok := m.orch.store.GetInstance(instID); ok && strings.HasPrefix(inst.BlueprintID, "sandbox:") {
			wd = "/workspace"
		}
	}
	if wd != "" && !isSafeDockerArg(wd) {
		return ShellSessionInfo{}, fmt.Errorf("invalid workdir %q", workdir)
	}
	if cols < 20 {
		cols = 100
	}
	if cols > 400 {
		cols = 400
	}
	if rows < 5 {
		rows = 30
	}
	if rows > 160 {
		rows = 160
	}
	sh := strings.ToLower(strings.TrimSpace(shell))
	if sh != "bash" && sh != "sh" {
		sh = "auto"
	}

	m.reapStale()

	m.mu.Lock()
	if len(m.sessions) >= maxShellSessions {
		m.mu.Unlock()
		return ShellSessionInfo{}, fmt.Errorf("too many active console sessions (max %d)", maxShellSessions)
	}
	m.mu.Unlock()

	args := []string{"exec"}
	if platformSupportsPTY() {
		args = append(args, "-it", "-e", "TERM=xterm-256color", "-e", "COLUMNS="+strconv.Itoa(cols), "-e", "LINES="+strconv.Itoa(rows))
	} else {
		args = append(args, "-i", "-e", "TERM=dumb")
	}
	if wd != "" {
		args = append(args, "-w", wd)
	}
	args = append(args, cname)
	switch sh {
	case "bash":
		args = append(args, "bash", "-l")
	case "sh":
		args = append(args, "sh")
	default:
		args = append(args, "sh", "-c", "if command -v bash >/dev/null 2>&1; then exec bash -l; else exec sh; fi")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, m.orch.cfg.GetDockerBin(), args...)
	handle, err := startShellProcess(cmd, cols, rows)
	if err != nil {
		cancel()
		return ShellSessionInfo{}, fmt.Errorf("start container shell: %w", err)
	}

	now := time.Now().UTC()
	sess := &ShellSession{
		id:         "sh-" + config.RandomHex(8),
		container:  cname,
		instanceID: instID,
		workdir:    wd,
		shell:      sh,
		createdAt:  now,
		lastActive: now,
		cmd:        cmd,
		cancel:     cancel,
		handle:     handle,
		subs:       make(map[int]chan ShellEvent),
	}

	m.mu.Lock()
	if len(m.sessions) >= maxShellSessions {
		m.mu.Unlock()
		cancel()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = handle.Close()
		return ShellSessionInfo{}, fmt.Errorf("too many active console sessions (max %d)", maxShellSessions)
	}
	m.sessions[sess.id] = sess
	m.mu.Unlock()

	go m.pumpOutput(sess)

	return sess.info(), nil
}

func (m *ShellSessionManager) pumpOutput(s *ShellSession) {
	buf := make([]byte, 4096)
	for {
		n, err := s.handle.Read(buf)
		if n > 0 {
			chunk := string(buf[:n])
			s.broadcast(ShellEvent{Chunk: chunk})
		}
		if err != nil {
			break
		}
	}
	exitCode := 0
	if platformSupportsPTY() && s.cmd != nil {
		if wErr := s.cmd.Wait(); wErr != nil {
			var exitErr *exec.ExitError
			if errors.As(wErr, &exitErr) {
				exitCode = exitErr.ExitCode()
			} else {
				exitCode = 1
			}
		}
	}
	_ = s.handle.Close()
	s.markExited(exitCode)
}

func (s *ShellSession) info() ShellSessionInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ShellSessionInfo{
		SessionID:  s.id,
		Container:  s.container,
		InstanceID: s.instanceID,
		WorkDir:    s.workdir,
		Shell:      s.shell,
		PTY:        s.handle != nil && s.handle.IsPTY(),
		Running:    !s.exited && !s.closed,
		ExitCode:   s.exitCode,
		CreatedAt:  s.createdAt,
		LastActive: s.lastActive,
	}
}

func (s *ShellSession) broadcast(ev ShellEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastActive = time.Now().UTC()
	s.seq++
	ev.Seq = s.seq
	if ev.Chunk != "" {
		s.replay = append(s.replay, ev)
		s.replaySize += len(ev.Chunk)
		for s.replaySize > shellReplayBytes && len(s.replay) > 1 {
			s.replaySize -= len(s.replay[0].Chunk)
			s.replay = s.replay[1:]
		}
	}
	for _, ch := range s.subs {
		select {
		case ch <- ev:
		default:
		}
	}
}

func (s *ShellSession) markExited(code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.exited {
		return
	}
	s.exited = true
	s.exitCode = code
	s.seq++
	ev := ShellEvent{Seq: s.seq, Exited: true, ExitCode: code}
	for id, ch := range s.subs {
		select {
		case ch <- ev:
		default:
		}
		close(ch)
		delete(s.subs, id)
	}
}

func (m *ShellSessionManager) Get(id string) (*ShellSession, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[strings.TrimSpace(id)]
	return s, ok
}

func (m *ShellSessionManager) Subscribe(id string, afterSeq int64) ([]ShellEvent, <-chan ShellEvent, func(), bool, int, error) {
	s, ok := m.Get(id)
	if !ok {
		return nil, nil, nil, false, 0, fmt.Errorf("console session %q not found", id)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastActive = time.Now().UTC()
	var replay []ShellEvent
	for _, ev := range s.replay {
		if ev.Seq > afterSeq {
			replay = append(replay, ev)
		}
	}
	if s.exited {
		return replay, nil, func() {}, true, s.exitCode, nil
	}
	ch := make(chan ShellEvent, 128)
	s.nextSubID++
	subID := s.nextSubID
	s.subs[subID] = ch
	unsub := func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if existing, exists := s.subs[subID]; exists {
			delete(s.subs, subID)
			close(existing)
		}
	}
	return replay, ch, unsub, false, 0, nil
}

func (m *ShellSessionManager) Write(id string, data []byte) error {
	s, ok := m.Get(id)
	if !ok {
		return fmt.Errorf("console session %q not found", id)
	}
	s.mu.Lock()
	if s.exited || s.closed {
		s.mu.Unlock()
		return fmt.Errorf("console session %q already closed", id)
	}
	s.lastActive = time.Now().UTC()
	s.mu.Unlock()

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err := s.handle.Write(data)
	return err
}

func (m *ShellSessionManager) Resize(id string, cols, rows int) error {
	s, ok := m.Get(id)
	if !ok {
		return fmt.Errorf("console session %q not found", id)
	}
	s.mu.Lock()
	if s.exited || s.closed {
		s.mu.Unlock()
		return nil
	}
	s.lastActive = time.Now().UTC()
	s.mu.Unlock()
	return s.handle.Resize(cols, rows)
}

func (m *ShellSessionManager) Close(id string) error {
	m.mu.Lock()
	s, ok := m.sessions[strings.TrimSpace(id)]
	if ok {
		delete(m.sessions, s.id)
	}
	m.mu.Unlock()
	if !ok {
		return nil
	}
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	_ = s.handle.Close()
	s.markExited(-1)
	return nil
}

func (m *ShellSessionManager) CloseAll() {
	m.stopOnce.Do(func() {
		if m.stopCh != nil {
			close(m.stopCh)
		}
	})
	m.mu.Lock()
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		_ = m.Close(id)
	}
}

func (m *ShellSessionManager) reapStale() {
	cutoff := time.Now().UTC().Add(-shellIdleTimeout)
	var stale []string
	m.mu.Lock()
	for id, s := range m.sessions {
		s.mu.Lock()
		dead := (s.exited && s.lastActive.Before(time.Now().UTC().Add(-2*time.Minute))) || s.lastActive.Before(cutoff)
		s.mu.Unlock()
		if dead {
			stale = append(stale, id)
		}
	}
	m.mu.Unlock()
	for _, id := range stale {
		_ = m.Close(id)
	}
}
