package runtime

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/certs"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
	"github.com/umbramux/umbramux/umbramux-core/store"
	"github.com/umbramux/umbramux/umbramux-core/traffic"
)

type BuildResult struct {
	InstanceID string    `json:"instance_id"`
	ModuleID   string    `json:"module_id"`
	Success    bool      `json:"success"`
	Command    string    `json:"command"`
	Output     string    `json:"output"`
	DurationMs int64     `json:"duration_ms"`
	BuiltAt    time.Time `json:"built_at"`
}

type CronRunResult struct {
	InstanceID string    `json:"instance_id"`
	JobID      string    `json:"job_id"`
	Success    bool      `json:"success"`
	Output     string    `json:"output"`
	RanAt      time.Time `json:"ran_at"`
}

type Manager struct {
	cfg      *config.Config
	store    *store.Store
	orch     *docker.Orchestrator
	certs    *certs.Manager
	traffic  *traffic.Manager
	mu       sync.Mutex
	lastTick string
	lastACME string
}

func NewManager(cfg *config.Config, st *store.Store, orch *docker.Orchestrator, cm *certs.Manager) *Manager {
	return &Manager{cfg: cfg, store: st, orch: orch, certs: cm}
}

func (m *Manager) SetTrafficManager(tm *traffic.Manager) {
	m.mu.Lock()
	m.traffic = tm
	m.mu.Unlock()
}

func (m *Manager) BuildInstance(ctx context.Context, instanceID string) (BuildResult, error) {
	inst, ok := m.store.GetInstance(instanceID)
	if !ok {
		return BuildResult{}, fmt.Errorf("instance %q not found", instanceID)
	}
	shellCmd, ok := defaultBuildCommand(inst.ModuleID)
	if !ok {
		return BuildResult{}, fmt.Errorf("module %q does not define a language build pipeline", inst.ModuleID)
	}

	absDir, _ := filepath.Abs(m.orch.InstanceDir(inst.ID))
	imageRef := fmt.Sprintf("%s:%s", inst.Image, inst.PinnedTag)
	args := []string{
		"run", "--rm",
		"-v", fmt.Sprintf("%s:/app", absDir),
		"-w", "/app",
		imageRef,
		"sh", "-c", shellCmd,
	}

	start := time.Now()
	out, err := m.orch.Runner().Run(ctx, absDir, m.cfg.GetDockerBin(), args...)
	res := BuildResult{
		InstanceID: inst.ID,
		ModuleID:   inst.ModuleID,
		Success:    err == nil,
		Command:    shellCmd,
		Output:     strings.TrimSpace(out),
		DurationMs: time.Since(start).Milliseconds(),
		BuiltAt:    time.Now().UTC(),
	}
	if err != nil && res.Output == "" {
		res.Output = err.Error()
	}
	return res, nil
}

func defaultBuildCommand(moduleID string) (string, bool) {
	switch moduleID {
	case "python":

		return "if command -v uv >/dev/null 2>&1 && [ -f pyproject.toml ]; then uv sync; elif [ -f requirements.txt ]; then python -m venv /app/.venv && /app/.venv/bin/pip install --no-cache-dir -r requirements.txt; fi && python -m py_compile *.py", true
	case "golang":
		return "go mod tidy && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /app/server .", true
	case "cpp":
		return "if [ -f CMakeLists.txt ] && command -v cmake >/dev/null 2>&1; then if command -v ninja >/dev/null 2>&1; then cmake -B /app/build -G Ninja && cmake --build /app/build; else cmake -B /app/build && cmake --build /app/build; fi; else g++ -std=c++20 -O2 main.cpp -o /app/worker; fi", true
	case "nodejs":
		return "if [ -f package-lock.json ]; then npm ci; elif [ -f package.json ]; then npm install; fi && node --check index.js", true
	case "rust":
		return "cargo build --release", true
	case "php":
		return "if [ -f composer.json ] && command -v composer >/dev/null 2>&1; then composer install --no-interaction; fi && if [ -f public/index.php ]; then php -l public/index.php; elif [ -f index.php ]; then php -l index.php; fi", true
	case "bash":
		return "bash -n /app/run.sh && chmod +x /app/run.sh", true
	default:
		return "", false
	}
}

