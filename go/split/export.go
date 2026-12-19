package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ExportProgress reports live export status to GUI or CLI callers.
type ExportProgress struct {
	Current     int     `json:"current"`
	Total       int     `json:"total"`
	Label       string  `json:"label"`
	Phase       string  `json:"phase"`
	Pct         float64 `json:"pct,omitempty"`
	OutSec      float64 `json:"outSec,omitempty"`
	TotalSec    float64 `json:"totalSec,omitempty"`
	BytesDone   int64   `json:"bytesDone,omitempty"`
	SpeedBytesS float64 `json:"speedBytesS,omitempty"`
	Finalizing  bool    `json:"finalizing,omitempty"`
}

type ffmpegTickFunc func(outSec float64, totalBytes int64, ended bool)

// ExportOutputFile describes a single generated output file.
type ExportOutputFile struct {
	Index    int     `json:"index"`
	Name     string  `json:"name"`
	Path     string  `json:"path"`
	Bytes    int64   `json:"bytes"`
	Dur      float64 `json:"dur"`
	Frames   int     `json:"frames"`
	SegStart float64 `json:"segStart,omitempty"`
	SegEnd   float64 `json:"segEnd,omitempty"`
}

// ExportResult summarizes a completed export run.
type ExportResult struct {
	Mode        string             `json:"mode"`
	Files       []ExportOutputFile `json:"files"`
	TotalBytes  int64              `json:"totalBytes"`
	SourceDur   float64            `json:"sourceDur,omitempty"`
	SourceBytes int64              `json:"sourceBytes,omitempty"`
	Segments    []Segment          `json:"segments,omitempty"`
}

type ProgressFunc func(ExportProgress)

func randomTag() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func isMP4Family(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".mp4" || ext == ".m4v" || ext == ".mov"
}

func formatFFmpegSec(sec float64) string {
	return strconv.FormatFloat(sec, 'f', 6, 64)
}

func moveReplace(src, dst string) error {
	if err := os.Remove(dst); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Rename(src, dst)
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func sumSegDur(segs []Segment) float64 {
	total := 0.0
	for _, s := range segs {
		total += math.Max(0, s.End-s.Start)
	}
	return total
}

func parseFFmpegClock(val string) (float64, bool) {
	val = strings.TrimSpace(val)
	if val == "" || val == "N/A" || strings.HasPrefix(val, "-") {
		return 0, false
	}
	parts := strings.Split(val, ":")
	if len(parts) != 3 {
		return 0, false
	}
	h, err1 := strconv.ParseFloat(parts[0], 64)
	m, err2 := strconv.ParseFloat(parts[1], 64)
	s, err3 := strconv.ParseFloat(parts[2], 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, false
	}
	return h*3600 + m*60 + s, true
}

func runFFmpegWithProgress(ctx context.Context, ffmpegPath string, args []string, onTick ffmpegTickFunc) (string, error) {
	fullArgs := make([]string, 0, len(args)+3)
	if len(args) >= 3 && args[0] == "-hide_banner" && args[1] == "-loglevel" {
		fullArgs = append(fullArgs, args[:3]...)
		fullArgs = append(fullArgs, "-progress", "pipe:1", "-nostats")
		fullArgs = append(fullArgs, args[3:]...)
	} else {
		fullArgs = append(fullArgs, "-progress", "pipe:1", "-nostats")
		fullArgs = append(fullArgs, args...)
	}

	cmd := exec.CommandContext(ctx, ffmpegPath, fullArgs...)
	hideSubprocessWindow(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		return "", err
	}

	var outSec float64
	var totalBytes int64
	var hasUS bool
	var lastEmit time.Time

	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := line[:eq]
		val := line[eq+1:]
		switch key {
		case "out_time_us":
			if v, err := strconv.ParseInt(val, 10, 64); err == nil && v >= 0 {
				outSec = float64(v) / 1e6
				hasUS = true
			}
		case "out_time_ms":
			if !hasUS {
				if v, err := strconv.ParseInt(val, 10, 64); err == nil && v >= 0 {
					outSec = float64(v) / 1e6
					hasUS = true
				}
			}
		case "out_time":
			if !hasUS {
				if sec, ok := parseFFmpegClock(val); ok {
					outSec = sec
				}
			}
		case "total_size":
			if val != "N/A" {
				if v, err := strconv.ParseInt(val, 10, 64); err == nil && v >= 0 {
					totalBytes = v
				}
			}
		case "progress":
			ended := val == "end"
			if onTick != nil && (ended || lastEmit.IsZero() || time.Since(lastEmit) >= 100*time.Millisecond) {
				lastEmit = time.Now()
				onTick(outSec, totalBytes, ended)
			}
			hasUS = false
		}
	}

	waitErr := cmd.Wait()
	return strings.TrimSpace(stderrBuf.String()), waitErr
}

