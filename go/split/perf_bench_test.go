package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func buildSyntheticCSV(numVideo, numAudio int) []byte {
	var buf bytes.Buffer
	buf.Grow((numVideo + numAudio) * 42)
	tVideo := 0.0
	tAudio := 0.0
	for i := 0; i < numVideo || i < numAudio; i++ {
		if i < numVideo {
			flags := "___"
			if i%120 == 0 {
				flags = "K__"
			}
			fmt.Fprintf(&buf, "video,0,%.6f,%.6f,14500,%s\n", tVideo, tVideo, flags)
			tVideo += 1.0 / 60.0
		}
		if i < numAudio {
			fmt.Fprintf(&buf, "audio,1,%.6f,%.6f,384,K__\n", tAudio, tAudio)
			tAudio += 0.021333
		}
	}
	return buf.Bytes()
}

func makeBenchApp(b *testing.B) (*splitApp, func()) {
	b.Helper()
	dir := b.TempDir()
	settings := NewSettingsStoreAt(filepath.Join(dir, "settings.json"))
	srv, err := startMediaServer("")
	if err != nil {
		b.Fatalf("startMediaServer: %v", err)
	}
	kfs := make([]float64, 3600)
	for i := range kfs {
		kfs[i] = float64(i) * 2.0
	}
	media := &MediaInfo{
		FilePath:    filepath.Join(dir, "demo.mp4"),
		FileName:    "demo.mp4",
		FileSize:    2_500_000_000,
		DurationSec: 7200.0,
		VideoCodec:  "h264",
		AudioCodec:  "aac",
		Width:       1920,
		Height:      1080,
		FPS:         60.0,
		HasAudio:    true,
		Keyframes:   kfs,
	}
	app := newSplitApp(srv, settings, ToolStatus{Ready: true}, nil)
	proj := NewProject(media.FilePath, media, "join")
	for _, m := range []float64{120, 600, 1500, 2400, 3600, 5000} {
		proj.AddMarkerAt(m)
	}
	wf := &AudioWaveform{
		Ready:       true,
		HasAudio:    true,
		Bins:        4800,
		BinDuration: 1.5,
		PeaksB64:    strings.Repeat("QUFB", 1600),
		RMSB64:      strings.Repeat("QkJC", 1600),
		ActivityB64: strings.Repeat("AAAA", 1600),
	}
	vd := &VisualDelta{
		Ready:       true,
		Bins:        1800,
		BinDuration: 4.0,
		DeltaB64:    strings.Repeat("Q0ND", 600),
		SceneB64:    strings.Repeat("DDDD", 600),
	}
	app.mu.Lock()
	app.proj = proj
	app.waveform = wf
	app.visual = vd
	app.loadSeq = 1
	app.mu.Unlock()
	return app, func() { srv.Close() }
}

func BenchmarkExtractKeyframeRecordsFromCSV(b *testing.B) {
	csvBytes := buildSyntheticCSV(60000, 60000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		recs, cumBytes, err := extractKeyframeRecordsFromCSV(bytes.NewReader(csvBytes), 0, 0, 1000.0, 60.0, 900_000_000, nil)
		if err != nil {
			b.Fatal(err)
		}
		if len(recs) != 500 || cumBytes == 0 {
			b.Fatalf("unexpected recs=%d cum=%d", len(recs), cumBytes)
		}
	}
}

func BenchmarkToggleSegmentRPC(b *testing.B) {
	app, cleanup := makeBenchApp(b)
	defer cleanup()

	req := []byte(`{"id":1,"method":"toggleSegment","params":[0]}`)
	var lastBytes int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		resp, err := app.handleHTTPRPC(req)
		if err != nil {
			b.Fatal(err)
		}
		lastBytes = len(resp)
	}
	b.ReportMetric(float64(lastBytes), "json_bytes/op")
}

func BenchmarkToolCheckOnFileOpen(b *testing.B) {
	tools := FindMediaTools("", "")
	if !tools.Ready {
		b.Skip("ffmpeg/ffprobe not available")
	}
	dir := b.TempDir()
	settings := NewSettingsStoreAt(filepath.Join(dir, "settings.json"))
	app := newSplitApp(nil, settings, tools, nil)
	_ = app
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cfg := settings.Get()
		got := app.ensureToolsReady(cfg)
		if !got.Ready {
			b.Fatal("tools not ready")
		}
	}
}

