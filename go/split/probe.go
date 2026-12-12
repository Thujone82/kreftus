package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// KeyframeRecord captures a video keyframe timestamp alongside cumulative packet bytes.
type KeyframeRecord struct {
	RelSec   float64 `json:"relSec"`
	CumBytes int64   `json:"cumBytes"`
}

// MediaInfo holds probed container, stream, and keyframe metadata for a video file.
type MediaInfo struct {
	FilePath     string           `json:"filePath"`
	FileName     string           `json:"fileName"`
	FileSize     int64            `json:"fileSize"`
	DurationSec  float64          `json:"durationSec"`
	StartTimeSec float64          `json:"startTimeSec"`
	VideoCodec   string           `json:"videoCodec"`
	AudioCodec   string           `json:"audioCodec"`
	Width        int              `json:"width"`
	Height       int              `json:"height"`
	FPS          float64          `json:"fps"`
	HasAudio     bool             `json:"hasAudio"`
	TotalBytes   int64            `json:"totalBytes"`
	Keyframes    []float64        `json:"keyframes"`
	KFRecords    []KeyframeRecord `json:"-"`
}

// ToolStatus summarizes discovered ffmpeg/ffprobe binaries.
type ToolStatus struct {
	FFmpegPath     string `json:"ffmpegPath"`
	FFprobePath    string `json:"ffprobePath"`
	FFmpegVersion  string `json:"ffmpegVersion"`
	FFprobeVersion string `json:"ffprobeVersion"`
	Ready          bool   `json:"ready"`
	Error          string `json:"error"`
}

// FindMediaTools locates ffmpeg and ffprobe from custom overrides, PATH, or common Windows install locations.
func FindMediaTools(customFFmpeg, customFFprobe string) ToolStatus {
	ff := resolveToolBinary(customFFmpeg, "ffmpeg")
	fp := resolveToolBinary(customFFprobe, "ffprobe")

	status := ToolStatus{
		FFmpegPath:  ff,
		FFprobePath: fp,
		Ready:       ff != "" && fp != "",
	}
	if ff != "" {
		status.FFmpegVersion = readToolVersion(ff)
	}
	if fp != "" {
		status.FFprobeVersion = readToolVersion(fp)
	}
	if !status.Ready {
		var missing []string
		if ff == "" {
			missing = append(missing, "ffmpeg")
		}
		if fp == "" {
			missing = append(missing, "ffprobe")
		}
		hint := "install via your package manager, e.g.: sudo apt install ffmpeg"
		switch runtime.GOOS {
		case "windows":
			hint = "install on Windows via: winget install Gyan.FFmpeg"
		case "darwin":
			hint = "install on macOS via: brew install ffmpeg"
		}
		status.Error = fmt.Sprintf("missing %s on PATH (%s)", strings.Join(missing, " and "), hint)
	}
	return status
}