// sliceSegmentLossless copies [startSec, endSec] via ffmpeg -c copy with keyframe-safe seek bounds.
func sliceSegmentLossless(ctx context.Context, ffmpegPath string, media *MediaInfo, startSec, endSec float64, outPath string, faststart bool, onTick ffmpegTickFunc) error {
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}

	kfs := media.Keyframes
	actualStart := 0.0
	if startSec > 0.001 {
		nextKf := endSec
		idx := sort.Search(len(kfs), func(i int) bool { return kfs[i] > startSec+0.0005 })
		if idx < len(kfs) && kfs[idx] < nextKf {
			nextKf = kfs[idx]
		}
		epsStart := math.Min(0.002, 0.2*math.Max(0.0, nextKf-startSec))
		seekAt := startSec + epsStart
		actualStart = startSec
		args = append(args, "-noaccurate_seek", "-ss", formatFFmpegSec(seekAt))
	}

	args = append(args, "-i", media.FilePath)

	if endSec < media.DurationSec-0.005 {
		prevKf := actualStart
		idx := sort.Search(len(kfs), func(i int) bool { return kfs[i] >= endSec-0.0005 })
		if idx > 0 && kfs[idx-1] > prevKf {
			prevKf = kfs[idx-1]
		}
		epsEnd := math.Min(0.002, 0.2*math.Max(0.0, endSec-prevKf))
		dur := (endSec - epsEnd) - actualStart
		if dur <= 0.001 {
			dur = math.Max(0.01, endSec-actualStart)
		}
		args = append(args, "-t", formatFFmpegSec(dur))
	}

	args = append(args,
		"-c", "copy",
		"-map", "0:v:0",
		"-map", "0:a?",
		"-avoid_negative_ts", "make_zero",
	)
	if faststart && isMP4Family(outPath) {
		args = append(args, "-movflags", "+faststart")
	}
	args = append(args, outPath)

	stderrMsg, err := runFFmpegWithProgress(ctx, ffmpegPath, args, onTick)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if stderrMsg == "" {
			stderrMsg = err.Error()
		}
		return fmt.Errorf("ffmpeg slice failed: %s", stderrMsg)
	}
	if st, err := os.Stat(outPath); err != nil || st.Size() == 0 {
		return fmt.Errorf("ffmpeg produced an empty output file")
	}
	return nil
}