func createPerfTS15s(t *testing.T, tools ToolStatus, dir string) string {
	t.Helper()
	outPath := filepath.Join(dir, "perf_15s.ts")
	cmd := exec.Command(tools.FFmpegPath,
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=duration=15:size=1280x720:rate=30",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=15",
		"-g", "30", "-keyint_min", "30", "-sc_threshold", "0",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "128k",
		outPath,
	)
	hideSubprocessWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to generate 15s ts perf video: %v (%s)", err, string(out))
	}
	return outPath
}

func createPerfVideo45s(t *testing.T, tools ToolStatus) string {
	t.Helper()
	outPath := filepath.Join(t.TempDir(), "perf_45s.mp4")
	cmd := exec.Command(tools.FFmpegPath,
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=duration=45:size=1280x720:rate=30",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=45",
		"-g", "30", "-keyint_min", "30", "-sc_threshold", "0",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "128k",
		outPath,
	)
	hideSubprocessWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to generate 45s perf video: %v (%s)", err, string(out))
	}
	return outPath
}

func TestPerfValidation(t *testing.T) {
	if os.Getenv("SPLIT_PERF") != "1" {
		t.Skip("set SPLIT_PERF=1 to run end-to-end perf suite")
	}
	tools := FindMediaTools("", "")
	if !tools.Ready {
		t.Skip("ffmpeg/ffprobe not available")
	}

	ctx := context.Background()
	srcPath := createPerfVideo45s(t, tools)
	tsPath := createPerfTS15s(t, tools, filepath.Dir(srcPath))

	// Warm TS once in page cache or measure slimmed fallback
	t0 := time.Now()
	tsMedia, err := ProbeMediaVideoOnlyWithProgress(ctx, tools.FFprobePath, tsPath, nil)
	probeTSGUIDur := time.Since(t0)
	if err != nil || len(tsMedia.Keyframes) < 10 {
		t.Fatalf("ProbeMediaVideoOnly .ts: %v", err)
	}

	// 1. Full stream ProbeMedia
	t0 = time.Now()
	mediaFull, err := ProbeMedia(ctx, tools.FFprobePath, srcPath)
	probeFullDur := time.Since(t0)
	if err != nil {
		t.Fatalf("ProbeMedia: %v", err)
	}

	// 2. GUI Probe (after Opt 3: video-only stream selection)
	t0 = time.Now()
	mediaGUI, err := ProbeMediaVideoOnlyWithProgress(ctx, tools.FFprobePath, srcPath, nil)
	probeGUIDur := time.Since(t0)
	if err != nil {
		t.Fatalf("ProbeMedia GUI: %v", err)
	}
	if len(mediaGUI.Keyframes) != len(mediaFull.Keyframes) {
		t.Fatalf("keyframe count mismatch: full=%d gui=%d", len(mediaFull.Keyframes), len(mediaGUI.Keyframes))
	}

	// 3. Audio-only waveform analysis
	t0 = time.Now()
	wf, err := ExtractAudioWaveform(ctx, tools.FFmpegPath, srcPath, mediaGUI.DurationSec, mediaGUI.HasAudio)
	audioOnlyDur := time.Since(t0)
	if err != nil || !wf.Ready {
		t.Fatalf("ExtractAudioWaveform: %v", err)
	}

	// 4. Visual-only delta analysis
	t0 = time.Now()
	vd, err := ExtractVisualDelta(ctx, tools.FFmpegPath, mediaGUI)
	visualOnlyDur := time.Since(t0)
	if err != nil || !vd.Ready {
		t.Fatalf("ExtractVisualDelta: %v", err)
	}

	// 5. Audio + Visual parallel load simulation
	t0 = time.Now()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = ExtractAudioWaveform(ctx, tools.FFmpegPath, srcPath, mediaGUI.DurationSec, mediaGUI.HasAudio)
	}()
	go func() {
		defer wg.Done()
		_, _ = ExtractVisualDelta(ctx, tools.FFmpegPath, mediaGUI)
	}()
	wg.Wait()
	analysisParallelDur := time.Since(t0)

	// 6. ExportJoin with 3 kept segments
	proj := NewProject(srcPath, mediaFull, "join")
	for _, m := range []float64{10, 15, 25, 30} {
		proj.AddMarkerAt(m)
	}
	proj.ToggleSegment(1)
	proj.ToggleSegment(3)

	joinOut := filepath.Join(filepath.Dir(srcPath), "joined_perf.mp4")
	t0 = time.Now()
	joinRes, err := ExportJoin(ctx, tools, proj, joinOut, nil)
	exportJoinDur := time.Since(t0)
	if err != nil || len(joinRes.Files) != 1 {
		t.Fatalf("ExportJoin: %v", err)
	}

	// 6b. ExportSplit with 3 kept segments
	splitTargets := DeriveSplitPaths(SuggestedSplitDialogPath(srcPath), 3)
	t0 = time.Now()
	splitRes, err := ExportSplit(ctx, tools, proj, splitTargets, nil)
	exportSplitDur := time.Since(t0)
	if err != nil || len(splitRes.Files) != 3 {
		t.Fatalf("ExportSplit: %v", err)
	}

	// 6c. Tool check latency on file open
	settings := NewSettingsStoreAt(filepath.Join(filepath.Dir(srcPath), "perf_settings.json"))
	app := newSplitApp(nil, settings, tools, nil)
	cfg := settings.Get()
	t0 = time.Now()
	_ = app.ensureToolsReady(cfg)
	toolsCheckDur := time.Since(t0)

	// 7. ProbeOutputSegment average over 3 calls
	var probeOutTotal time.Duration
	for i := 0; i < 3; i++ {
		t0 = time.Now()
		_ = ProbeOutputSegment(ctx, tools.FFprobePath, joinOut, mediaFull.FPS)
		probeOutTotal += time.Since(t0)
	}
	probeOutAvg := probeOutTotal / 3

	// 8. Concurrent 4x /scrub cold request + cache hit latency
	srv, err := startMediaServer(tools.FFmpegPath)
	if err != nil {
		t.Fatalf("startMediaServer: %v", err)
	}
	defer srv.Close()
	srv.SetActiveVideo(srcPath, mediaFull.VideoCodec)

	client := &http.Client{Timeout: 20 * time.Second}
	t0 = time.Now()
	var swg sync.WaitGroup
	for i := 0; i < 4; i++ {
		swg.Add(1)
		go func() {
			defer swg.Done()
			resp, rErr := client.Get(srv.baseURL + "/scrub?t=15.000000")
			if rErr != nil {
				t.Errorf("GET /scrub: %v", rErr)
				return
			}
			_, _ = io.ReadAll(resp.Body)
			_ = resp.Body.Close()
		}()
	}
	swg.Wait()
	scrubConcurrent4xDur := time.Since(t0)

	t0 = time.Now()
	resp, err := client.Get(srv.baseURL + "/scrub?t=15.000000")
	if err != nil {
		t.Fatalf("GET /scrub warm: %v", err)
	}
	_, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	scrubWarmDur := time.Since(t0)

	t.Logf("PERF_METRIC probe_ts_gui_ms=%.2f", float64(probeTSGUIDur.Microseconds())/1000.0)
	t.Logf("PERF_METRIC export_split_3segs_ms=%.2f", float64(exportSplitDur.Microseconds())/1000.0)
	t.Logf("PERF_METRIC tools_open_check_ms=%.3f", float64(toolsCheckDur.Microseconds())/1000.0)
	t.Logf("PERF_METRIC probe_full_ms=%.2f", float64(probeFullDur.Microseconds())/1000.0)
	t.Logf("PERF_METRIC probe_gui_ms=%.2f", float64(probeGUIDur.Microseconds())/1000.0)
	t.Logf("PERF_METRIC audio_only_ms=%.2f", float64(audioOnlyDur.Microseconds())/1000.0)
	t.Logf("PERF_METRIC visual_only_ms=%.2f", float64(visualOnlyDur.Microseconds())/1000.0)
	t.Logf("PERF_METRIC analysis_parallel_ms=%.2f", float64(analysisParallelDur.Microseconds())/1000.0)
	t.Logf("PERF_METRIC export_join_3segs_ms=%.2f", float64(exportJoinDur.Microseconds())/1000.0)
	t.Logf("PERF_METRIC probe_output_segment_ms=%.2f", float64(probeOutAvg.Microseconds())/1000.0)
	t.Logf("PERF_METRIC scrub_concurrent_4x_ms=%.2f", float64(scrubConcurrent4xDur.Microseconds())/1000.0)
	t.Logf("PERF_METRIC scrub_cache_hit_ms=%.3f", float64(scrubWarmDur.Microseconds())/1000.0)
}