func resolveToolBinary(customPath, name string) string {
	exeName := name
	if runtime.GOOS == "windows" {
		exeName += ".exe"
	}
	if customPath != "" {
		if info, err := os.Stat(customPath); err == nil {
			if !info.IsDir() {
				return customPath
			}
			cand := filepath.Join(customPath, exeName)
			if ci, err := os.Stat(cand); err == nil && !ci.IsDir() {
				return cand
			}
		}
	}
	if exePath, err := os.Executable(); err == nil {
		sibling := filepath.Join(filepath.Dir(exePath), exeName)
		if info, err := os.Stat(sibling); err == nil && !info.IsDir() {
			return sibling
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	switch runtime.GOOS {
	case "windows":
		localApp := os.Getenv("LOCALAPPDATA")
		candidates := []string{
			filepath.Join(localApp, "Microsoft", "WinGet", "Links", exeName),
			filepath.Join(os.Getenv("USERPROFILE"), "scoop", "shims", exeName),
			filepath.Join(`C:\ProgramData\chocolatey\bin`, exeName),
			filepath.Join(`C:\ffmpeg\bin`, exeName),
			filepath.Join(os.Getenv("ProgramFiles"), "ffmpeg", "bin", exeName),
		}
		for _, c := range candidates {
			if c == exeName {
				continue
			}
			if info, err := os.Stat(c); err == nil && !info.IsDir() {
				return c
			}
		}
		// Walk WinGet Packages directory one level for freshly installed Gyan.FFmpeg before PATH refresh
		if localApp != "" {
			pkgPattern := filepath.Join(localApp, "Microsoft", "WinGet", "Packages", "*FFmpeg*", "*", "bin", exeName)
			if matches, err := filepath.Glob(pkgPattern); err == nil {
				for _, m := range matches {
					if info, err := os.Stat(m); err == nil && !info.IsDir() {
						return m
					}
				}
			}
		}
	case "darwin":
		candidates := []string{
			filepath.Join("/opt/homebrew/bin", exeName),
			filepath.Join("/usr/local/bin", exeName),
			filepath.Join("/opt/local/bin", exeName),
		}
		if homeDir, err := os.UserHomeDir(); err == nil && homeDir != "" {
			candidates = append(candidates, filepath.Join(homeDir, "bin", exeName))
		}
		for _, c := range candidates {
			if info, err := os.Stat(c); err == nil && !info.IsDir() {
				return c
			}
		}
	case "linux":
		candidates := []string{
			filepath.Join("/usr/local/bin", exeName),
			filepath.Join("/usr/bin", exeName),
			filepath.Join("/snap/bin", exeName),
			filepath.Join("/var/lib/flatpak/exports/bin", exeName),
		}
		if homeDir, err := os.UserHomeDir(); err == nil && homeDir != "" {
			candidates = append(candidates, filepath.Join(homeDir, ".local", "bin", exeName))
		}
		for _, c := range candidates {
			if info, err := os.Stat(c); err == nil && !info.IsDir() {
				return c
			}
		}
	}
	return ""
}

func readToolVersion(bin string) string {
	cmd := exec.Command(bin, "-version")
	hideSubprocessWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	line := strings.SplitN(string(out), "\n", 2)[0]
	fields := strings.Fields(line)
	for i := 0; i < len(fields)-1; i++ {
		if fields[i] == "version" {
			v := fields[i+1]
			if idx := strings.IndexByte(v, '-'); idx > 0 {
				v = v[:idx]
			}
			return v
		}
	}
	return ""
}

type ffprobeJSON struct {
	Format struct {
		StartTime string `json:"start_time"`
		Duration  string `json:"duration"`
		Size      string `json:"size"`
	} `json:"format"`
	Streams []struct {
		Index      int    `json:"index"`
		CodecType  string `json:"codec_type"`
		CodecName  string `json:"codec_name"`
		Width      int    `json:"width"`
		Height     int    `json:"height"`
		RFrameRate string `json:"r_frame_rate"`
		Duration   string `json:"duration"`
		StartTime  string `json:"start_time"`
	} `json:"streams"`
}

// LoadProgressFunc reports 0..100 completion, indexed keyframes so far, latest keyframe timestamp, and phase label during media probing.
type LoadProgressFunc func(pct float64, keyframesFound int, latestKFSec float64, phase string)

// ProbeMedia inspects stream metadata and scans packet keyframes via ffprobe.
func ProbeMedia(ctx context.Context, ffprobePath, filePath string) (*MediaInfo, error) {
	return probeMedia(ctx, ffprobePath, filePath, false, nil)
}

// ProbeMediaWithProgress is like ProbeMedia but reports streaming progress updates across all streams.
func ProbeMediaWithProgress(ctx context.Context, ffprobePath, filePath string, onProgress LoadProgressFunc) (*MediaInfo, error) {
	return probeMedia(ctx, ffprobePath, filePath, false, onProgress)
}

// ProbeMediaVideoOnlyWithProgress inspects stream headers and scans only the primary video stream's
// packets for keyframe indexing, skipping audio/subtitle packet parsing when CumBytes balance splits aren't needed.
func ProbeMediaVideoOnlyWithProgress(ctx context.Context, ffprobePath, filePath string, onProgress LoadProgressFunc) (*MediaInfo, error) {
	return probeMedia(ctx, ffprobePath, filePath, true, onProgress)
}

func probeMedia(ctx context.Context, ffprobePath, filePath string, videoOnly bool, onProgress LoadProgressFunc) (*MediaInfo, error) {
	if ffprobePath == "" {
		return nil, fmt.Errorf("ffprobe is required on PATH")
	}
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		absPath = filePath
	}
	stat, err := os.Stat(absPath)
	if err != nil {
		return nil, fmt.Errorf("cannot access %q: %w", filePath, err)
	}
	if stat.IsDir() {
		return nil, fmt.Errorf("%q is a directory, not a video file", filePath)
	}

	if onProgress != nil {
		onProgress(5, 0, 0, "Reading stream headers…")
	}

	if info, ok := tryProbeMP4(absPath, stat.Size(), videoOnly); ok {
		if onProgress != nil {
			lastKF := 0.0
			if len(info.Keyframes) > 0 {
				lastKF = info.Keyframes[len(info.Keyframes)-1]
			}
			onProgress(100, len(info.Keyframes), lastKF, "Ready")
		}
		return info, nil
	}

	return probeMediaFFprobe(ctx, ffprobePath, absPath, stat.Size(), videoOnly, onProgress)
}

func probeMediaFFprobe(ctx context.Context, ffprobePath, absPath string, fileSize int64, videoOnly bool, onProgress LoadProgressFunc) (*MediaInfo, error) {
	// Step 1: JSON metadata probe
	metaCmd := exec.CommandContext(ctx, ffprobePath,
		"-v", "error",
		"-show_entries", "format=start_time,duration,size",
		"-show_entries", "stream=index,codec_type,codec_name,width,height,r_frame_rate,duration,start_time",
		"-of", "json",
		absPath,
	)
	hideSubprocessWindow(metaCmd)
	var metaErr bytes.Buffer
	metaCmd.Stderr = &metaErr
	metaOut, err := metaCmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ffprobe metadata failed: %s", strings.TrimSpace(metaErr.String()))
	}

	var parsed ffprobeJSON
	if err := json.Unmarshal(metaOut, &parsed); err != nil {
		return nil, fmt.Errorf("invalid ffprobe JSON: %w", err)
	}

	info := &MediaInfo{
		FilePath: absPath,
		FileName: filepath.Base(absPath),
		FileSize: fileSize,
	}

	var hasVideo bool
	videoStreamIdx := -1
	var vDur float64
	var vStart float64
	hasVStart := false
	for _, st := range parsed.Streams {
		switch st.CodecType {
		case "video":
			if !hasVideo {
				hasVideo = true
				videoStreamIdx = st.Index
				info.VideoCodec = st.CodecName
				info.Width = st.Width
				info.Height = st.Height
				info.FPS = parseRateRatio(st.RFrameRate)
				if d, ok := parseProbeFloat(st.Duration); ok && d > 0 {
					vDur = d
				}
				if s, ok := parseProbeFloat(st.StartTime); ok {
					vStart = s
					hasVStart = true
				}
			}
		case "audio":
			if !info.HasAudio {
				info.HasAudio = true
				info.AudioCodec = st.CodecName
			}
		}
	}
	if !hasVideo {
		return nil, fmt.Errorf("no video stream found in %q", info.FileName)
	}

	info.DurationSec = vDur
	if info.DurationSec <= 0 {
		if d, ok := parseProbeFloat(parsed.Format.Duration); ok && d > 0 {
			info.DurationSec = d
		}
	}
	if st, ok := parseProbeFloat(parsed.Format.StartTime); ok {
		info.StartTimeSec = st
	} else if hasVStart {
		info.StartTimeSec = vStart
	}

	if onProgress != nil {
		onProgress(12, 0, 0, "Indexing keyframes…")
	}

	// Step 2: Fast zero-decode packet scan for keyframes (+ cumulative packet byte sizes when needed)
	records, cumBytes, err := scanPacketKeyframes(ctx, ffprobePath, absPath, videoStreamIdx, videoOnly, info.StartTimeSec, fileSize, info.DurationSec, info.FPS, onProgress)
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		// Fallback for containers that omit packet keyframe flags
		fallbackKFs, fbErr := scanFrameKeyframesFallback(ctx, ffprobePath, absPath, info.StartTimeSec)
		if fbErr == nil {
			for _, kf := range fallbackKFs {
				records = append(records, KeyframeRecord{RelSec: kf, CumBytes: 0})
			}
		}
	}

	// If format/stream metadata lacked duration, infer from packet scan
	if info.DurationSec <= 0 && len(records) > 0 {
		last := records[len(records)-1].RelSec
		if last > 0 {
			info.DurationSec = last + 0.1
		}
	}
	if info.DurationSec <= 0 {
		return nil, fmt.Errorf("invalid or zero video duration in %q", info.FileName)
	}

	// Normalize keyframe timestamps: sorted, deduplicated, anchored at 0.0 if needed
	sort.Slice(records, func(i, j int) bool {
		return records[i].RelSec < records[j].RelSec
	})
	dedup := make([]KeyframeRecord, 0, len(records)+1)
	for _, r := range records {
		if r.RelSec > info.DurationSec {
			continue
		}
		if len(dedup) == 0 || r.RelSec > dedup[len(dedup)-1].RelSec+0.0005 {
			dedup = append(dedup, r)
		}
	}
	if len(dedup) == 0 || dedup[0].RelSec > 0.05 {
		dedup = append([]KeyframeRecord{{RelSec: 0, CumBytes: 0}}, dedup...)
	}

	kfs := make([]float64, len(dedup))
	for i, r := range dedup {
		kfs[i] = r.RelSec
	}

	info.KFRecords = dedup
	info.Keyframes = kfs
	info.TotalBytes = cumBytes
	if info.TotalBytes <= 0 {
		info.TotalBytes = info.FileSize
	}
	if onProgress != nil {
		lastKF := 0.0
		if len(info.Keyframes) > 0 {
			lastKF = info.Keyframes[len(info.Keyframes)-1]
		}
		onProgress(100, len(info.Keyframes), lastKF, "Ready")
	}
	return info, nil
}