// ExportSplit exports each kept segment sequentially to targetPaths (`_01`, `_02`, ...).
func ExportSplit(ctx context.Context, tools ToolStatus, proj *ProjectState, targetPaths []string, onProgress ProgressFunc) (*ExportResult, error) {
	if !tools.Ready {
		return nil, fmt.Errorf("%s", tools.Error)
	}
	if proj == nil || proj.Media == nil {
		return nil, fmt.Errorf("no video loaded")
	}
	kept := proj.KeptSegments()
	if len(kept) == 0 {
		return nil, fmt.Errorf("no kept segments selected for export")
	}
	if len(targetPaths) != len(kept) {
		return nil, fmt.Errorf("target path count (%d) does not match kept segment count (%d)", len(targetPaths), len(kept))
	}

	tag := randomTag()
	var tempFiles []string
	defer func() {
		for _, tf := range tempFiles {
			_ = os.Remove(tf)
		}
	}()

	res := &ExportResult{
		Mode:        "split",
		Files:       make([]ExportOutputFile, len(kept)),
		SourceDur:   proj.Media.DurationSec,
		SourceBytes: proj.Media.FileSize,
		Segments:    proj.Segments(),
	}

	if len(kept) == 1 {
		seg := kept[0]
		dstPath := targetPaths[0]
		dstDir := filepath.Dir(dstPath)
		dstExt := filepath.Ext(dstPath)
		if err := os.MkdirAll(dstDir, 0o755); err != nil {
			return nil, err
		}
		tmpPath := filepath.Join(dstDir, fmt.Sprintf("__split_tmp_%s_%02d%s", tag, 1, dstExt))
		tempFiles = append(tempFiles, tmpPath)
		expectedDur := math.Max(0, seg.End-seg.Start)
		baseName := filepath.Base(dstPath)
		isMP4 := isMP4Family(dstPath)
		maxCopyPct := 98.0
		if isMP4 {
			maxCopyPct = 88.0
		}
		started := time.Now()
		if onProgress != nil {
			onProgress(ExportProgress{
				Current:  1,
				Total:    1,
				Label:    baseName,
				Phase:    "Writing segment 1 of 1...",
				Pct:      2,
				TotalSec: expectedDur,
			})
		}
		var tick ffmpegTickFunc
		if onProgress != nil {
			tick = func(outSec float64, totalBytes int64, ended bool) {
				speed := 0.0
				if totalBytes > 0 {
					speed = float64(totalBytes) / math.Max(0.05, time.Since(started).Seconds())
				}
				if ended && isMP4 {
					onProgress(ExportProgress{
						Current:     1,
						Total:       1,
						Label:       baseName,
						Phase:       "Optimizing MP4 for fast playback (+faststart)...",
						Pct:         92,
						OutSec:      expectedDur,
						TotalSec:    expectedDur,
						BytesDone:   totalBytes,
						SpeedBytesS: speed,
						Finalizing:  true,
					})
					return
				}
				frac := 0.0
				if expectedDur > 0 {
					frac = clampFloat(outSec/expectedDur, 0, 1)
				}
				onProgress(ExportProgress{
					Current:     1,
					Total:       1,
					Label:       baseName,
					Phase:       "Writing segment 1 of 1...",
					Pct:         2 + frac*(maxCopyPct-2),
					OutSec:      outSec,
					TotalSec:    expectedDur,
					BytesDone:   totalBytes,
					SpeedBytesS: speed,
				})
			}
		}
		if err := sliceSegmentLossless(ctx, tools.FFmpegPath, proj.Media, seg.Start, seg.End, tmpPath, true, tick); err != nil {
			return nil, err
		}
		if err := moveReplace(tmpPath, dstPath); err != nil {
			return nil, fmt.Errorf("failed to write %s: %w", baseName, err)
		}
		probe := ProbeOutputSegment(ctx, tools.FFprobePath, dstPath, proj.Media.FPS)
		res.TotalBytes = probe.Bytes
		res.Files[0] = ExportOutputFile{
			Index:    1,
			Name:     baseName,
			Path:     dstPath,
			Bytes:    probe.Bytes,
			Dur:      probe.Dur,
			Frames:   probe.Frames,
			SegStart: seg.Start,
			SegEnd:   seg.End,
		}
		if onProgress != nil {
			onProgress(ExportProgress{
				Current:   1,
				Total:     1,
				Label:     baseName,
				Phase:     "Complete",
				Pct:       100,
				OutSec:    probe.Dur,
				TotalSec:  expectedDur,
				BytesDone: probe.Bytes,
			})
		}
		return res, nil
	}

	tmpPaths := make([]string, len(kept))
	for i, dstPath := range targetPaths {
		dstDir := filepath.Dir(dstPath)
		if err := os.MkdirAll(dstDir, 0o755); err != nil {
			return nil, err
		}
		tmpPath := filepath.Join(dstDir, fmt.Sprintf("__split_tmp_%s_%02d%s", tag, i+1, filepath.Ext(dstPath)))
		tmpPaths[i] = tmpPath
		tempFiles = append(tempFiles, tmpPath)
	}

	splitCtx, cancelSplit := context.WithCancel(ctx)
	defer cancelSplit()
	maxPar := 3
	if len(kept) < maxPar {
		maxPar = len(kept)
	}
	sem := make(chan struct{}, maxPar)
	totalExpectedDur := sumSegDur(kept)
	outMicros := make([]atomic.Int64, len(kept))
	bytesArr := make([]atomic.Int64, len(kept))
	started := time.Now()
	var emitMu sync.Mutex
	var lastEmitNano atomic.Int64
	var doneCount atomic.Int32
	var errMu sync.Mutex
	var firstErr error
	var wg sync.WaitGroup

	emitSplit := func(force bool, curDone int, label string) {
		if onProgress == nil {
			return
		}
		if !force {
			last := lastEmitNano.Load()
			if last != 0 && time.Now().UnixNano()-last < int64(100*time.Millisecond) {
				return
			}
		}
		emitMu.Lock()
		defer emitMu.Unlock()
		if !force {
			last := lastEmitNano.Load()
			if last != 0 && time.Now().UnixNano()-last < int64(100*time.Millisecond) {
				return
			}
		}
		lastEmitNano.Store(time.Now().UnixNano())
		var sumMicros int64
		var sumBytes int64
		for i := range kept {
			sumMicros += outMicros[i].Load()
			sumBytes += bytesArr[i].Load()
		}
		sumOutSec := float64(sumMicros) / 1e6
		frac := 0.0
		if totalExpectedDur > 0 {
			frac = clampFloat(sumOutSec/totalExpectedDur, 0, 1)
		}
		if curDone < 0 {
			curDone = int(doneCount.Load())
		}
		phase := fmt.Sprintf("Writing segments (%d of %d done)...", curDone, len(kept))
		if force && curDone > 0 {
			phase = fmt.Sprintf("Wrote segment %d of %d...", curDone, len(kept))
		}
		speed := 0.0
		if sumBytes > 0 {
			speed = float64(sumBytes) / math.Max(0.05, time.Since(started).Seconds())
		}
		onProgress(ExportProgress{
			Current:     curDone,
			Total:       len(kept),
			Label:       label,
			Phase:       phase,
			Pct:         2 + frac*(96-2),
			OutSec:      sumOutSec,
			TotalSec:    totalExpectedDur,
			BytesDone:   sumBytes,
			SpeedBytesS: speed,
		})
	}

	if onProgress != nil {
		emitMu.Lock()
		lastEmitNano.Store(time.Now().UnixNano())
		onProgress(ExportProgress{
			Current:  0,
			Total:    len(kept),
			Label:    filepath.Base(targetPaths[0]),
			Phase:    fmt.Sprintf("Writing %d segments...", len(kept)),
			Pct:      2,
			TotalSec: totalExpectedDur,
		})
		emitMu.Unlock()
	}

	for i, seg := range kept {
		wg.Add(1)
		go func(idx int, seg Segment) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-splitCtx.Done():
				return
			}
			dstPath := targetPaths[idx]
			tmpPath := tmpPaths[idx]
			segDur := math.Max(0, seg.End-seg.Start)
			baseName := filepath.Base(dstPath)
			var tick ffmpegTickFunc
			if onProgress != nil {
				tick = func(outSec float64, totalBytes int64, ended bool) {
					if ended {
						if segDur > 0 {
							outMicros[idx].Store(int64(segDur * 1e6))
						}
					} else if outSec > 0 {
						outMicros[idx].Store(int64(outSec * 1e6))
					}
					if totalBytes > 0 {
						bytesArr[idx].Store(totalBytes)
					}
					emitSplit(false, -1, baseName)
				}
			}
			if err := sliceSegmentLossless(splitCtx, tools.FFmpegPath, proj.Media, seg.Start, seg.End, tmpPath, true, tick); err != nil {
				errMu.Lock()
				if firstErr == nil {
					firstErr = err
					cancelSplit()
				}
				errMu.Unlock()
				return
			}
			if err := moveReplace(tmpPath, dstPath); err != nil {
				errMu.Lock()
				if firstErr == nil {
					firstErr = fmt.Errorf("failed to write %s: %w", baseName, err)
					cancelSplit()
				}
				errMu.Unlock()
				return
			}
			probe := ProbeOutputSegment(splitCtx, tools.FFprobePath, dstPath, proj.Media.FPS)
			res.Files[idx] = ExportOutputFile{
				Index:    idx + 1,
				Name:     baseName,
				Path:     dstPath,
				Bytes:    probe.Bytes,
				Dur:      probe.Dur,
				Frames:   probe.Frames,
				SegStart: seg.Start,
				SegEnd:   seg.End,
			}
			if onProgress != nil {
				if segDur > 0 {
					outMicros[idx].Store(int64(segDur * 1e6))
				}
				if probe.Bytes > 0 {
					bytesArr[idx].Store(probe.Bytes)
				}
				cur := int(doneCount.Add(1))
				emitSplit(true, cur, baseName)
			}
		}(i, seg)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	for _, f := range res.Files {
		res.TotalBytes += f.Bytes
	}
	if onProgress != nil {
		onProgress(ExportProgress{
			Current:   len(kept),
			Total:     len(kept),
			Label:     filepath.Base(targetPaths[len(targetPaths)-1]),
			Phase:     "Complete",
			Pct:       100,
			OutSec:    totalExpectedDur,
			TotalSec:  totalExpectedDur,
			BytesDone: res.TotalBytes,
		})
	}
	return res, nil
}

