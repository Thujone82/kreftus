package main

import (
	"math"
	"os"
	"runtime"
	"sync"
	"time"
)

const sysHistoryLen = 24

// SystemHistoryPoint stores one recent sample for sparklines/charts.
type SystemHistoryPoint struct {
	TS     int64   `json:"ts"`
	CPU    float64 `json:"cpu"`
	Mem    float64 `json:"mem"`
	NetBps float64 `json:"netBps"`
}

// SystemMetrics is returned by GET /api/sysinfo and exposed to scripts via System.metrics().
type SystemMetrics struct {
	OK              bool                 `json:"ok"`
	Hostname        string               `json:"hostname"`
	OS              string               `json:"os"`
	Arch            string               `json:"arch"`
	CPUCores        int                  `json:"cpuCores"`
	CPUPct          float64              `json:"cpuPct"`
	MemUsedBytes    uint64               `json:"memUsedBytes"`
	MemTotalBytes   uint64               `json:"memTotalBytes"`
	MemAvailBytes   uint64               `json:"memAvailBytes"`
	MemPct          float64              `json:"memPct"`
	DiskDrive       string               `json:"diskDrive"`
	DiskUsedBytes   uint64               `json:"diskUsedBytes"`
	DiskTotalBytes  uint64               `json:"diskTotalBytes"`
	DiskFreeBytes   uint64               `json:"diskFreeBytes"`
	DiskPct         float64              `json:"diskPct"`
	NetInterface    string               `json:"netInterface"`
	NetRxBps        float64              `json:"netRxBps"`
	NetTxBps        float64              `json:"netTxBps"`
	NetTotalBps     float64              `json:"netTotalBps"`
	NetLinkBps      uint64               `json:"netLinkBps"`
	NetRxTotalBytes uint64               `json:"netRxTotalBytes"`
	NetTxTotalBytes uint64               `json:"netTxTotalBytes"`
	UptimeSec       uint64               `json:"uptimeSec"`
	HasBattery      bool                 `json:"hasBattery"`
	BatteryPct      int                  `json:"batteryPct"`
	IsCharging      bool                 `json:"isCharging"`
	SampledAt       int64                `json:"sampledAt"`
	History         []SystemHistoryPoint `json:"history"`
}

// SystemMonitor periodically samples local host CPU, RAM, disk, and network bandwidth.
type SystemMonitor struct {
	mu      sync.Mutex
	stopCh  chan struct{}
	stopped bool
	started bool

	hasPrevCPU bool
	prevIdle   uint64
	prevKernel uint64
	prevUser   uint64

	hasPrevNet bool
	prevNetAt  time.Time
	prevRx     uint64
	prevTx     uint64

	latest      SystemMetrics
	history     []SystemHistoryPoint
	lastQueried time.Time
}

func NewSystemMonitor() *SystemMonitor {
	host, _ := os.Hostname()
	if host == "" {
		host = "Windows PC"
	}
	return &SystemMonitor{
		stopCh: make(chan struct{}),
		latest: SystemMetrics{
			OK:       true,
			Hostname: host,
			OS:       "Windows",
			Arch:     runtime.GOARCH,
			CPUCores: runtime.NumCPU(),
			History:  []SystemHistoryPoint{},
		},
	}
}

func (m *SystemMonitor) Start() {
	m.mu.Lock()
	if m.started {
		m.mu.Unlock()
		return
	}
	m.started = true
	m.lastQueried = time.Now()
	m.mu.Unlock()

	// Seed baseline counters immediately so the first real tick produces accurate deltas.
	m.sampleOnce()
	go m.loop()
}

func (m *SystemMonitor) Stop() {
	m.mu.Lock()
	if !m.stopped {
		m.stopped = true
		close(m.stopCh)
	}
	m.mu.Unlock()
}

func (m *SystemMonitor) loop() {
	// Take a fast follow-up sample after 350ms so initial widget render already has live CPU/Net deltas.
	initTimer := time.NewTimer(350 * time.Millisecond)
	select {
	case <-m.stopCh:
		initTimer.Stop()
		return
	case <-initTimer.C:
		m.sampleOnce()
	}

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-m.stopCh:
			return
		case <-ticker.C:
			m.mu.Lock()
			idle := !m.lastQueried.IsZero() && time.Since(m.lastQueried) > 2*time.Minute
			m.mu.Unlock()
			if !idle {
				m.sampleOnce()
			}
		}
	}
}