func scanPacketKeyframes(ctx context.Context, ffprobePath, absPath string, videoStreamIdx int, videoOnly bool, startTimeSec float64, fileSize int64, durationSec, fps float64, onProgress LoadProgressFunc) ([]KeyframeRecord, int64, error) {
	args := []string{
		"-v", "error",
	}
	entries := "packet=codec_type,stream_index,pts_time,dts_time,size,flags"
	if videoOnly {
		args = append(args, "-select_streams", "v:0")
		entries = "packet=pts_time,dts_time,flags"
	}
	args = append(args,
		"-show_entries", entries,
		"-of", "csv=p=0",
		absPath,
	)
	cmd := exec.CommandContext(ctx, ffprobePath, args...)
	hideSubprocessWindow(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, 0, err
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		return nil, 0, err
	}

	var (
		records  []KeyframeRecord
		cumBytes int64
		scanErr  error
	)
	if videoOnly {
		records, scanErr = extractVideoOnlyKeyframesFromCSV(stdout, startTimeSec, durationSec, fps, onProgress)
	} else {
		records, cumBytes, scanErr = extractKeyframeRecordsFromCSVMode(stdout, videoStreamIdx, false, startTimeSec, durationSec, fps, fileSize, onProgress)
	}
	waitErr := cmd.Wait()
	if scanErr != nil {
		return nil, 0, scanErr
	}
	if waitErr != nil {
		return nil, 0, fmt.Errorf("ffprobe packet scan failed: %s", strings.TrimSpace(stderrBuf.String()))
	}
	return records, cumBytes, nil
}