func (m *Manager) AddCronJob(instanceID string, job model.CronJob) (model.CronJob, error) {
	inst, ok := m.store.GetInstance(instanceID)
	if !ok {
		return model.CronJob{}, fmt.Errorf("instance %q not found", instanceID)
	}
	if err := ValidateCron(job.Schedule); err != nil {
		return model.CronJob{}, err
	}
	if len(job.Command) == 0 {
		return model.CronJob{}, fmt.Errorf("cron job command is required")
	}
	if job.ID == "" {
		job.ID = "cron-" + config.RandomHex(4)
	}
	if job.Name == "" {
		job.Name = job.ID
	}
	inst.CronJobs = append(inst.CronJobs, job)
	if err := m.store.UpsertInstance(inst); err != nil {
		return model.CronJob{}, err
	}
	return job, nil
}

func (m *Manager) DeleteCronJob(instanceID, jobID string) error {
	inst, ok := m.store.GetInstance(instanceID)
	if !ok {
		return fmt.Errorf("instance %q not found", instanceID)
	}
	next := make([]model.CronJob, 0, len(inst.CronJobs))
	found := false
	for _, j := range inst.CronJobs {
		if j.ID == jobID {
			found = true
			continue
		}
		next = append(next, j)
	}
	if !found {
		return fmt.Errorf("cron job %q not found on instance %q", jobID, instanceID)
	}
	inst.CronJobs = next
	return m.store.UpsertInstance(inst)
}

func (m *Manager) RunCronNow(ctx context.Context, instanceID, jobID string) (CronRunResult, error) {
	inst, ok := m.store.GetInstance(instanceID)
	if !ok {
		return CronRunResult{}, fmt.Errorf("instance %q not found", instanceID)
	}
	idx := -1
	for i, j := range inst.CronJobs {
		if j.ID == jobID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return CronRunResult{}, fmt.Errorf("cron job %q not found on instance %q", jobID, instanceID)
	}
	job := inst.CronJobs[idx]

	var args []string
	var workDir string
	if inst.SourceType == model.SourceTypeCustomCompose {
		if inst.Status != model.StatusRunning {
			return CronRunResult{}, fmt.Errorf("custom_compose instance %q must be running before executing cron job", inst.ID)
		}
		cname, _, rErr := m.orch.ResolveContainerTarget(inst.ID)
		if rErr == nil && strings.TrimSpace(cname) != "" {
			args = append([]string{"exec", cname}, job.Command...)
		} else {
			workDir = m.orch.InstanceDir(inst.ID)
			args = append([]string{"compose", "-p", m.cfg.ComposeProject + "-" + inst.ID, "exec", "-T", inst.ID}, job.Command...)
		}
	} else if inst.Status == model.StatusRunning {
		args = append([]string{"exec", "umbramux-" + inst.ID}, job.Command...)
	} else {
		absDir, _ := filepath.Abs(m.orch.InstanceDir(inst.ID))
		imageRef := fmt.Sprintf("%s:%s", inst.Image, inst.PinnedTag)
		args = append([]string{"run", "--rm", "-v", fmt.Sprintf("%s:/app", absDir), "-w", "/app", imageRef}, job.Command...)
	}

	out, err := m.orch.Runner().Run(ctx, workDir, m.cfg.GetDockerBin(), args...)
	now := time.Now().UTC()
	status := "ok"
	if err != nil {
		status = "error: " + err.Error()
	}

	_ = m.store.UpdateCronJobRun(inst.ID, job.ID, now, status)

	return CronRunResult{
		InstanceID: inst.ID,
		JobID:      job.ID,
		Success:    err == nil,
		Output:     strings.TrimSpace(out),
		RanAt:      now,
	}, err
}

