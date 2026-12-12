package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/index.html web/app.css web/app.js
var webAssets embed.FS

type scrubKey struct {
	videoPath string
	ms        int64
	exact     bool
}

type scrubCacheEntry struct {
	key  scrubKey
	jpeg []byte
}

type scrubInFlightCall struct {
	done chan struct{}
	data []byte
	err  error
}

const (
	maxScrubCacheEntries = 96
	maxScrubCacheBytes   = 8 * 1024 * 1024
)

type mediaServer struct {
	token    string
	baseURL  string
	listener net.Listener
	srv      *http.Server

	mu           sync.RWMutex
	videoPath    string
	videoCodec   string
	ffmpegPath   string
	rpcHandler   func([]byte) ([]byte, error)
	streamCtx    context.Context
	streamCancel context.CancelFunc

	scrubMu         sync.Mutex
	scrubCache      []scrubCacheEntry
	scrubCacheBytes int
	scrubInFlight   map[scrubKey]*scrubInFlightCall
	scrubExtractFn  func(ctx context.Context, ffmpegPath, videoPath string, tSec float64, exact bool) ([]byte, error)
}

func mergeCancelContexts(a, b context.Context) (context.Context, context.CancelFunc) {
	if b == nil {
		return context.WithCancel(a)
	}
	ctx, cancel := context.WithCancel(a)
	stop := context.AfterFunc(b, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}

type ctxReadSeeker struct {
	f   *os.File
	ctx context.Context
}

func (c ctxReadSeeker) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.f.Read(p)
}

func (c ctxReadSeeker) Seek(offset int64, whence int) (int64, error) {
	return c.f.Seek(offset, whence)
}

func startMediaServer(ffmpegPath string) (*mediaServer, error) {
	var tokBytes [16]byte
	if _, err := rand.Read(tokBytes[:]); err != nil {
		return nil, err
	}
	token := hex.EncodeToString(tokBytes[:])

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}

	streamCtx, streamCancel := context.WithCancel(context.Background())
	ms := &mediaServer{
		token:         token,
		baseURL:       fmt.Sprintf("http://%s/s/%s", ln.Addr().String(), token),
		listener:      ln,
		ffmpegPath:    ffmpegPath,
		streamCtx:     streamCtx,
		streamCancel:  streamCancel,
		scrubInFlight: make(map[scrubKey]*scrubInFlightCall),
	}

	mux := http.NewServeMux()
	prefix := "/s/" + token
	mux.HandleFunc(prefix+"/", ms.handleAsset)
	mux.HandleFunc(prefix+"/app.css", ms.handleAsset)
	mux.HandleFunc(prefix+"/app.js", ms.handleAsset)
	mux.HandleFunc(prefix+"/rpc", ms.handleRPC)
	mux.HandleFunc(prefix+"/video", ms.handleVideo)
	mux.HandleFunc(prefix+"/remux", ms.handleRemux)
	mux.HandleFunc(prefix+"/scrub", ms.handleScrub)

	ms.srv = &http.Server{Handler: mux}
	go func() {
		_ = ms.srv.Serve(ln)
	}()
	return ms, nil
}

func (ms *mediaServer) Close() {
	ms.mu.Lock()
	if ms.streamCancel != nil {
		ms.streamCancel()
		ms.streamCancel = nil
	}
	ms.mu.Unlock()
	if ms.srv != nil {
		_ = ms.srv.Close()
	}
}

func (ms *mediaServer) ClearActiveVideo() {
	ms.mu.Lock()
	if ms.streamCancel != nil {
		ms.streamCancel()
	}
	ms.streamCtx, ms.streamCancel = context.WithCancel(context.Background())
	ms.videoPath = ""
	ms.videoCodec = ""
	ms.mu.Unlock()

	ms.scrubMu.Lock()
	ms.scrubCache = nil
	ms.scrubCacheBytes = 0
	ms.scrubMu.Unlock()
}

func (ms *mediaServer) SetActiveVideo(path, videoCodec string) {
	ms.mu.Lock()
	if ms.streamCancel != nil {
		ms.streamCancel()
	}
	ms.streamCtx, ms.streamCancel = context.WithCancel(context.Background())
	ms.videoPath = path
	ms.videoCodec = strings.ToLower(strings.TrimSpace(videoCodec))
	ms.mu.Unlock()

	ms.scrubMu.Lock()
	ms.scrubCache = nil
	ms.scrubCacheBytes = 0
	ms.scrubMu.Unlock()
}

func (ms *mediaServer) SetFFmpegPath(p string) {
	ms.mu.Lock()
	ms.ffmpegPath = p
	ms.mu.Unlock()
}

func (ms *mediaServer) SetRPCHandler(fn func([]byte) ([]byte, error)) {
	ms.mu.Lock()
	ms.rpcHandler = fn
	ms.mu.Unlock()
}

func (ms *mediaServer) IndexURL() string {
	return ms.baseURL + "/"
}