func joinSegmentsSinglePass(
	ctx context.Context,
	tools ToolStatus,
	media *MediaInfo,
	kept []Segment,
	listPath string,
	tmpFinal string,
	targetPath string,
	onProgress ProgressFunc,
) bool {
	if media == nil || len(kept) < 2 || media.StartTimeSec > 0.001 {
		return false
	}

	kfs := media.Keyframes
	escapedSrc := strings.ReplaceAll(media.FilePath, "'", `'\''`)
	var listBuf strings.Builder
	listBuf.WriteString("ffconcat version 1.0\r\n")

	expectedDur := 0.0
	for _, seg := range kept {
		expectedDur += math.Max(0, seg.End-seg.Start)
		listBuf.WriteString("file '")
		listBuf.WriteString(escapedSrc)
		listBuf.WriteString("'\r\n")

		actualStart := 0.0
		if seg.Start > 0.001 {
			nextKf := seg.End
			idx := sort.Search(len(kfs), func(i int) bool { return kfs[i] > seg.Start+0.0005 })
			if idx < len(kfs) && kfs[idx] < nextKf {
				nextKf = kfs[idx]
			}
			epsStart := math.Min(0.002, 0.2*math.Max(0.0, nextKf-seg.Start))
			actualStart = seg.Start
			listBuf.WriteString("inpoint ")
			listBuf.WriteString(formatFFmpegSec(seg.Start + epsStart))
			listBuf.WriteString("\r\n")
		}
		if seg.End < media.DurationSec-0.005 {
			prevKf := actualStart
			idx := sort.Search(len(kfs), func(i int) bool { return kfs[i] >= seg.End-0.0005 })
			if idx > 0 && kfs[idx-1] > prevKf {
				prevKf = kfs[idx-1]
			}
			epsEnd := math.Min(0.002, 0.2*math.Max(0.0, seg.End-prevKf))
			outAt := seg.End - epsEnd
			if outAt > actualStart+0.01 {
				listBuf.WriteString("outpoint ")
				listBuf.WriteString(formatFFmpegSec(outAt))
				listBuf.WriteString("\r\n")
			}
		}
	}

	if err := os.WriteFile(listPath, []byte(listBuf.String()), 0o644); err != nil {
		return false
	}

	baseName := filepath.Base(targetPath)
	phaseBase := fmt.Sprintf("Joining %d segments in single pass (-c copy)...", len(kept))
	isMP4 := isMP4Family(targetPath)
	maxCopyPct := 98.0
	if isMP4 {
		maxCopyPct = 88.0
	}
	started := time.Now()

	if onProgress != nil {
		onProgress(ExportProgress{
			Current:  1,
			Total:    1,
			Label:    baseName,
			Phase:    phaseBase,
			Pct:      2,
			TotalSec: expectedDur,
		})
	}

	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "concat", "-safe", "0",
		"-i", listPath,
		"-c", "copy",
		"-map", "0:v:0",
		"-map", "0:a?",
		"-avoid_negative_ts", "make_zero",
	}
	if isMP4 {
		args = append(args, "-movflags", "+faststart")
	}
	args = append(args, tmpFinal)

	var tick ffmpegTickFunc
	if onProgress != nil {
		tick = func(outSec float64, totalBytes int64, ended bool) {
			speed := 0.0
			if totalBytes > 0 {
				speed = float64(totalBytes) / math.Max(0.05, time.Since(started).Seconds())
			}
			if ended && isMP4 {
				onProgress(ExportProgress{
					Current:     1,
					Total:       1,
					Label:       baseName,
					Phase:       "Optimizing MP4 for fast playback (+faststart)...",
					Pct:         92,
					OutSec:      expectedDur,
					TotalSec:    expectedDur,
					BytesDone:   totalBytes,
					SpeedBytesS: speed,
					Finalizing:  true,
				})
				return
			}
			frac := 0.0
			if expectedDur > 0 {
				frac = clampFloat(outSec/expectedDur, 0, 1)
			}
			onProgress(ExportProgress{
				Current:     1,
				Total:       1,
				Label:       baseName,
				Phase:       phaseBase,
				Pct:         2 + frac*(maxCopyPct-2),
				OutSec:      outSec,
				TotalSec:    expectedDur,
				BytesDone:   totalBytes,
				SpeedBytesS: speed,
			})
		}
	}

	if _, err := runFFmpegWithProgress(ctx, tools.FFmpegPath, args, tick); err != nil {
		return false
	}
	st, err := os.Stat(tmpFinal)
	if err != nil || st.Size() == 0 {
		return false
	}
	probe := ProbeOutputSegment(ctx, tools.FFprobePath, tmpFinal, media.FPS)
	tol := math.Max(1.5, expectedDur*0.15)
	if probe.Dur <= 0 || math.Abs(probe.Dur-expectedDur) > tol {
		return false
	}
	return true
}