func (m *Manager) Start(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			m.Tick(ctx, now.UTC())
		}
	}
}

func (m *Manager) Tick(ctx context.Context, now time.Time) {
	minuteKey := now.Format("2006-01-02 15:04")
	dayKey := now.Format("2006-01-02")

	m.mu.Lock()
	if m.lastTick == minuteKey {
		m.mu.Unlock()
		return
	}
	m.lastTick = minuteKey

	runACME := (m.certs != nil && m.lastACME != dayKey && now.Hour() >= 3)
	if runACME {
		m.lastACME = dayKey
	}
	runTraffic := (m.traffic != nil && now.Minute()%5 == 0)
	tm := m.traffic
	m.mu.Unlock()

	if runTraffic && tm != nil {
		go func() {
			tCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			rep := tm.PollTraffic(tCtx)
			if len(rep.ResetIDs) > 0 || len(rep.DisabledIDs) > 0 {
				log.Printf("[traffic] polled=%d updated=%d reset=%v disabled=%v", rep.PolledInstances, len(rep.UpdatedIDs), rep.ResetIDs, rep.DisabledIDs)
			}
		}()
	}

	for _, inst := range m.store.ListInstances() {
		for _, job := range inst.CronJobs {
			if !job.Enabled {
				continue
			}
			if MatchesCron(job.Schedule, now) {
				instID, jobID := inst.ID, job.ID
				go func() {
					runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
					defer cancel()
					if _, err := m.RunCronNow(runCtx, instID, jobID); err != nil {
						log.Printf("[cron] %s/%s failed: %v", instID, jobID, err)
					}
				}()
			}
		}
	}

	if runACME {
		go func() {
			renewCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
			defer cancel()
			rep := m.certs.RenewDue(renewCtx, 30)
			if len(rep.Renewed) > 0 || len(rep.Failed) > 0 {
				log.Printf("[acme-renew] checked=%d renewed=%v failed=%v", rep.Checked, rep.Renewed, rep.Failed)
			}

			if len(rep.Renewed) > 0 {
				m.ReloadCertConsumers(renewCtx, rep.Renewed)
			}
		}()
	}
}

func (m *Manager) ReloadCertConsumers(ctx context.Context, domains []string) []string {
	domSet := map[string]bool{}
	for _, d := range domains {
		if k := netutil.NormalizeDomain(d); k != "" {
			domSet[k] = true
		}
	}

	if len(domSet) > 0 {
		for _, c := range m.store.ListCertificates() {
			cDom := netutil.NormalizeDomain(c.Domain)
			sans := c.SANs
			if len(sans) == 0 && c.CertPath != "" {
				sans = netutil.ExtractCertSANsFile(c.CertPath)
			}
			hit := domSet[cDom]
			if !hit {
				for _, s := range sans {
					if domSet[netutil.NormalizeDomain(s)] {
						hit = true
						break
					}
				}
			}
			if hit {
				if cDom != "" {
					domSet[cDom] = true
				}
				for _, s := range sans {
					if ns := netutil.NormalizeDomain(s); ns != "" {
						domSet[ns] = true
					}
				}
			}
		}
	}
	var reloaded []string
	for _, inst := range m.store.ListInstances() {
		if !inst.Enabled || inst.Status != model.StatusRunning {
			continue
		}
		isTLSConsumer := inst.Category == model.CategoryIngress ||
			inst.ModuleID == "hysteria2" || inst.ModuleID == "sing-box" || inst.ModuleID == "naiveproxy" ||
			inst.ModuleID == "xray" || inst.ModuleID == "xray-prepqc" || inst.ModuleID == "xray-1x" || inst.ModuleID == "tuic"
		if !isTLSConsumer {
			continue
		}
		if len(domSet) > 0 && inst.Category != model.CategoryIngress {
			matched := false
			instDom := netutil.NormalizeDomain(inst.TLSCertDomain)
			if domSet[instDom] {
				matched = true
			} else {
				for renewed := range domSet {
					if netutil.CertPatternCoversHost(renewed, instDom) {
						matched = true
						break
					}
				}
			}
			if !matched {
				continue
			}
		}
		if _, rErr := m.orch.Reload(ctx, inst.ID); rErr != nil {
			log.Printf("[cert-reload] reload %s after cert update failed: %v", inst.ID, rErr)
		} else {
			log.Printf("[cert-reload] reloaded %s to apply updated TLS certificate", inst.ID)
			reloaded = append(reloaded, inst.ID)
		}
	}
	return reloaded
}