// PeekSnapshot returns the latest cached system metrics without waking the 5-second background sampler.
// If no sample has ever been taken yet, it takes a single baseline sample.
func (m *SystemMonitor) PeekSnapshot() SystemMetrics {
	m.mu.Lock()
	empty := m.latest.SampledAt == 0
	m.mu.Unlock()
	if empty {
		m.sampleOnce()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.latest
	hist := make([]SystemHistoryPoint, len(m.history))
	copy(hist, m.history)
	out.History = hist
	return out
}

// Snapshot returns the most recent local system metrics, sampling immediately if stale.
func (m *SystemMonitor) Snapshot() SystemMetrics {
	m.mu.Lock()
	m.lastQueried = time.Now()
	stale := m.latest.SampledAt == 0 || time.Since(time.Unix(m.latest.SampledAt, 0)) > 5*time.Second
	m.mu.Unlock()
	if stale {
		m.sampleOnce()
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.latest
	hist := make([]SystemHistoryPoint, len(m.history))
	copy(hist, m.history)
	out.History = hist
	return out
}

func (m *SystemMonitor) sampleOnce() {
	raw := collectRawSystemSample()
	now := time.Now()

	m.mu.Lock()
	defer m.mu.Unlock()

	cpuPct := m.latest.CPUPct
	if raw.HasCPU {
		if m.hasPrevCPU {
			dIdle := raw.CPUIdle - m.prevIdle
			dKern := raw.CPUKernel - m.prevKernel
			dUser := raw.CPUUser - m.prevUser
			total := dKern + dUser
			if total > 0 {
				var busy uint64
				if total > dIdle {
					busy = total - dIdle
				}
				cpuPct = round1(math.Min(100, math.Max(0, float64(busy)/float64(total)*100)))
			}
		}
		m.prevIdle = raw.CPUIdle
		m.prevKernel = raw.CPUKernel
		m.prevUser = raw.CPUUser
		m.hasPrevCPU = true
	}

	var rxBps, txBps float64
	if raw.HasNet {
		if m.hasPrevNet {
			dt := now.Sub(m.prevNetAt).Seconds()
			if dt > 0.05 {
				if raw.NetRxBytes >= m.prevRx {
					rxBps = round1(float64(raw.NetRxBytes-m.prevRx) / dt)
				}
				if raw.NetTxBytes >= m.prevTx {
					txBps = round1(float64(raw.NetTxBytes-m.prevTx) / dt)
				}
			}
		}
		m.prevRx = raw.NetRxBytes
		m.prevTx = raw.NetTxBytes
		m.prevNetAt = now
		m.hasPrevNet = true
	}

	host, _ := os.Hostname()
	if host == "" {
		host = m.latest.Hostname
	}

	memPct := 0.0
	if raw.MemTotal > 0 {
		memPct = round1(float64(raw.MemUsed) / float64(raw.MemTotal) * 100)
	}
	diskPct := 0.0
	if raw.DiskTotal > 0 {
		diskPct = round1(float64(raw.DiskUsed) / float64(raw.DiskTotal) * 100)
	}
	totalBps := round1(rxBps + txBps)

	m.latest = SystemMetrics{
		OK:              true,
		Hostname:        host,
		OS:              raw.OSName,
		Arch:            runtime.GOARCH,
		CPUCores:        runtime.NumCPU(),
		CPUPct:          cpuPct,
		MemUsedBytes:    raw.MemUsed,
		MemTotalBytes:   raw.MemTotal,
		MemAvailBytes:   raw.MemAvail,
		MemPct:          memPct,
		DiskDrive:       raw.DiskDrive,
		DiskUsedBytes:   raw.DiskUsed,
		DiskTotalBytes:  raw.DiskTotal,
		DiskFreeBytes:   raw.DiskFree,
		DiskPct:         diskPct,
		NetInterface:    raw.NetInterface,
		NetRxBps:        rxBps,
		NetTxBps:        txBps,
		NetTotalBps:     totalBps,
		NetLinkBps:      raw.NetLinkBps,
		NetRxTotalBytes: raw.NetRxBytes,
		NetTxTotalBytes: raw.NetTxBytes,
		UptimeSec:       raw.UptimeSec,
		HasBattery:      raw.HasBattery,
		BatteryPct:      raw.BatteryPct,
		IsCharging:      raw.IsCharging,
		SampledAt:       now.Unix(),
	}

	// Only push history once we have at least one delta sample
	if m.hasPrevCPU && m.hasPrevNet {
		m.history = append(m.history, SystemHistoryPoint{
			TS:     now.Unix(),
			CPU:    cpuPct,
			Mem:    memPct,
			NetBps: totalBps,
		})
		if len(m.history) > sysHistoryLen {
			m.history = m.history[len(m.history)-sysHistoryLen:]
		}
	}
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

type rawSystemSample struct {
	OSName       string
	HasCPU       bool
	CPUIdle      uint64
	CPUKernel    uint64
	CPUUser      uint64
	MemTotal     uint64
	MemUsed      uint64
	MemAvail     uint64
	DiskDrive    string
	DiskTotal    uint64
	DiskUsed     uint64
	DiskFree     uint64
	HasNet       bool
	NetInterface string
	NetRxBytes   uint64
	NetTxBytes   uint64
	NetLinkBps   uint64
	UptimeSec    uint64
	HasBattery   bool
	BatteryPct   int
	IsCharging   bool
}