var videoCodecBytes = []byte("video")

func trimASCIIBytes(b []byte) []byte {
	start := 0
	for start < len(b) && b[start] <= ' ' {
		start++
	}
	end := len(b)
	for end > start && b[end-1] <= ' ' {
		end--
	}
	return b[start:end]
}

func parseASCIIInt64(raw []byte) (int64, bool) {
	b := trimASCIIBytes(raw)
	if len(b) == 0 {
		return 0, false
	}
	neg := false
	i := 0
	switch b[0] {
	case '-':
		neg = true
		i = 1
	case '+':
		i = 1
	}
	if i >= len(b) {
		return 0, false
	}
	var val int64
	for ; i < len(b); i++ {
		c := b[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		if val > (math.MaxInt64-9)/10 {
			v, err := strconv.ParseInt(string(b), 10, 64)
			return v, err == nil
		}
		val = val*10 + int64(c-'0')
	}
	if neg {
		val = -val
	}
	return val, true
}

var pow10Neg = [16]float64{
	1e0, 1e-1, 1e-2, 1e-3, 1e-4, 1e-5, 1e-6, 1e-7,
	1e-8, 1e-9, 1e-10, 1e-11, 1e-12, 1e-13, 1e-14, 1e-15,
}

func parseProbeFloatBytes(raw []byte) (float64, bool) {
	b := trimASCIIBytes(raw)
	if len(b) == 0 {
		return 0, false
	}
	if len(b) == 3 && (b[0] == 'N' || b[0] == 'n') && b[1] == '/' && (b[2] == 'A' || b[2] == 'a') {
		return 0, false
	}
	neg := false
	i := 0
	switch b[0] {
	case '-':
		neg = true
		i = 1
	case '+':
		i = 1
	}
	if i >= len(b) {
		return 0, false
	}
	var mant uint64
	fracDigits := 0
	digits := 0
	seenDot := false
	for ; i < len(b); i++ {
		c := b[i]
		if c >= '0' && c <= '9' {
			if digits >= 15 {
				v, err := strconv.ParseFloat(string(b), 64)
				if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
					return 0, false
				}
				return v, true
			}
			mant = mant*10 + uint64(c-'0')
			digits++
			if seenDot {
				fracDigits++
			}
			continue
		}
		if c == '.' && !seenDot {
			seenDot = true
			continue
		}
		if c == 'e' || c == 'E' {
			v, err := strconv.ParseFloat(string(b), 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return 0, false
			}
			return v, true
		}
		return 0, false
	}
	if digits == 0 || fracDigits >= len(pow10Neg) {
		return 0, false
	}
	v := float64(mant) * pow10Neg[fracDigits]
	if neg {
		v = -v
	}
	return v, true
}