// ExportJoin exports all kept segments joined losslessly into one file at targetPath (`_edit`).
func ExportJoin(ctx context.Context, tools ToolStatus, proj *ProjectState, targetPath string, onProgress ProgressFunc) (*ExportResult, error) {
	if !tools.Ready {
		return nil, fmt.Errorf("%s", tools.Error)
	}
	if proj == nil || proj.Media == nil {
		return nil, fmt.Errorf("no video loaded")
	}
	kept := proj.KeptSegments()
	if len(kept) == 0 {
		return nil, fmt.Errorf("no kept segments selected for export")
	}

	dstDir := filepath.Dir(targetPath)
	dstExt := filepath.Ext(targetPath)
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return nil, err
	}

	tag := randomTag()
	var tempFiles []string
	defer func() {
		for _, tf := range tempFiles {
			_ = os.Remove(tf)
		}
	}()

	tmpFinal := filepath.Join(dstDir, fmt.Sprintf("__join_tmp_%s_final%s", tag, dstExt))
	tempFiles = append(tempFiles, tmpFinal)

	baseName := filepath.Base(targetPath)
	totalExpectedDur := sumSegDur(kept)
	isMP4 := isMP4Family(targetPath)
	maxCopyPct := 98.0
	if isMP4 {
		maxCopyPct = 88.0
	}

	if len(kept) == 1 {
		started := time.Now()
		if onProgress != nil {
			onProgress(ExportProgress{
				Current:  1,
				Total:    1,
				Label:    baseName,
				Phase:    "Copying kept segment (-c copy)...",
				Pct:      2,
				TotalSec: totalExpectedDur,
			})
		}
		var tick ffmpegTickFunc
		if onProgress != nil {
			tick = func(outSec float64, totalBytes int64, ended bool) {
				speed := 0.0
				if totalBytes > 0 {
					speed = float64(totalBytes) / math.Max(0.05, time.Since(started).Seconds())
				}
				if ended && isMP4 {
					onProgress(ExportProgress{
						Current:     1,
						Total:       1,
						Label:       baseName,
						Phase:       "Optimizing MP4 for fast playback (+faststart)...",
						Pct:         92,
						OutSec:      totalExpectedDur,
						TotalSec:    totalExpectedDur,
						BytesDone:   totalBytes,
						SpeedBytesS: speed,
						Finalizing:  true,
					})
					return
				}
				frac := 0.0
				if totalExpectedDur > 0 {
					frac = clampFloat(outSec/totalExpectedDur, 0, 1)
				}
				onProgress(ExportProgress{
					Current:     1,
					Total:       1,
					Label:       baseName,
					Phase:       "Copying kept segment (-c copy)...",
					Pct:         2 + frac*(maxCopyPct-2),
					OutSec:      outSec,
					TotalSec:    totalExpectedDur,
					BytesDone:   totalBytes,
					SpeedBytesS: speed,
				})
			}
		}
		if err := sliceSegmentLossless(ctx, tools.FFmpegPath, proj.Media, kept[0].Start, kept[0].End, tmpFinal, true, tick); err != nil {
			return nil, err
		}
	} else {
		listPath := filepath.Join(dstDir, fmt.Sprintf("__join_tmp_%s_list.txt", tag))
		tempFiles = append(tempFiles, listPath)

		if ok := joinSegmentsSinglePass(ctx, tools, proj.Media, kept, listPath, tmpFinal, targetPath, onProgress); !ok {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			_ = os.Remove(tmpFinal)

			totalSteps := len(kept) + 1
			partPaths := make([]string, len(kept))
			for i := range kept {
				pp := filepath.Join(dstDir, fmt.Sprintf("__join_tmp_%s_part%02d%s", tag, i+1, dstExt))
				tempFiles = append(tempFiles, pp)
				partPaths[i] = pp
			}

			sliceCtx, cancelSlices := context.WithCancel(ctx)
			maxPar := 3
			if len(kept) < maxPar {
				maxPar = len(kept)
			}
			sem := make(chan struct{}, maxPar)
			outMicros := make([]atomic.Int64, len(kept))
			bytesArr := make([]atomic.Int64, len(kept))
			partsStarted := time.Now()
			var emitMu sync.Mutex
			var lastEmitNano atomic.Int64
			var doneParts atomic.Int32
			var errMu sync.Mutex
			var firstErr error
			var wg sync.WaitGroup

			emitParts := func(force bool, curDone int) {
				if onProgress == nil {
					return
				}
				if !force {
					last := lastEmitNano.Load()
					if last != 0 && time.Now().UnixNano()-last < int64(100*time.Millisecond) {
						return
					}
				}
				emitMu.Lock()
				defer emitMu.Unlock()
				if !force {
					last := lastEmitNano.Load()
					if last != 0 && time.Now().UnixNano()-last < int64(100*time.Millisecond) {
						return
					}
				}
				lastEmitNano.Store(time.Now().UnixNano())
				var sumMicros int64
				var sumBytes int64
				for i := range kept {
					sumMicros += outMicros[i].Load()
					sumBytes += bytesArr[i].Load()
				}
				sumOutSec := float64(sumMicros) / 1e6
				frac := 0.0
				if totalExpectedDur > 0 {
					frac = clampFloat(sumOutSec/totalExpectedDur, 0, 1)
				}
				if curDone < 0 {
					curDone = int(doneParts.Load())
				}
				phase := fmt.Sprintf("Extracting kept parts (%d of %d done)...", curDone, len(kept))
				if force && curDone > 0 {
					phase = fmt.Sprintf("Extracted kept part %d of %d...", curDone, len(kept))
				}
				speed := 0.0
				if sumBytes > 0 {
					speed = float64(sumBytes) / math.Max(0.05, time.Since(partsStarted).Seconds())
				}
				onProgress(ExportProgress{
					Current:     curDone,
					Total:       totalSteps,
					Label:       baseName,
					Phase:       phase,
					Pct:         2 + frac*(48-2),
					OutSec:      sumOutSec,
					TotalSec:    totalExpectedDur,
					BytesDone:   sumBytes,
					SpeedBytesS: speed,
				})
			}

			emitParts(true, 0)

			for i, seg := range kept {
				wg.Add(1)
				go func(idx int, seg Segment) {
					defer wg.Done()
					select {
					case sem <- struct{}{}:
						defer func() { <-sem }()
					case <-sliceCtx.Done():
						return
					}
					segDur := math.Max(0, seg.End-seg.Start)
					var tick ffmpegTickFunc
					if onProgress != nil {
						tick = func(outSec float64, totalBytes int64, ended bool) {
							if ended {
								if segDur > 0 {
									outMicros[idx].Store(int64(segDur * 1e6))
								}
							} else if outSec > 0 {
								outMicros[idx].Store(int64(outSec * 1e6))
							}
							if totalBytes > 0 {
								bytesArr[idx].Store(totalBytes)
							}
							emitParts(false, -1)
						}
					}
					if err := sliceSegmentLossless(sliceCtx, tools.FFmpegPath, proj.Media, seg.Start, seg.End, partPaths[idx], false, tick); err != nil {
						errMu.Lock()
						if firstErr == nil {
							firstErr = err
							cancelSlices()
						}
						errMu.Unlock()
						return
					}
					if onProgress != nil {
						if segDur > 0 {
							outMicros[idx].Store(int64(segDur * 1e6))
						}
						if st, err := os.Stat(partPaths[idx]); err == nil && st.Size() > 0 {
							bytesArr[idx].Store(st.Size())
						}
						cur := int(doneParts.Add(1))
						emitParts(true, cur)
					}
				}(i, seg)
			}
			wg.Wait()
			cancelSlices()
			if firstErr != nil {
				return nil, firstErr
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}

			var listBuf strings.Builder
			listBuf.WriteString("ffconcat version 1.0\r\n")
			for _, pp := range partPaths {
				escaped := strings.ReplaceAll(pp, "'", `'\''`)
				listBuf.WriteString("file '")
				listBuf.WriteString(escaped)
				listBuf.WriteString("'\r\n")
			}
			if err := os.WriteFile(listPath, []byte(listBuf.String()), 0o644); err != nil {
				return nil, err
			}

			concatStarted := time.Now()
			if onProgress != nil {
				onProgress(ExportProgress{
					Current:  totalSteps,
					Total:    totalSteps,
					Label:    baseName,
					Phase:    "Joining segments losslessly (-c copy)...",
					Pct:      50,
					TotalSec: totalExpectedDur,
				})
			}

			concatArgs := []string{
				"-hide_banner", "-loglevel", "error", "-y",
				"-f", "concat", "-safe", "0",
				"-i", listPath,
				"-c", "copy",
				"-map", "0:v:0",
				"-map", "0:a?",
			}
			if isMP4 {
				concatArgs = append(concatArgs, "-movflags", "+faststart")
			}
			concatArgs = append(concatArgs, tmpFinal)

			var concatTick ffmpegTickFunc
			if onProgress != nil {
				concatTick = func(outSec float64, totalBytes int64, ended bool) {
					speed := 0.0
					if totalBytes > 0 {
						speed = float64(totalBytes) / math.Max(0.05, time.Since(concatStarted).Seconds())
					}
					if ended && isMP4 {
						onProgress(ExportProgress{
							Current:     totalSteps,
							Total:       totalSteps,
							Label:       baseName,
							Phase:       "Optimizing MP4 for fast playback (+faststart)...",
							Pct:         93,
							OutSec:      totalExpectedDur,
							TotalSec:    totalExpectedDur,
							BytesDone:   totalBytes,
							SpeedBytesS: speed,
							Finalizing:  true,
						})
						return
					}
					frac := 0.0
					if totalExpectedDur > 0 {
						frac = clampFloat(outSec/totalExpectedDur, 0, 1)
					}
					onProgress(ExportProgress{
						Current:     totalSteps,
						Total:       totalSteps,
						Label:       baseName,
						Phase:       "Joining segments losslessly (-c copy)...",
						Pct:         50 + frac*(maxCopyPct-50),
						OutSec:      outSec,
						TotalSec:    totalExpectedDur,
						BytesDone:   totalBytes,
						SpeedBytesS: speed,
					})
				}
			}

			stderrMsg, err := runFFmpegWithProgress(ctx, tools.FFmpegPath, concatArgs, concatTick)
			if err != nil {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				if stderrMsg == "" {
					stderrMsg = err.Error()
				}
				return nil, fmt.Errorf("ffmpeg concat join failed: %s", stderrMsg)
			}
		}
	}

	if err := moveReplace(tmpFinal, targetPath); err != nil {
		return nil, fmt.Errorf("failed to write %s: %w", baseName, err)
	}

	probe := ProbeOutputSegment(ctx, tools.FFprobePath, targetPath, proj.Media.FPS)
	if onProgress != nil {
		onProgress(ExportProgress{
			Current:   1,
			Total:     1,
			Label:     baseName,
			Phase:     "Complete",
			Pct:       100,
			OutSec:    probe.Dur,
			TotalSec:  totalExpectedDur,
			BytesDone: probe.Bytes,
		})
	}
	return &ExportResult{
		Mode:        "join",
		TotalBytes:  probe.Bytes,
		SourceDur:   proj.Media.DurationSec,
		SourceBytes: proj.Media.FileSize,
		Segments:    proj.Segments(),
		Files: []ExportOutputFile{
			{
				Index:  1,
				Name:   baseName,
				Path:   targetPath,
				Bytes:  probe.Bytes,
				Dur:    probe.Dur,
				Frames: probe.Frames,
			},
		},
	}, nil
}