func (ms *mediaServer) handleRPC(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ms.mu.RLock()
	fn := ms.rpcHandler
	ms.mu.RUnlock()
	if fn == nil {
		http.Error(w, "rpc handler not ready", http.StatusServiceUnavailable)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	respBytes, err := fn(body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(respBytes)
}

func (ms *mediaServer) handleAsset(w http.ResponseWriter, r *http.Request) {
	prefix := "/s/" + ms.token + "/"
	rel := strings.TrimPrefix(r.URL.Path, prefix)
	if rel == "" {
		rel = "index.html"
	}
	switch rel {
	case "index.html", "app.css", "app.js":
	default:
		http.NotFound(w, r)
		return
	}

	data, err := webAssets.ReadFile("web/" + rel)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	ct := "application/octet-stream"
	switch filepath.Ext(rel) {
	case ".html":
		ct = "text/html; charset=utf-8"
	case ".css":
		ct = "text/css; charset=utf-8"
	case ".js":
		ct = "application/javascript; charset=utf-8"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (ms *mediaServer) handleVideo(w http.ResponseWriter, r *http.Request) {
	ms.mu.RLock()
	p := ms.videoPath
	sCtx := ms.streamCtx
	ms.mu.RUnlock()
	if p == "" {
		http.NotFound(w, r)
		return
	}

	f, err := openSharedReadFile(p)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	ext := strings.ToLower(filepath.Ext(p))
	var ct string
	switch ext {
	case ".mp4", ".m4v":
		ct = "video/mp4"
	case ".webm":
		ct = "video/webm"
	case ".mov":
		ct = "video/quicktime"
	case ".mkv":
		ct = "video/x-matroska"
	case ".avi":
		ct = "video/x-msvideo"
	case ".ts", ".m2ts":
		ct = "video/mp2t"
	default:
		ct = mime.TypeByExtension(ext)
	}
	if ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", "no-store")
	reqCtx, cancel := mergeCancelContexts(r.Context(), sCtx)
	defer cancel()
	http.ServeContent(w, r.WithContext(reqCtx), st.Name(), st.ModTime(), ctxReadSeeker{f: f, ctx: reqCtx})
}

func (ms *mediaServer) putScrubCacheLocked(key scrubKey, data []byte) {
	for i := len(ms.scrubCache) - 1; i >= 0; i-- {
		if ms.scrubCache[i].key == key {
			ms.scrubCacheBytes -= len(ms.scrubCache[i].jpeg)
			ms.scrubCache = append(ms.scrubCache[:i], ms.scrubCache[i+1:]...)
			break
		}
	}
	ms.scrubCache = append(ms.scrubCache, scrubCacheEntry{
		key:  key,
		jpeg: data,
	})
	ms.scrubCacheBytes += len(data)
	for len(ms.scrubCache) > maxScrubCacheEntries || (ms.scrubCacheBytes > maxScrubCacheBytes && len(ms.scrubCache) > 1) {
		ms.scrubCacheBytes -= len(ms.scrubCache[0].jpeg)
		copy(ms.scrubCache, ms.scrubCache[1:])
		ms.scrubCache[len(ms.scrubCache)-1] = scrubCacheEntry{}
		ms.scrubCache = ms.scrubCache[:len(ms.scrubCache)-1]
	}
}

func extractScrubFrame(ctx context.Context, ffmpegPath, videoPath string, tSec float64, exactMode bool) ([]byte, error) {
	args := []string{
		"-hide_banner", "-loglevel", "error",
		"-threads", "2",
		"-err_detect", "ignore_err",
	}
	if !exactMode {
		args = append(args, "-noaccurate_seek")
		if tSec > 0.001 {
			args = append(args, "-ss", strconv.FormatFloat(tSec+0.005, 'f', 6, 64))
		}
		args = append(args, "-skip_frame", "nokey")
	} else if tSec > 0.001 {
		args = append(args, "-ss", strconv.FormatFloat(tSec, 'f', 6, 64))
	}
	args = append(args,
		"-i", videoPath,
		"-an",
		"-frames:v", "1",
		"-vf", "scale='min(960,iw)':-2:flags=fast_bilinear",
		"-f", "image2",
		"-c:v", "mjpeg",
		"-q:v", "5",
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
		return nil, fmt.Errorf("empty or invalid jpeg scrub frame")
	}
	return data, nil
}

func (ms *mediaServer) handleScrub(w http.ResponseWriter, r *http.Request) {
	ms.mu.RLock()
	p := ms.videoPath
	ffmpegPath := ms.ffmpegPath
	sCtx := ms.streamCtx
	customFn := ms.scrubExtractFn
	ms.mu.RUnlock()

	if p == "" || (ffmpegPath == "" && customFn == nil) {
		http.Error(w, "scrub unavailable", http.StatusServiceUnavailable)
		return
	}

	reqCtx, cancel := mergeCancelContexts(r.Context(), sCtx)
	defer cancel()

	tSec := 0.0
	if rawT := r.URL.Query().Get("t"); rawT != "" {
		if v, err := strconv.ParseFloat(rawT, 64); err == nil && v > 0 {
			tSec = v
		}
	}
	exact := r.URL.Query().Get("exact") == "1"
	key := scrubKey{
		videoPath: p,
		ms:        int64(math.Round(tSec * 1000)),
		exact:     exact,
	}

	ms.scrubMu.Lock()
	for i := len(ms.scrubCache) - 1; i >= 0; i-- {
		if ms.scrubCache[i].key == key {
			cached := ms.scrubCache[i].jpeg
			if i != len(ms.scrubCache)-1 {
				e := ms.scrubCache[i]
				copy(ms.scrubCache[i:], ms.scrubCache[i+1:])
				ms.scrubCache[len(ms.scrubCache)-1] = e
			}
			ms.scrubMu.Unlock()
			w.Header().Set("Content-Type", "image/jpeg")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(cached)
			return
		}
	}
	if ms.scrubInFlight == nil {
		ms.scrubInFlight = make(map[scrubKey]*scrubInFlightCall)
	}
	if existing, ok := ms.scrubInFlight[key]; ok {
		ms.scrubMu.Unlock()
		select {
		case <-existing.done:
		case <-reqCtx.Done():
			http.Error(w, reqCtx.Err().Error(), http.StatusRequestTimeout)
			return
		}
		if existing.err != nil {
			http.Error(w, existing.err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(existing.data)
		return
	}

	call := &scrubInFlightCall{done: make(chan struct{})}
	ms.scrubInFlight[key] = call
	ms.scrubMu.Unlock()

	// Derive extraction context from active stream context with bounded timeout so a cancelled caller
	// does not abort shared work for concurrent waiters on the same key.
	workCtx, workCancel := context.WithTimeout(sCtx, 15*time.Second)
	var data []byte
	var err error
	if customFn != nil {
		data, err = customFn(workCtx, ffmpegPath, p, tSec, exact)
	} else {
		data, err = extractScrubFrame(workCtx, ffmpegPath, p, tSec, exact)
		if err != nil && !exact && workCtx.Err() == nil {
			data, err = extractScrubFrame(workCtx, ffmpegPath, p, tSec, true)
		}
	}
	workCancel()

	call.data = data
	call.err = err

	ms.scrubMu.Lock()
	delete(ms.scrubInFlight, key)
	ms.mu.RLock()
	stillActive := ms.videoPath == p
	ms.mu.RUnlock()
	if err == nil && stillActive && len(data) > 0 {
		ms.putScrubCacheLocked(key, data)
	}
	close(call.done)
	ms.scrubMu.Unlock()

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (ms *mediaServer) handleRemux(w http.ResponseWriter, r *http.Request) {
	ms.mu.RLock()
	p := ms.videoPath
	vcodec := ms.videoCodec
	ffmpegPath := ms.ffmpegPath
	sCtx := ms.streamCtx
	ms.mu.RUnlock()

	if p == "" || ffmpegPath == "" {
		http.Error(w, "remux unavailable", http.StatusServiceUnavailable)
		return
	}

	reqCtx, cancel := mergeCancelContexts(r.Context(), sCtx)
	defer cancel()

	startSec := 0.0
	if rawStart := r.URL.Query().Get("start"); rawStart != "" {
		if v, err := strconv.ParseFloat(rawStart, 64); err == nil && v > 0 {
			startSec = v
		}
	}
	forceTranscode := r.URL.Query().Get("transcode") == "1"
	kfAligned := r.URL.Query().Get("kf") == "1"
	canCopyVideo := !forceTranscode && (vcodec == "h264" || vcodec == "vp9" || vcodec == "av1")

	args := []string{"-hide_banner", "-loglevel", "error"}
	if canCopyVideo && kfAligned && startSec > 0.001 {
		args = append(args, "-noaccurate_seek", "-ss", strconv.FormatFloat(startSec+0.005, 'f', 6, 64))
	} else if startSec > 0.01 {
		args = append(args, "-ss", strconv.FormatFloat(startSec, 'f', 3, 64))
	}
	args = append(args, "-i", p, "-map", "0:v:0", "-map", "0:a?")

	if canCopyVideo {
		args = append(args, "-c:v", "copy")
	} else {
		args = append(args, "-c:v", "libx264", "-preset", "ultrafast", "-crf", "23", "-pix_fmt", "yuv420p")
	}
	if startSec > 0.001 {
		args = append(args, "-avoid_negative_ts", "make_zero")
	}
	args = append(args,
		"-c:a", "aac", "-ac", "2", "-b:a", "160k",
		"-movflags", "frag_keyframe+empty_moov+default_base_moof",
		"-f", "mp4",
		"pipe:1",
	)

	cmd := exec.CommandContext(reqCtx, ffmpegPath, args...)
	hideSubprocessWindow(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := cmd.Start(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.Copy(w, stdout)
}
