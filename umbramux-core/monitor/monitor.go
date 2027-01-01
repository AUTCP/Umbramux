package monitor

import (
	"bufio"
	"context"
	"fmt"
	"math"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
)

type Collector struct {
	orch         *docker.Orchestrator
	mu           sync.Mutex
	lastRx       uint64
	lastTx       uint64
	lastProbe    time.Time
	lastCPUTotal uint64
	lastCPUIdle  uint64
	hasCPUSample bool
}

func NewCollector(orch *docker.Orchestrator) *Collector {
	return &Collector{orch: orch}
}

func (c *Collector) Collect(ctx context.Context) model.SystemMetrics {
	host, _ := os.Hostname()
	diskTotal, diskUsed := readDiskUsage("")
	m := model.SystemMetrics{
		Hostname:     host,
		PublicIP:     netutil.DetectPublicIP(ctx),
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		NumCPU:       runtime.NumCPU(),
		DiskTotal:    diskTotal,
		DiskUsed:     diskUsed,
		Port443InUse: isPortInUse(443),
		Port80InUse:  isPortInUse(80),
		CollectedAt:  time.Now().UTC(),
	}

	if runtime.GOOS == "linux" {
		m.MemTotalBytes, m.MemUsedBytes = readLinuxMemInfo()
		m.UptimeSeconds = readLinuxUptime()
		m.CPUPercent, m.NetRxBytesSec, m.NetTxBytesSec = c.sampleLinuxCPUAndNet()
	}

	if c.orch != nil {
		m.DockerOK = c.orch.CheckDocker(ctx)
		if m.DockerOK {
			if containers, err := c.orch.ListContainers(ctx, true); err == nil {
				m.Containers = containers
			}
		}
	}
	return m
}

func (c *Collector) sampleLinuxCPUAndNet() (cpuPct float64, rxRate, txRate uint64) {
	total1, idle1, cpuOK := readLinuxCPUTimes()
	rx1, tx1 := readLinuxNetBytes()
	now1 := time.Now()

	c.mu.Lock()
	cold := !c.hasCPUSample || c.lastProbe.IsZero()
	if !cold {
		prevTotal, prevIdle := c.lastCPUTotal, c.lastCPUIdle
		prevRx, prevTx, prevProbe := c.lastRx, c.lastTx, c.lastProbe
		c.lastCPUTotal = total1
		c.lastCPUIdle = idle1
		c.lastRx = rx1
		c.lastTx = tx1
		c.lastProbe = now1
		c.mu.Unlock()
		if cpuOK {
			cpuPct = calcCPUPercent(prevTotal, prevIdle, total1, idle1)
		}
		rxRate, txRate = calcNetRates(prevRx, prevTx, rx1, tx1, now1.Sub(prevProbe).Seconds())
		return cpuPct, rxRate, txRate
	}
	c.mu.Unlock()

	time.Sleep(120 * time.Millisecond)
	total2, idle2, cpuOK2 := readLinuxCPUTimes()
	rx2, tx2 := readLinuxNetBytes()
	now2 := time.Now()

	c.mu.Lock()
	c.lastCPUTotal = total2
	c.lastCPUIdle = idle2
	c.hasCPUSample = cpuOK2
	c.lastRx = rx2
	c.lastTx = tx2
	c.lastProbe = now2
	c.mu.Unlock()

	if cpuOK && cpuOK2 {
		cpuPct = calcCPUPercent(total1, idle1, total2, idle2)
	}
	rxRate, txRate = calcNetRates(rx1, tx1, rx2, tx2, now2.Sub(now1).Seconds())
	return cpuPct, rxRate, txRate
}

func calcNetRates(prevRx, prevTx, curRx, curTx uint64, dt float64) (uint64, uint64) {
	if dt <= 0.05 {
		return 0, 0
	}
	var rxRate, txRate uint64
	if curRx >= prevRx {
		rxRate = uint64(float64(curRx-prevRx) / dt)
	}
	if curTx >= prevTx {
		txRate = uint64(float64(curTx-prevTx) / dt)
	}
	return rxRate, txRate
}

func calcCPUPercent(prevTotal, prevIdle, curTotal, curIdle uint64) float64 {
	if curTotal <= prevTotal {
		return 0
	}
	dTotal := float64(curTotal - prevTotal)
	dIdle := float64(0)
	if curIdle > prevIdle {
		dIdle = float64(curIdle - prevIdle)
	}
	pct := (1.0 - dIdle/dTotal) * 100.0
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return math.Round(pct*100) / 100
}

func readLinuxCPUTimes() (total, idle uint64, ok bool) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return 0, 0, false
	}
	fields := strings.Fields(sc.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0, false
	}
	for i := 1; i < len(fields); i++ {
		v, err := strconv.ParseUint(fields[i], 10, 64)
		if err != nil {
			continue
		}
		total += v

		if i == 4 || i == 5 {
			idle += v
		}
	}
	return total, idle, total > 0
}

func isPortInUse(port int) bool {

	if found, ok := checkLinuxProcNetTCPListening(port); ok {
		return found
	}
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 150*time.Millisecond)
	if err == nil {
		_ = conn.Close()
		return true
	}
	return false
}

func checkLinuxProcNetTCPListening(port int) (listening bool, available bool) {
	hexPort := fmt.Sprintf("%04X", port)
	checkedAny := false
	for _, procPath := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		f, err := os.Open(procPath)
		if err != nil {
			continue
		}
		checkedAny = true
		sc := bufio.NewScanner(f)
		_ = sc.Scan()
		for sc.Scan() {
			fields := strings.Fields(sc.Text())
			if len(fields) < 4 {
				continue
			}

			if fields[3] != "0A" {
				continue
			}
			if _, pHex, ok := strings.Cut(fields[1], ":"); ok && strings.EqualFold(pHex, hexPort) {
				_ = f.Close()
				return true, true
			}
		}
		_ = f.Close()
	}
	return false, checkedAny
}

func readLinuxMemInfo() (total, used uint64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	var memTotal, memAvail uint64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		val, _ := strconv.ParseUint(fields[1], 10, 64)
		switch fields[0] {
		case "MemTotal:":
			memTotal = val * 1024
		case "MemAvailable:":
			memAvail = val * 1024
		}
	}
	if memTotal >= memAvail {
		return memTotal, memTotal - memAvail
	}
	return memTotal, 0
}

func readLinuxUptime() uint64 {
	raw, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(raw))
	if len(fields) == 0 {
		return 0
	}
	f, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	return uint64(f)
}

func readLinuxNetBytes() (rxTotal, txTotal uint64) {
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.Contains(line, ":") {
			continue
		}
		iface, rest, _ := strings.Cut(line, ":")
		iface = strings.TrimSpace(iface)

		if iface == "lo" || strings.HasPrefix(iface, "docker") || strings.HasPrefix(iface, "br-") || strings.HasPrefix(iface, "veth") {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) < 9 {
			continue
		}
		rx, _ := strconv.ParseUint(fields[0], 10, 64)
		tx, _ := strconv.ParseUint(fields[8], 10, 64)
		rxTotal += rx
		txTotal += tx
	}
	return rxTotal, txTotal
}