// ExportBalancedParts splits a video into `parts` byte-balanced lossless files (`_1ofN` .. `_NofN`),
// matching splitvid.ps1's -2..-10 behavior.
func ExportBalancedParts(ctx context.Context, tools ToolStatus, media *MediaInfo, parts int, outDir string) (*ExportResult, []string, error) {
	if !tools.Ready {
		return nil, nil, fmt.Errorf("%s", tools.Error)
	}
	cutIndices, err := ComputeBalancedCutKeyframes(media.KFRecords, media.TotalBytes, parts)
	if err != nil {
		return nil, nil, err
	}

	cutTriggers := make([]string, 0, len(cutIndices))
	cutLabels := make([]string, 0, len(cutIndices))
	for _, idx := range cutIndices {
		kfSec := media.KFRecords[idx].RelSec
		prevSec := media.KFRecords[idx-1].RelSec
		gap := math.Max(0.004, kfSec-prevSec)
		margin := math.Min(0.15, gap*0.5)
		trigger := math.Max(0.001, math.Round((kfSec-margin)*1e6)/1e6)
		cutTriggers = append(cutTriggers, strconv.FormatFloat(trigger, 'f', -1, 64))
		cutLabels = append(cutLabels, fmt.Sprintf("%.2fs", kfSec))
	}

	srcDir, base, ext := SplitBaseExt(media.FilePath)
	if outDir == "" {
		outDir = srcDir
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, nil, err
	}

	tag := randomTag()
	tempPrefix := fmt.Sprintf("__split_tmp_%s_", tag)
	segPattern := filepath.Join(outDir, tempPrefix+"%d"+ext)
	defer func() {
		if matches, err := filepath.Glob(filepath.Join(outDir, tempPrefix+"*"+ext)); err == nil {
			for _, m := range matches {
				_ = os.Remove(m)
			}
		}
	}()

	cmd := exec.CommandContext(ctx, tools.FFmpegPath,
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", media.FilePath,
		"-c", "copy",
		"-map", "0:v:0",
		"-map", "0:a?",
		"-f", "segment",
		"-segment_times", strings.Join(cutTriggers, ","),
		"-segment_start_number", "1",
		"-reset_timestamps", "1",
		segPattern,
	)
	hideSubprocessWindow(cmd)
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderrBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, nil, fmt.Errorf("ffmpeg stream copy failed: %s", msg)
	}

	generated, err := filepath.Glob(filepath.Join(outDir, tempPrefix+"*"+ext))
	if err != nil || len(generated) == 0 {
		return nil, nil, fmt.Errorf("ffmpeg produced no output segments")
	}
	sort.Slice(generated, func(i, j int) bool {
		return extractTrailingNum(generated[i]) < extractTrailingNum(generated[j])
	})

	actualTotal := len(generated)
	res := &ExportResult{
		Mode:  "balanced",
		Files: make([]ExportOutputFile, 0, actualTotal),
	}
	for i, tmpPath := range generated {
		idx := i + 1
		finalName := fmt.Sprintf("%s_%dof%d%s", base, idx, actualTotal, ext)
		finalPath := filepath.Join(outDir, finalName)
		if err := moveReplace(tmpPath, finalPath); err != nil {
			return nil, nil, err
		}
		probe := ProbeOutputSegment(ctx, tools.FFprobePath, finalPath, media.FPS)
		res.TotalBytes += probe.Bytes
		res.Files = append(res.Files, ExportOutputFile{
			Index:  idx,
			Name:   finalName,
			Path:   finalPath,
			Bytes:  probe.Bytes,
			Dur:    probe.Dur,
			Frames: probe.Frames,
		})
	}
	return res, cutLabels, nil
}

