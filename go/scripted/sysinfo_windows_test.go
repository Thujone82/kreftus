//go:build windows

package main

import (
	"testing"
	"time"
)

func TestSystemMonitorWindowsMetrics(t *testing.T) {
	m := NewSystemMonitor()
	m.Start()
	defer m.Stop()

	time.Sleep(500 * time.Millisecond)
	s := m.Snapshot()

	if !s.OK {
		t.Fatal("expected OK=true")
	}
	if s.CPUCores <= 0 {
		t.Fatalf("expected positive CPUCores, got %d", s.CPUCores)
	}
	if s.CPUPct < 0 || s.CPUPct > 100 {
		t.Fatalf("unexpected CPUPct: %v", s.CPUPct)
	}
	if s.MemTotalBytes == 0 || s.MemUsedBytes == 0 {
		t.Fatalf("expected non-zero RAM metrics: used=%d total=%d", s.MemUsedBytes, s.MemTotalBytes)
	}
	if s.DiskTotalBytes == 0 {
		t.Fatalf("expected non-zero Disk metrics: drive=%s total=%d", s.DiskDrive, s.DiskTotalBytes)
	}
	if s.UptimeSec == 0 {
		t.Fatalf("expected positive UptimeSec, got %d", s.UptimeSec)
	}
	if s.NetRxTotalBytes == 0 && s.NetTxTotalBytes == 0 {
		t.Logf("warning: net counters were zero (iface=%q)", s.NetInterface)
	}
	t.Logf("Host=%s CPU=%.1f%% (%dc) RAM=%.1f%% (%d/%d MiB) Disk=%s %.1f%% Net=%s rx=%.0fB/s tx=%.0fB/s link=%dMB/s up=%ds hist=%d",
		s.Hostname, s.CPUPct, s.CPUCores, s.MemPct,
		s.MemUsedBytes/(1024*1024), s.MemTotalBytes/(1024*1024),
		s.DiskDrive, s.DiskPct, s.NetInterface, s.NetRxBps, s.NetTxBps,
		s.NetLinkBps/(1024*1024), s.UptimeSec, len(s.History))
}
