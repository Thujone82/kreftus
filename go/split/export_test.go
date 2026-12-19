package main

import (
	"context"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
)

func createSyntheticTestVideo(t *testing.T, tools ToolStatus, name string) string {
	t.Helper()
	outPath := filepath.Join(t.TempDir(), name)
	cmd := exec.Command(tools.FFmpegPath,
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=6:size=320x240:rate=30",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=6",
		"-g", "30", "-keyint_min", "30", "-sc_threshold", "0",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-c:a", "aac",
		outPath,
	)
	hideSubprocessWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to generate synthetic test video: %v (%s)", err, string(out))
	}
	return outPath
}

func TestProbeAndLosslessExportSplitAndJoin(t *testing.T) {
	tools := FindMediaTools("", "")
	if !tools.Ready {
		t.Skip("ffmpeg/ffprobe not available")
	}

	ctx := context.Background()
	srcPath := createSyntheticTestVideo(t, tools, "sample.mp4")

	media, err := ProbeMedia(ctx, tools.FFprobePath, srcPath)
	if err != nil {
		t.Fatalf("ProbeMedia err: %v", err)
	}
	if math.Abs(media.DurationSec-6.0) > 0.25 {
		t.Fatalf("DurationSec = %v, want ~6.0", media.DurationSec)
	}
	if len(media.Keyframes) < 5 {
		t.Fatalf("expected >= 5 keyframes, got %v", media.Keyframes)
	}

	// Build project: keep [0..2], drop [2..4], keep [4..6]
	proj := NewProject(srcPath, media, "split")
	proj.AddMarkerAt(2.1) // snaps to 2.0
	proj.AddMarkerAt(3.9) // snaps to 4.0
	proj.ToggleSegment(1) // drop middle [2..4]

	kept := proj.KeptSegments()
	if len(kept) != 2 {
		t.Fatalf("kept count = %d, want 2", len(kept))
	}

	// Test Split export -> sample_01.mp4, sample_02.mp4
	splitTargets := DeriveSplitPaths(SuggestedSplitDialogPath(srcPath), len(kept))
	var splitEvents []ExportProgress
	splitRes, err := ExportSplit(ctx, tools, proj, splitTargets, func(p ExportProgress) {
		splitEvents = append(splitEvents, p)
	})
	if err != nil {
		t.Fatalf("ExportSplit err: %v", err)
	}
	if len(splitEvents) == 0 {
		t.Fatalf("expected ExportSplit progress callbacks")
	}
	splitMaxPct := 0.0
	splitHasTotalSec := false
	for _, ev := range splitEvents {
		if ev.Pct > splitMaxPct {
			splitMaxPct = ev.Pct
		}
		if ev.TotalSec > 0 {
			splitHasTotalSec = true
		}
	}
	if splitMaxPct <= 0 || splitMaxPct > 100 || !splitHasTotalSec {
		t.Fatalf("invalid ExportSplit progress telemetry: maxPct=%.2f hasTotalSec=%v", splitMaxPct, splitHasTotalSec)
	}
	if len(splitRes.Files) != 2 {
		t.Fatalf("split file count = %d, want 2", len(splitRes.Files))
	}
	if splitRes.SourceDur <= 0 || splitRes.SourceBytes <= 0 || len(splitRes.Segments) != 3 {
		t.Fatalf("expected split job metadata, got dur=%.2f bytes=%d segs=%d", splitRes.SourceDur, splitRes.SourceBytes, len(splitRes.Segments))
	}
	for _, f := range splitRes.Files {
		if f.Dur < 1.7 || f.Dur > 2.3 {
			t.Fatalf("split clip %s duration = %.2fs, expected ~2.0s", f.Name, f.Dur)
		}
		if f.SegEnd <= f.SegStart {
			t.Fatalf("split clip %s missing segment range [%.2f..%.2f]", f.Name, f.SegStart, f.SegEnd)
		}
	}

	// Test Join export -> sample_edit.mp4 (~4.0s)
	joinTarget := SuggestedJoinPath(srcPath)
	var joinEvents []ExportProgress
	joinRes, err := ExportJoin(ctx, tools, proj, joinTarget, func(p ExportProgress) {
		joinEvents = append(joinEvents, p)
	})
	if err != nil {
		t.Fatalf("ExportJoin err: %v", err)
	}
	if len(joinEvents) == 0 {
		t.Fatalf("expected ExportJoin progress callbacks")
	}
	joinMaxPct := 0.0
	joinHasTotalSec := false
	for _, ev := range joinEvents {
		if ev.Pct > joinMaxPct {
			joinMaxPct = ev.Pct
		}
		if ev.TotalSec > 0 {
			joinHasTotalSec = true
		}
	}
	if joinMaxPct <= 0 || joinMaxPct > 100 || !joinHasTotalSec {
		t.Fatalf("invalid ExportJoin progress telemetry: maxPct=%.2f hasTotalSec=%v", joinMaxPct, joinHasTotalSec)
	}
	if len(joinRes.Files) != 1 {
		t.Fatalf("join file count = %d, want 1", len(joinRes.Files))
	}
	if joinRes.SourceDur <= 0 || joinRes.SourceBytes <= 0 || len(joinRes.Segments) != 3 {
		t.Fatalf("expected join job metadata, got dur=%.2f bytes=%d segs=%d", joinRes.SourceDur, joinRes.SourceBytes, len(joinRes.Segments))
	}
	if joinRes.Files[0].Dur < 3.6 || joinRes.Files[0].Dur > 4.4 {
		t.Fatalf("joined clip duration = %.2fs, expected ~4.0s", joinRes.Files[0].Dur)
	}
}
