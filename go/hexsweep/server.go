package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"sync"
	"time"
)

//go:embed web/* hexsweep.png
var embeddedAssets embed.FS

// AppController coordinates game state, settings persistence, and host window updates.
type AppController struct {
	mu    sync.Mutex
	store *Store
	game  *Game
	host  PlatformHost
}

func NewAppController(store *Store, host PlatformHost) *AppController {
	cfg := store.GetSettings()
	g := NewGameEngine(cfg.Difficulty, cfg.CustomCols, cfg.CustomRows, cfg.CustomMines)
	return &AppController{
		store: store,
		game:  g,
		host:  host,
	}
}

func (c *AppController) SetHost(host PlatformHost) {
	c.mu.Lock()
	c.host = host
	c.mu.Unlock()
}

func (c *AppController) syncWindowTitle(diff string) {
	if c.host != nil {
		c.host.SetWindowTitle("Hexsweep - " + DifficultyLabel(diff))
	}
}

func (c *AppController) buildSnapshot(includeWaves bool) GameSnapshot {
	snap := c.game.Snapshot(includeWaves)
	snap.Settings = c.store.GetSettings()
	snap.Stats = c.store.GetStats()
	if c.host != nil {
		snap.SystemDark = c.host.IsSystemDark()
	}
	return snap
}

func (c *AppController) NewGame(diff string, cols, rows, mines int) GameSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	cfg := c.store.GetSettings()
	if diff == "" {
		diff = cfg.Difficulty
	}
	patch := SettingsPatch{Difficulty: &diff}
	if diff == DiffCustom {
		if cols <= 0 {
			cols = cfg.CustomCols
		}
		if rows <= 0 {
			rows = cfg.CustomRows
		}
		if mines <= 0 {
			mines = cfg.CustomMines
		}
		cols, rows, mines = ClampCustom(cols, rows, mines)
		patch.CustomCols = &cols
		patch.CustomRows = &rows
		patch.CustomMines = &mines
	}
	c.store.UpdateSettings(patch)
	c.game.NewGame(diff, cols, rows, mines, 0)
	c.syncWindowTitle(diff)

	snap := c.buildSnapshot(false)
	snap.SoundEvent = "ui"
	return snap
}

func (c *AppController) RestartSameBoard() GameSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.game.RestartSameBoard()
	snap := c.buildSnapshot(false)
	snap.SoundEvent = "ui"
	return snap
}

func (c *AppController) Reveal(col, row int) GameSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	prevStatus := c.game.Snapshot(false).Status
	_, sound, changed := c.game.Reveal(col, row)
	snap := c.buildSnapshot(true)
	if changed && prevStatus != StatusWon && prevStatus != StatusLost {
		if snap.Status == StatusWon || snap.Status == StatusLost {
			newBest := c.store.RecordResult(snap.Difficulty, snap.Status == StatusWon, snap.ElapsedMs, snap.Restarted)
			c.game.MarkNewBest(newBest)
			snap = c.buildSnapshot(true)
		}
	}
	if !changed {
		snap.SoundEvent = ""
	} else {
		snap.SoundEvent = sound
	}
	return snap
}

func (c *AppController) Flag(col, row int) GameSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	cfg := c.store.GetSettings()
	sound, changed := c.game.ToggleFlag(col, row, cfg.ShowQuestionMarks)
	snap := c.buildSnapshot(false)
	if !changed {
		snap.SoundEvent = ""
	} else {
		snap.SoundEvent = sound
	}
	return snap
}

func (c *AppController) Chord(col, row int) GameSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	prevStatus := c.game.Snapshot(false).Status
	_, sound, changed := c.game.Chord(col, row)
	snap := c.buildSnapshot(true)
	if changed && prevStatus != StatusWon && prevStatus != StatusLost {
		if snap.Status == StatusWon || snap.Status == StatusLost {
			newBest := c.store.RecordResult(snap.Difficulty, snap.Status == StatusWon, snap.ElapsedMs, snap.Restarted)
			c.game.MarkNewBest(newBest)
			snap = c.buildSnapshot(true)
		}
	}
	if !changed {
		snap.SoundEvent = ""
	} else {
		snap.SoundEvent = sound
	}
	return snap
}

func (c *AppController) SetPaused(paused bool) GameSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	changed := c.game.SetPaused(paused)
	snap := c.buildSnapshot(false)
	if changed {
		snap.SoundEvent = "ui"
	} else {
		snap.SoundEvent = ""
	}
	return snap
}

func (c *AppController) UpdateSettings(patch SettingsPatch) GameSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	prev := c.store.GetSettings()
	updated := c.store.UpdateSettings(patch)
	if patch.Theme != nil && updated.Theme != prev.Theme && c.host != nil {
		c.host.ApplyTheme(updated.Theme)
	}
	snap := c.buildSnapshot(false)
	snap.SoundEvent = ""
	return snap
}