func ValidateCron(expr string) error {
	fields, err := expandCronFields(expr)
	if err != nil {
		return err
	}
	bounds := [5][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 7}}
	for i, f := range fields {
		if _, err := matchField(f, bounds[i][0], bounds[i][1], bounds[i][0]); err != nil {
			return fmt.Errorf("cron field %d (%q): %w", i+1, f, err)
		}
	}
	return nil
}

func MatchesCron(expr string, t time.Time) bool {
	fields, err := expandCronFields(expr)
	if err != nil {
		return false
	}
	vals := [5]int{t.Minute(), t.Hour(), t.Day(), int(t.Month()), int(t.Weekday())}
	bounds := [5][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 7}}
	for i, f := range fields {
		ok, err := matchField(f, bounds[i][0], bounds[i][1], vals[i])
		if err != nil || !ok {

			if i == 4 && vals[i] == 0 {
				ok7, err7 := matchField(f, bounds[i][0], bounds[i][1], 7)
				if err7 == nil && ok7 {
					continue
				}
			}
			return false
		}
	}
	return true
}

func expandCronFields(expr string) ([]string, error) {
	e := strings.TrimSpace(expr)
	switch strings.ToLower(e) {
	case "@hourly":
		e = "0 * * * *"
	case "@daily", "@midnight":
		e = "0 0 * * *"
	case "@weekly":
		e = "0 0 * * 0"
	case "@monthly":
		e = "0 0 1 * *"
	}
	fields := strings.Fields(e)
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron expression must have 5 fields (min hour dom month dow), got %q", expr)
	}
	return fields, nil
}

func matchField(field string, minVal, maxVal, target int) (bool, error) {
	matched := false
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return false, fmt.Errorf("empty list element")
		}
		step := 1
		rangeExpr := part
		if strings.Contains(part, "/") {
			lhs, rhs, _ := strings.Cut(part, "/")
			s, err := strconv.Atoi(rhs)
			if err != nil || s <= 0 {
				return false, fmt.Errorf("invalid step %q", rhs)
			}
			step = s
			rangeExpr = lhs
		}

		lo, hi := minVal, maxVal
		if rangeExpr != "*" {
			if strings.Contains(rangeExpr, "-") {
				a, b, _ := strings.Cut(rangeExpr, "-")
				v1, err1 := strconv.Atoi(a)
				v2, err2 := strconv.Atoi(b)
				if err1 != nil || err2 != nil || v1 < minVal || v2 > maxVal || v1 > v2 {
					return false, fmt.Errorf("invalid range %q", rangeExpr)
				}
				lo, hi = v1, v2
			} else {
				v, err := strconv.Atoi(rangeExpr)
				if err != nil || v < minVal || v > maxVal {
					return false, fmt.Errorf("value %q out of bounds [%d,%d]", rangeExpr, minVal, maxVal)
				}
				lo = v
				if !strings.Contains(part, "/") {
					hi = v
				}
			}
		}

		if target >= lo && target <= hi && (target-lo)%step == 0 {
			matched = true
		}
	}
	return matched, nil
}
