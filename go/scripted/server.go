package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"time"
)

//go:embed web/manager/* web/widget/*
var embeddedWeb embed.FS

// LocalServer serves the Manager UI, Widget Host pages, and authenticated runtime APIs over 127.0.0.1.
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

func (s *LocalServer) Token() string { return s.token }

func (s *LocalServer) ManagerURL() string {
	return s.baseURL + "/manager/?token=" + s.token
}

func (s *LocalServer) WidgetURL(id string) string {
	return s.baseURL + "/widget/?id=" + id + "&token=" + s.token
}

func (s *LocalServer) PreviewURL(scriptName, sizeFormat, param string) string {
	return fmt.Sprintf("%s/widget/?preview=1&script=%s&size=%s&param=%s&token=%s",
		s.baseURL,
		strings.ReplaceAll(scriptName, "&", "%26"),
		sizeFormat,
		strings.ReplaceAll(param, "&", "%26"),
		s.token,
	)
}

func (s *LocalServer) checkAuth(r *http.Request) bool {
	got := r.Header.Get("X-Scripted-Token")
	if got == "" {
		got = r.URL.Query().Get("token")
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) == 1
}

func (s *LocalServer) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.checkAuth(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *LocalServer) registerRoutes(mux *http.ServeMux) {
	// Embedded static files for manager and widget host
	mgrFS, _ := fs.Sub(embeddedWeb, "web/manager")
	wgtFS, _ := fs.Sub(embeddedWeb, "web/widget")

	mux.Handle("/manager/", http.StripPrefix("/manager/", http.FileServer(http.FS(mgrFS))))
	mux.Handle("/widget/", http.StripPrefix("/widget/", http.FileServer(http.FS(wgtFS))))

	// SSE live stream
	mux.HandleFunc("/api/events", s.requireAuth(s.handleSSE))

	// Manager State & Settings
	mux.HandleFunc("/api/state", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.ctrl.Snapshot())
	}))

	mux.HandleFunc("/api/settings", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var cfg Settings
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		saved, err := s.ctrl.SaveSettings(cfg)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, saved)
	}))

	mux.HandleFunc("/api/open-data-dir", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if s.ctrl.host != nil {
			_ = s.ctrl.host.RevealInFileManager(s.ctrl.store.Dir())
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("/api/open-scripts-dir", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if s.ctrl.host != nil {
			_ = s.ctrl.host.RevealInFileManager(s.ctrl.store.ScriptsDir())
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("/api/check-update", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeJSON(w, http.StatusOK, checkForUpdates(""))
	}))

	mux.HandleFunc("/api/quit", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		if s.ctrl.host != nil {
			go s.ctrl.host.Quit()
		}
	}))

	// Widgets CRUD & Actions
	mux.HandleFunc("/api/widgets", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, s.ctrl.store.Widgets())
		case http.MethodPost:
			var cfg WidgetConfig
			if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			saved, err := s.ctrl.UpsertWidget(cfg)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, saved)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	mux.HandleFunc("/api/widgets/refresh-all", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		s.ctrl.RefreshAll()
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("/api/widgets/toggle-hide-all", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.ctrl.ToggleAllWidgetsHidden())
	}))

	mux.HandleFunc("/api/widgets/toggle-lock-all", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.ctrl.ToggleAllWidgetsLocked())
	}))

	mux.HandleFunc("/api/widget/", s.requireAuth(s.handleWidgetSubroute))

	// Script Library CRUD
	mux.HandleFunc("/api/scripts", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			list, err := s.ctrl.store.ListScripts()
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, list)
		case http.MethodPost:
			var body struct {
				Name    string `json:"name"`
				Content string `json:"content"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			saved, err := s.ctrl.SaveScriptAndNotify(body.Name, body.Content)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"name": saved})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	mux.HandleFunc("/api/scripts/import-dialog", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		imported, err := s.ctrl.ImportScriptsViaDialog()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"imported": imported})
	}))

	mux.HandleFunc("/api/script", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("name")
		switch r.Method {
		case http.MethodGet:
			src, err := s.ctrl.store.ReadScript(name)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"name": name, "content": src})
		case http.MethodDelete:
			if err := s.ctrl.store.DeleteScript(name); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			s.ctrl.broadcast(SSEEvent{Type: "state"})
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	// Logs
	mux.HandleFunc("/api/logs/clear", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		s.ctrl.ClearLogs()
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("/api/logs", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			WidgetID string `json:"widgetId"`
			Level    string `json:"level"`
			Message  string `json:"message"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		s.ctrl.AppendLog(body.WidgetID, "", body.Level, body.Message)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))

	// Scriptable Native Runtime Bridges
	mux.HandleFunc("/api/proxy", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req ProxyRequestPayload
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, ProxyResponsePayload{OK: false, Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, executeProxyRequest(req))
	}))

	mux.HandleFunc("/api/fs", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req FSRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, FSResponse{OK: false, Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, executeFSOp(s.ctrl.store.FSRootDir(), req))
	}))

	mux.HandleFunc("/api/keychain", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Op    string `json:"op"`
			Key   string `json:"key"`
			Value string `json:"value"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		switch req.Op {
		case "contains":
			writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "exists": s.ctrl.keychain.Contains(req.Key)})
		case "get":
			v, ok := s.ctrl.keychain.Get(req.Key)
			writeJSON(w, http.StatusOK, map[string]interface{}{"ok": ok, "value": v})
		case "set":
			if err := s.ctrl.keychain.Set(req.Key, req.Value); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
		case "remove":
			_ = s.ctrl.keychain.Remove(req.Key)
			writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
		default:
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": "unknown op"})
		}
	}))

	mux.HandleFunc("/api/sysinfo", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.ctrl.sysmon.Snapshot())
	}))

	mux.HandleFunc("/api/open-url", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			URL string `json:"url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if s.ctrl.host != nil && body.URL != "" {
			_ = s.ctrl.host.OpenURL(body.URL)
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("/api/test-command", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Command string `json:"command"`
			Args    string `json:"args"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if s.ctrl.host != nil && strings.TrimSpace(body.Command) != "" {
			if err := s.ctrl.host.RunCommand(body.Command, body.Args); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))
}

func (s *LocalServer) handleWidgetSubroute(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/widget/")
	parts := strings.Split(rest, "/")
	if len(parts) < 1 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id := parts[0]
	action := ""
	if len(parts) >= 2 {
		action = parts[1]
	}

	switch action {
	case "":
		if r.Method == http.MethodDelete {
			if err := s.ctrl.DeleteWidget(id); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
			return
		}
		if r.Method == http.MethodGet {
			cfg, ok := s.ctrl.store.GetWidget(id)
			if !ok {
				http.NotFound(w, r)
				return
			}
			writeJSON(w, http.StatusOK, cfg)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)

	case "payload":
		// Returns everything the widget host needs to execute & render the script.
		cfg, ok := s.ctrl.store.GetWidget(id)
		if !ok {
			http.NotFound(w, r)
			return
		}
		src, err := s.ctrl.store.ReadScript(cfg.ScriptName)
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"widget":     cfg,
				"spec":       LookupSizeFormat(cfg.SizeFormat),
				"settings":   s.ctrl.store.GetSettings(),
				"systemDark": s.ctrl.host == nil || s.ctrl.host.IsSystemDark(),
				"scriptErr":  fmt.Sprintf("Unable to read script %q: %v", cfg.ScriptName, err),
			})
			return
		}
		sw, sh, sc := 1920, 1080, 1.0
		if s.ctrl.host != nil {
			sw, sh, sc = s.ctrl.host.ScreenMetrics()
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"widget":       cfg,
			"spec":         LookupSizeFormat(cfg.SizeFormat),
			"settings":     s.ctrl.store.GetSettings(),
			"systemDark":   s.ctrl.host == nil || s.ctrl.host.IsSystemDark(),
			"isPad":        cfg.EffectiveIsPad(),
			"screenWidth":  sw,
			"screenHeight": sh,
			"screenScale":  sc,
			"scriptSource": src,
			"sysinfo":      s.ctrl.sysmon.Snapshot(),
		})

	case "result":
		var body struct {
			OK           bool   `json:"ok"`
			DurationMs   int64  `json:"durationMs"`
			Error        string `json:"error"`
			RefreshAfter string `json:"refreshAfter"`
			ScriptURL    string `json:"scriptUrl"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.ctrl.ReportWidgetResult(id, body.OK, body.DurationMs, body.Error, body.RefreshAfter, body.ScriptURL)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case "refresh":
		s.ctrl.TriggerRefresh(id)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case "focus":
		if s.ctrl.host != nil {
			s.ctrl.host.FocusWidget(id)
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case "center":
		saved, err := s.ctrl.CenterWidget(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, saved)

	case "duplicate":
		dup, err := s.ctrl.DuplicateWidget(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, dup)

	case "reset-size":
		saved, err := s.ctrl.ResetWidgetSize(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, saved)

	case "click":
		var body struct {
			ElementURL string `json:"elementUrl"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.ctrl.HandleWidgetClick(id, body.ElementURL)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case "drag":
		if s.ctrl.host != nil {
			s.ctrl.host.StartWidgetDrag(id)
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case "resize":
		var body struct {
			Edge string `json:"edge"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if s.ctrl.host != nil {
			s.ctrl.host.StartWidgetResize(id, body.Edge)
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case "contextmenu":
		if s.ctrl.host != nil {
			s.ctrl.host.ShowWidgetContextMenu(id)
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	default:
		http.NotFound(w, r)
	}
}

func (s *LocalServer) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch, unsub := s.ctrl.SubscribeSSE()
	defer unsub()

	_, _ = fmt.Fprintf(w, "event: ready\ndata: {}\n\n")
	flusher.Flush()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-ch:
			b, _ := json.Marshal(ev)
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, string(b))
			flusher.Flush()
		}
	}
}