func (c *AppController) ResetStats(diff string) GameSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.store.ResetStats(diff)
	snap := c.buildSnapshot(false)
	snap.SoundEvent = "ui"
	return snap
}

func (c *AppController) State() GameSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	snap := c.buildSnapshot(false)
	snap.SoundEvent = ""
	return snap
}

// LocalServer serves the embedded Web UI and authenticated JSON API over 127.0.0.1.
type LocalServer struct {
	ctrl     *AppController
	token    string
	listener net.Listener
	srv      *http.Server
	baseURL  string
}

func StartLocalServer(ctrl *AppController) (*LocalServer, error) {
	var tb [24]byte
	if _, err := rand.Read(tb[:]); err != nil {
		return nil, err
	}
	token := hex.EncodeToString(tb[:])

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}

	ls := &LocalServer{
		ctrl:     ctrl,
		token:    token,
		listener: ln,
		baseURL:  "http://" + ln.Addr().String(),
	}

	mux := http.NewServeMux()
	ls.registerRoutes(mux)

	ls.srv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	go func() {
		_ = ls.srv.Serve(ln)
	}()
	return ls, nil
}

func (s *LocalServer) Close() error {
	if s.srv != nil {
		return s.srv.Close()
	}
	return nil
}

func (s *LocalServer) Token() string {
	return s.token
}

func (s *LocalServer) IndexURL() string {
	return s.baseURL + "/?token=" + s.token
}

func (s *LocalServer) checkAuth(r *http.Request) bool {
	got := r.Header.Get("X-Hexsweep-Token")
	if got == "" {
		got = r.URL.Query().Get("token")
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) == 1
}

func (s *LocalServer) requireAuth(method string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !s.checkAuth(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func decodeJSONBody(r *http.Request, dst any) bool {
	if r.Body == nil {
		return true
	}
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return false
	}
	return true
}

func (s *LocalServer) registerRoutes(mux *http.ServeMux) {
	webFS, _ := fs.Sub(embeddedAssets, "web")
	fileServer := http.FileServer(http.FS(webFS))

	mux.HandleFunc("/icon.png", func(w http.ResponseWriter, r *http.Request) {
		data, err := embeddedAssets.ReadFile("hexsweep.png")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(data)
	})

	mux.HandleFunc("/api/state", s.requireAuth(http.MethodGet, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.ctrl.State())
	}))

	mux.HandleFunc("/api/new-game", s.requireAuth(http.MethodPost, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Difficulty string `json:"difficulty"`
			Cols       int    `json:"cols"`
			Rows       int    `json:"rows"`
			Mines      int    `json:"mines"`
		}
		if !decodeJSONBody(r, &req) {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, s.ctrl.NewGame(req.Difficulty, req.Cols, req.Rows, req.Mines))
	}))

	mux.HandleFunc("/api/restart", s.requireAuth(http.MethodPost, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.ctrl.RestartSameBoard())
	}))

	mux.HandleFunc("/api/reveal", s.requireAuth(http.MethodPost, func(w http.ResponseWriter, r *http.Request) {
		var req Coord
		if !decodeJSONBody(r, &req) {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, s.ctrl.Reveal(req.Col, req.Row))
	}))

	mux.HandleFunc("/api/flag", s.requireAuth(http.MethodPost, func(w http.ResponseWriter, r *http.Request) {
		var req Coord
		if !decodeJSONBody(r, &req) {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, s.ctrl.Flag(req.Col, req.Row))
	}))

	mux.HandleFunc("/api/chord", s.requireAuth(http.MethodPost, func(w http.ResponseWriter, r *http.Request) {
		var req Coord
		if !decodeJSONBody(r, &req) {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, s.ctrl.Chord(req.Col, req.Row))
	}))

	mux.HandleFunc("/api/pause", s.requireAuth(http.MethodPost, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Paused bool `json:"paused"`
		}
		if !decodeJSONBody(r, &req) {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, s.ctrl.SetPaused(req.Paused))
	}))

	mux.HandleFunc("/api/settings", s.requireAuth(http.MethodPost, func(w http.ResponseWriter, r *http.Request) {
		var patch SettingsPatch
		if !decodeJSONBody(r, &patch) {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusOK, s.ctrl.UpdateSettings(patch))
	}))

	mux.HandleFunc("/api/stats/reset", s.requireAuth(http.MethodPost, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Difficulty string `json:"difficulty"`
		}
		_ = decodeJSONBody(r, &req)
		writeJSON(w, http.StatusOK, s.ctrl.ResetStats(req.Difficulty))
	}))

	mux.HandleFunc("/api/quit", s.requireAuth(http.MethodPost, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		if s.ctrl.host != nil {
			s.ctrl.host.Quit()
		}
	}))

	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		fileServer.ServeHTTP(w, r)
	}))
}
