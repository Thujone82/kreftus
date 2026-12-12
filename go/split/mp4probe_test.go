package main

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestTryProbeMP4MatchesFFprobe(t *testing.T) {
	tools := FindMediaTools("", "")
	if !tools.Ready {
		t.Skip("ffmpeg/ffprobe not available")
	}

	dir := t.TempDir()
	// Case 1: Baseline H.264 + AAC MP4
	stdMP4 := filepath.Join(dir, "std.mp4")
	cmd := exec.Command(tools.FFmpegPath,
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=duration=6:size=320x240:rate=30",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=6",
		"-g", "30", "-keyint_min", "30", "-sc_threshold", "0",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-c:a", "aac",
		stdMP4,
	)
	hideSubprocessWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gen std.mp4: %v (%s)", err, string(out))
	}

	// Case 2: B-frame H.264 MP4 (exercises ctts box + elst edit list)
	bframeMP4 := filepath.Join(dir, "bframe.mp4")
	cmd2 := exec.Command(tools.FFmpegPath,
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=duration=6:size=320x240:rate=30",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=6",
		"-g", "30", "-keyint_min", "30", "-bf", "2", "-sc_threshold", "0",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-c:a", "aac",
		bframeMP4,
	)
	hideSubprocessWindow(cmd2)
	if out, err := cmd2.CombinedOutput(); err != nil {
		t.Fatalf("gen bframe.mp4: %v (%s)", err, string(out))
	}

	ctx := context.Background()
	for _, p := range []string{stdMP4, bframeMP4} {
		st, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := tryProbeMP4(p, st.Size(), false)
		if !ok || got == nil {
			t.Fatalf("tryProbeMP4(%s) returned ok=false, expected native MP4 hit", filepath.Base(p))
		}
		want, err := probeMediaFFprobe(ctx, tools.FFprobePath, p, st.Size(), false, nil)
		if err != nil {
			t.Fatalf("probeMediaFFprobe(%s): %v", filepath.Base(p), err)
		}

		if got.VideoCodec != want.VideoCodec || got.AudioCodec != want.AudioCodec || got.HasAudio != want.HasAudio {
			t.Fatalf("%s codec mismatch: got=(%s,%s,%v) want=(%s,%s,%v)", filepath.Base(p),
				got.VideoCodec, got.AudioCodec, got.HasAudio,
				want.VideoCodec, want.AudioCodec, want.HasAudio)
		}
		if got.Width != want.Width || got.Height != want.Height {
			t.Fatalf("%s dims mismatch: got=%dx%d want=%dx%d", filepath.Base(p), got.Width, got.Height, want.Width, want.Height)
		}
		if math.Abs(got.DurationSec-want.DurationSec) > 0.08 {
			t.Fatalf("%s duration mismatch: got=%.4f want=%.4f", filepath.Base(p), got.DurationSec, want.DurationSec)
		}
		if math.Abs(got.FPS-want.FPS) > 0.25 {
			t.Fatalf("%s fps mismatch: got=%.2f want=%.2f", filepath.Base(p), got.FPS, want.FPS)
		}
		if len(got.Keyframes) != len(want.Keyframes) {
			t.Fatalf("%s KF count mismatch: got=%d (%v) want=%d (%v)", filepath.Base(p), len(got.Keyframes), got.Keyframes, len(want.Keyframes), want.Keyframes)
		}
		for i := range got.Keyframes {
			if math.Abs(got.Keyframes[i]-want.Keyframes[i]) > 0.05 {
				t.Fatalf("%s KF[%d] mismatch: got=%.4f want=%.4f", filepath.Base(p), i, got.Keyframes[i], want.Keyframes[i])
			}
		}
		for i := 1; i < len(got.KFRecords); i++ {
			if got.KFRecords[i].CumBytes <= got.KFRecords[i-1].CumBytes {
				t.Fatalf("%s non-monotonic CumBytes at %d: %+v", filepath.Base(p), i, got.KFRecords)
			}
		}
	}

	// Case 3: Fragmented MP4 must cleanly fall back (tryProbeMP4 returns false, ProbeMedia succeeds)
	fragMP4 := filepath.Join(dir, "frag.mp4")
	cmd3 := exec.Command(tools.FFmpegPath,
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=duration=4:size=160x120:rate=15",
		"-g", "15", "-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-movflags", "frag_keyframe+empty_moov",
		fragMP4,
	)
	hideSubprocessWindow(cmd3)
	if out, err := cmd3.CombinedOutput(); err != nil {
		t.Fatalf("gen frag.mp4: %v (%s)", err, string(out))
	}
	stFrag, _ := os.Stat(fragMP4)
	if _, ok := tryProbeMP4(fragMP4, stFrag.Size(), true); ok {
		t.Fatalf("expected fragmented MP4 to return ok=false and fall back to ffprobe")
	}
	fragInfo, err := ProbeMediaVideoOnlyWithProgress(ctx, tools.FFprobePath, fragMP4, nil)
	if err != nil || len(fragInfo.Keyframes) < 3 {
		t.Fatalf("fragmented MP4 ffprobe fallback failed: %v KFs=%d", err, len(fragInfo.Keyframes))
	}
}