func extractTrailingNum(p string) int {
	_, base, _ := SplitBaseExt(p)
	i := len(base)
	for i > 0 && base[i-1] >= '0' && base[i-1] <= '9' {
		i--
	}
	if i == len(base) {
		return 0
	}
	n, _ := strconv.Atoi(base[i:])
	return n
}

// ExportWindow performs splitvid.ps1-style lossless Trim or Crop to targetPath.
func ExportWindow(ctx context.Context, tools ToolStatus, media *MediaInfo, isCrop bool, startValSec, endValSec float64, targetPath string) (*ExportResult, float64, float64, error) {
	if !tools.Ready {
		return nil, 0, 0, fmt.Errorf("%s", tools.Error)
	}
	totalSec := media.DurationSec
	var targetEndSec float64
	if isCrop {
		if endValSec > totalSec {
			return nil, 0, 0, fmt.Errorf("requested crop -end timestamp (%.2fs) exceeds video duration (%.2fs)", endValSec, totalSec)
		}
		targetEndSec = endValSec
		if startValSec >= targetEndSec {
			return nil, 0, 0, fmt.Errorf("requested crop range [%.2fs .. %.2fs] has empty or negative duration", startValSec, targetEndSec)
		}
	} else {
		if startValSec+endValSec >= totalSec {
			return nil, 0, 0, fmt.Errorf("requested trim (%.2fs start + %.2fs end) removes entire %.2fs video", startValSec, endValSec, totalSec)
		}
		targetEndSec = totalSec - endValSec
	}

	actualStartSec := SnapStartKeyframe(media.Keyframes, startValSec, targetEndSec)
	if actualStartSec >= targetEndSec {
		return nil, 0, 0, fmt.Errorf("keyframed start (%.2fs) leaves no duration before target end (%.2fs)", actualStartSec, targetEndSec)
	}
	keepDur := targetEndSec - actualStartSec

	if targetPath == "" {
		tag := "trim"
		if isCrop {
			tag = "crop"
		}
		targetPath = SuggestedSuffixPath(media.FilePath, tag)
	}

	dstDir := filepath.Dir(targetPath)
	dstExt := filepath.Ext(targetPath)
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return nil, 0, 0, err
	}
	tmpPath := filepath.Join(dstDir, fmt.Sprintf("__win_tmp_%s%s", randomTag(), dstExt))
	defer func() { _ = os.Remove(tmpPath) }()

	args := []string{"-hide_banner", "-loglevel", "error", "-y"}
	if actualStartSec > 0 {
		args = append(args, "-noaccurate_seek", "-ss", strconv.FormatFloat(actualStartSec, 'f', 3, 64))
	}
	args = append(args, "-i", media.FilePath)
	if isCrop || endValSec > 0 {
		args = append(args, "-t", strconv.FormatFloat(keepDur, 'f', 3, 64))
	}
	args = append(args,
		"-c", "copy",
		"-map", "0:v:0",
		"-map", "0:a?",
		"-avoid_negative_ts", "make_zero",
	)
	if isMP4Family(targetPath) {
		args = append(args, "-movflags", "+faststart")
	}
	args = append(args, tmpPath)

	cmd := exec.CommandContext(ctx, tools.FFmpegPath, args...)
	hideSubprocessWindow(cmd)
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderrBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, 0, 0, fmt.Errorf("ffmpeg window copy failed: %s", msg)
	}

	if err := moveReplace(tmpPath, targetPath); err != nil {
		return nil, 0, 0, err
	}

	probe := ProbeOutputSegment(ctx, tools.FFprobePath, targetPath, media.FPS)
	modeName := "trim"
	if isCrop {
		modeName = "crop"
	}
	return &ExportResult{
		Mode:       modeName,
		TotalBytes: probe.Bytes,
		Files: []ExportOutputFile{
			{
				Index:  1,
				Name:   filepath.Base(targetPath),
				Path:   targetPath,
				Bytes:  probe.Bytes,
				Dur:    probe.Dur,
				Frames: probe.Frames,
			},
		},
	}, actualStartSec, targetEndSec, nil
}