func extractVideoOnlyKeyframesFromCSV(r io.Reader, startTimeSec, durationSec, fps float64, onProgress LoadProgressFunc) ([]KeyframeRecord, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	estCap := int(durationSec*0.5) + 16
	if estCap < 64 {
		estCap = 64
	} else if estCap > 16384 {
		estCap = 16384
	}
	records := make([]KeyframeRecord, 0, estCap)
	lastKFSec := 0.0
	tsOffset := -startTimeSec
	hasPrev := false
	prevRawTS := 0.0
	maxRelSec := 0.0
	frameStep := 1.0 / 30.0
	if fps > 0 {
		frameStep = 1.0 / fps
	}

	var pendingWrap bool
	var pendingWrapRawTS float64
	var pendingWrapIsKF bool

	lastEmit := time.Now()
	var pktLines uint32

	for scanner.Scan() {
		line := trimASCIIBytes(scanner.Bytes())
		if len(line) == 0 {
			continue
		}

		// Slimmed video-only columns: col0=pts_time, col1=dts_time, col2=flags
		c0 := bytes.IndexByte(line, ',')
		if c0 < 0 {
			continue
		}
		col0 := line[:c0]
		rem := line[c0+1:]
		c1 := bytes.IndexByte(rem, ',')
		if c1 < 0 {
			continue
		}
		col1 := rem[:c1]
		col2 := trimASCIIBytes(rem[c1+1:])
		isKF := len(col2) > 0 && col2[0] == 'K'

		ts, ok := parseProbeFloatBytes(col0)
		if !ok {
			ts, ok = parseProbeFloatBytes(col1)
		}
		if ok {
			candRel := ts + tsOffset
			if !pendingWrap && durationSec > 0 && candRel > durationSec*1.05+15.0 {
				continue
			}
			if hasPrev && (prevRawTS-ts) > 30.0 {
				if !pendingWrap {
					pendingWrap = true
					pendingWrapRawTS = ts
					pendingWrapIsKF = isKF
					continue
				}
				if math.Abs(ts-pendingWrapRawTS) < 30.0 {
					tsOffset = (maxRelSec + frameStep) - pendingWrapRawTS
					if pendingWrapIsKF {
						records = append(records, KeyframeRecord{RelSec: maxRelSec + frameStep})
						lastKFSec = maxRelSec + frameStep
					}
					pendingWrap = false
					candRel = ts + tsOffset
				} else {
					pendingWrapRawTS = ts
					pendingWrapIsKF = isKF
					continue
				}
			} else if pendingWrap {
				if math.Abs(ts-pendingWrapRawTS) < 30.0 && math.Abs(ts-prevRawTS) >= 30.0 {
					tsOffset = (maxRelSec + frameStep) - pendingWrapRawTS
					if pendingWrapIsKF {
						records = append(records, KeyframeRecord{RelSec: maxRelSec + frameStep})
						lastKFSec = maxRelSec + frameStep
					}
					candRel = ts + tsOffset
				}
				pendingWrap = false
			}

			if durationSec <= 0 || candRel <= durationSec*1.05+15.0 {
				relSec := math.Max(0.0, candRel)
				hasPrev = true
				prevRawTS = ts
				if relSec > maxRelSec {
					maxRelSec = relSec
				}
				if isKF {
					records = append(records, KeyframeRecord{RelSec: relSec})
					lastKFSec = relSec
				}
			}
		}

		if onProgress != nil {
			pktLines++
			if (pktLines&255) == 0 && time.Since(lastEmit) >= 60*time.Millisecond {
				ratio := 0.0
				if durationSec > 0 && maxRelSec > 0 {
					ratio = maxRelSec / durationSec
					if ratio > 1 {
						ratio = 1
					}
				}
				pct := 12.0 + ratio*86.0
				onProgress(pct, len(records), lastKFSec, fmt.Sprintf("Indexing keyframes… %d found", len(records)))
				lastEmit = time.Now()
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return records, nil
}

func extractKeyframeRecordsFromCSV(r io.Reader, videoStreamIdx int, startTimeSec, durationSec, fps float64, fileSize int64, onProgress LoadProgressFunc) ([]KeyframeRecord, int64, error) {
	return extractKeyframeRecordsFromCSVMode(r, videoStreamIdx, false, startTimeSec, durationSec, fps, fileSize, onProgress)
}

func extractKeyframeRecordsFromCSVMode(r io.Reader, videoStreamIdx int, videoOnly bool, startTimeSec, durationSec, fps float64, fileSize int64, onProgress LoadProgressFunc) ([]KeyframeRecord, int64, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	estCap := int(durationSec*0.5) + 16
	if estCap < 64 {
		estCap = 64
	} else if estCap > 16384 {
		estCap = 16384
	}
	records := make([]KeyframeRecord, 0, estCap)
	var cumBytes int64
	lastKFSec := 0.0
	tsOffset := -startTimeSec
	hasPrev := false
	prevRawTS := 0.0
	maxRelSec := 0.0
	frameStep := 1.0 / 30.0
	if fps > 0 {
		frameStep = 1.0 / fps
	}

	var pendingWrap bool
	var pendingWrapRawTS float64
	var pendingWrapIsKF bool
	var pendingWrapBytes int64

	lastEmit := time.Now()
	var pktLines uint32

	for scanner.Scan() {
		line := trimASCIIBytes(scanner.Bytes())
		if len(line) == 0 {
			continue
		}

		// Columns in FFmpeg AVPacket CSV field order (zero-alloc byte slice split):
		// col0=codec_type, col1=stream_index, col2=pts_time, col3=dts_time, col4=size, col5=flags
		c0 := bytes.IndexByte(line, ',')
		if c0 < 0 {
			continue
		}
		col0 := line[:c0]
		rem := line[c0+1:]

		c1 := bytes.IndexByte(rem, ',')
		if c1 < 0 {
			continue
		}
		col1 := rem[:c1]
		rem = rem[c1+1:]

		c2 := bytes.IndexByte(rem, ',')
		if c2 < 0 {
			continue
		}
		col2 := rem[:c2]
		rem = rem[c2+1:]

		c3 := bytes.IndexByte(rem, ',')
		if c3 < 0 {
			continue
		}
		col3 := rem[:c3]
		rem = rem[c3+1:]

		c4 := bytes.IndexByte(rem, ',')
		if c4 < 0 {
			continue
		}
		col4 := rem[:c4]
		col5 := rem[c4+1:]

		pktSize, ok := parseASCIIInt64(col4)
		if !ok {
			continue
		}
		cumBytes += pktSize

		if bytes.Equal(col0, videoCodecBytes) {
			if videoStreamIdx >= 0 {
				if idx, ok := parseASCIIInt64(col1); ok && int(idx) != videoStreamIdx {
					continue
				}
			}
			fCol := trimASCIIBytes(col5)
			isKF := len(fCol) > 0 && fCol[0] == 'K'
			ts, ok := parseProbeFloatBytes(col2)
			if !ok {
				ts, ok = parseProbeFloatBytes(col3)
			}
			if ok {
				candRel := ts + tsOffset
				if !pendingWrap && durationSec > 0 && candRel > durationSec*1.05+15.0 {
					// Ignore isolated corrupt forward PTS spikes so maxRelSec stays accurate.
					continue
				}
				if hasPrev && (prevRawTS-ts) > 30.0 {
					if !pendingWrap {
						pendingWrap = true
						pendingWrapRawTS = ts
						pendingWrapIsKF = isKF
						pendingWrapBytes = cumBytes - pktSize
						continue
					}
					if math.Abs(ts-pendingWrapRawTS) < 30.0 {
						tsOffset = (maxRelSec + frameStep) - pendingWrapRawTS
						if pendingWrapIsKF {
							records = append(records, KeyframeRecord{
								RelSec:   maxRelSec + frameStep,
								CumBytes: pendingWrapBytes,
							})
							lastKFSec = maxRelSec + frameStep
						}
						pendingWrap = false
						candRel = ts + tsOffset
					} else {
						pendingWrapRawTS = ts
						pendingWrapIsKF = isKF
						pendingWrapBytes = cumBytes - pktSize
						continue
					}
				} else if pendingWrap {
					if math.Abs(ts-pendingWrapRawTS) < 30.0 && math.Abs(ts-prevRawTS) >= 30.0 {
						tsOffset = (maxRelSec + frameStep) - pendingWrapRawTS
						if pendingWrapIsKF {
							records = append(records, KeyframeRecord{
								RelSec:   maxRelSec + frameStep,
								CumBytes: pendingWrapBytes,
							})
							lastKFSec = maxRelSec + frameStep
						}
						candRel = ts + tsOffset
					}
					pendingWrap = false
				}

				if durationSec > 0 && candRel > durationSec*1.05+15.0 {
					continue
				}
				relSec := math.Max(0.0, candRel)
				hasPrev = true
				prevRawTS = ts
				if relSec > maxRelSec {
					maxRelSec = relSec
				}
				if isKF {
					records = append(records, KeyframeRecord{
						RelSec:   relSec,
						CumBytes: cumBytes,
					})
					lastKFSec = relSec
				}
			}
		}

		if onProgress != nil {
			pktLines++
			if (pktLines&255) == 0 && time.Since(lastEmit) >= 60*time.Millisecond {
				ratio := 0.0
				if videoOnly && durationSec > 0 && maxRelSec > 0 {
					ratio = maxRelSec / durationSec
				} else if fileSize > 0 {
					ratio = float64(cumBytes) / float64(fileSize)
				} else if durationSec > 0 && maxRelSec > 0 {
					ratio = maxRelSec / durationSec
				}
				if ratio < 0 {
					ratio = 0
				} else if ratio > 1 {
					ratio = 1
				}
				pct := 12.0 + ratio*86.0
				onProgress(pct, len(records), lastKFSec, fmt.Sprintf("Indexing keyframes… %d found", len(records)))
				lastEmit = time.Now()
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, 0, err
	}
	return records, cumBytes, nil
}

func scanFrameKeyframesFallback(ctx context.Context, ffprobePath, absPath string, startTimeSec float64) ([]float64, error) {
	cmd := exec.CommandContext(ctx, ffprobePath,
		"-v", "error",
		"-select_streams", "v:0",
		"-skip_frame", "nokey",
		"-show_entries", "frame=pts_time",
		"-of", "csv=p=0",
		absPath,
	)
	hideSubprocessWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var res []float64
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		s := strings.TrimRight(strings.TrimSpace(scanner.Text()), ",")
		if pts, ok := parseProbeFloat(s); ok {
			res = append(res, math.Max(0.0, pts-startTimeSec))
		}
	}
	return res, nil
}

// SegmentProbeInfo holds output file verification metrics (bytes, duration, video frame count).
type SegmentProbeInfo struct {
	Bytes  int64   `json:"bytes"`
	Dur    float64 `json:"dur"`
	Frames int     `json:"frames"`
}

// ProbeOutputSegment inspects a newly written output file for duration, bytes, and frame count.
// Uses a fast container/stream header probe first and only falls back to -count_packets if header duration is missing.
func ProbeOutputSegment(ctx context.Context, ffprobePath, filePath string, fpsHint float64) SegmentProbeInfo {
	var info SegmentProbeInfo
	if st, err := os.Stat(filePath); err == nil {
		info.Bytes = st.Size()
	}
	if ffprobePath == "" {
		return info
	}

	// Fast path: header-only JSON probe (avoids full packet re-read on multi-GB outputs)
	fastCmd := exec.CommandContext(ctx, ffprobePath,
		"-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "stream=duration,nb_frames:format=duration",
		"-of", "json",
		filePath,
	)
	hideSubprocessWindow(fastCmd)
	if out, err := fastCmd.Output(); err == nil {
		var parsed struct {
			Format struct {
				Duration string `json:"duration"`
			} `json:"format"`
			Streams []struct {
				Duration string `json:"duration"`
				NbFrames string `json:"nb_frames"`
			} `json:"streams"`
		}
		if json.Unmarshal(out, &parsed) == nil {
			if len(parsed.Streams) > 0 {
				if d, ok := parseProbeFloat(parsed.Streams[0].Duration); ok && d > 0 {
					info.Dur = d
				}
				if n, err := strconv.Atoi(strings.TrimSpace(parsed.Streams[0].NbFrames)); err == nil && n > 0 {
					info.Frames = n
				}
			}
			if info.Dur <= 0 {
				if d, ok := parseProbeFloat(parsed.Format.Duration); ok && d > 0 {
					info.Dur = d
				}
			}
			if info.Frames == 0 && info.Dur > 0 && fpsHint > 0 {
				info.Frames = int(math.Round(info.Dur * fpsHint))
			}
		}
	}

	if info.Dur > 0 {
		return info
	}

	// Fallback path: full packet count for headerless/raw streams
	cmd := exec.CommandContext(ctx, ffprobePath,
		"-v", "error",
		"-select_streams", "v:0",
		"-count_packets",
		"-show_entries", "stream=duration,nb_read_packets",
		"-of", "csv=p=0",
		filePath,
	)
	hideSubprocessWindow(cmd)
	if out, err := cmd.Output(); err == nil {
		line := strings.TrimSpace(string(out))
		cols := strings.Split(line, ",")
		if len(cols) >= 2 {
			if d, ok := parseProbeFloat(cols[0]); ok {
				info.Dur = d
			}
			if n, err := strconv.Atoi(strings.TrimSpace(cols[1])); err == nil {
				info.Frames = n
			}
		}
	}

	if fpsHint > 0 && info.Frames > 0 {
		frameDur := float64(info.Frames) / fpsHint
		if info.Dur <= 0 || info.Dur > frameDur*2.5 {
			info.Dur = frameDur
		}
	}
	if info.Dur <= 0 {
		cmd2 := exec.CommandContext(ctx, ffprobePath,
			"-v", "error",
			"-show_entries", "format=duration",
			"-of", "csv=p=0",
			filePath,
		)
		hideSubprocessWindow(cmd2)
		if out, err := cmd2.Output(); err == nil {
			if d, ok := parseProbeFloat(string(out)); ok {
				info.Dur = d
			}
		}
	}
	return info
}

func parseProbeFloat(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "N/A") {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func parseRateRatio(r string) float64 {
	parts := strings.Split(strings.TrimSpace(r), "/")
	if len(parts) != 2 {
		return 0
	}
	num, err1 := strconv.ParseFloat(parts[0], 64)
	den, err2 := strconv.ParseFloat(parts[1], 64)
	if err1 != nil || err2 != nil || den <= 0 {
		return 0
	}
	return num / den
}

// ExtractProbeBackdropDataURI decodes a compact keyframe JPEG thumbnail as a base64 data URI
// for displaying a blurred live backdrop during initial indexing without slowing down ffprobe.
func ExtractProbeBackdropDataURI(ctx context.Context, ffmpegPath, filePath string, kfSec float64) (string, error) {
	if ffmpegPath == "" || filePath == "" {
		return "", fmt.Errorf("ffmpeg or filePath unavailable")
	}

	extract := func(fastKF bool) ([]byte, error) {
		args := []string{
			"-hide_banner", "-loglevel", "error",
			"-threads", "2",
			"-err_detect", "ignore_err",
		}
		if fastKF {
			args = append(args, "-noaccurate_seek")
			if kfSec > 0.001 {
				args = append(args, "-ss", strconv.FormatFloat(kfSec+0.005, 'f', 6, 64))
			}
			args = append(args, "-skip_frame", "nokey")
		} else if kfSec > 0.001 {
			args = append(args, "-ss", strconv.FormatFloat(kfSec, 'f', 6, 64))
		}
		args = append(args,
			"-i", filePath,
			"-an",
			"-frames:v", "1",
			"-vf", "scale='min(360,iw)':-2:flags=fast_bilinear",
			"-f", "image2",
			"-c:v", "mjpeg",
			"-q:v", "7",
			"pipe:1",
		)

		cmd := exec.CommandContext(ctx, ffmpegPath, args...)
		hideSubprocessWindow(cmd)
		var stdout bytes.Buffer
		cmd.Stdout = &stdout
		err := cmd.Run()
		data := stdout.Bytes()
		if len(data) < 2 || data[0] != 0xFF || data[1] != 0xD8 {
			if err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("empty or invalid backdrop jpeg frame")
		}
		return data, nil
	}

	data, err := extract(true)
	if err != nil && ctx.Err() == nil {
		data, err = extract(false)
	}
	if err != nil {
		return "", err
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data), nil
}
