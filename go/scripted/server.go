package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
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

func scriptUsesSystemMetrics(src string) bool {
	return strings.Contains(src, "System.") ||
		strings.Contains(src, "systemMetrics") ||
		strings.Contains(src, "Device.name") ||
		strings.Contains(src, "batteryLevel") ||
		strings.Contains(src, "isCharging") ||
		strings.Contains(src, "isFullyCharged")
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
		writeJSON(w, http.StatusOK, s.ctrl.RunUpdateCheck())
	}))

	mux.HandleFunc("/api/install-update", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		ver, err := performSelfUpdate(s.ctrl)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "version": ver})
	}))

	mux.HandleFunc("/api/peek/toggle", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		active := s.ctrl.TogglePeek()
		writeJSON(w, http.StatusOK, map[string]bool{"peekActive": active})
	}))

	// Desktop Layout Profiles
	mux.HandleFunc("/api/profiles/switch", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := s.ctrl.SwitchProfile(body.ID); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("/api/profiles/", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/api/profiles/")
		if id == "" || strings.Contains(id, "/") {
			http.NotFound(w, r)
			return
		}
		if err := s.ctrl.DeleteProfile(id); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("/api/profiles", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, s.ctrl.store.Profiles())
		case http.MethodPost:
			var body struct {
				Name string `json:"name"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			p, err := s.ctrl.SaveCurrentAsProfile(body.Name)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, p)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	// Portable Backup & Restore
	mux.HandleFunc("/api/backup/export", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		inc := r.URL.Query().Get("includeKeychain") == "1" || r.URL.Query().Get("includeKeychain") == "true"
		data, err := ExportBackupBytes(s.ctrl.store, inc)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="scripted-backup-%s.zip"`, time.Now().Format("2006-01-02")))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	}))

	mux.HandleFunc("/api/backup/export-dialog", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			IncludeKeychain bool `json:"includeKeychain"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		path, cancelled, err := s.ctrl.ExportBackupToDialog(body.IncludeKeychain)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": !cancelled, "cancelled": cancelled, "path": path})
	}))

	mux.HandleFunc("/api/backup/import-dialog", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		inspect, summary, confirmToken, cancelled, needsConfirm, err := s.ctrl.InspectAndImportBackupFromDialog()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":           !cancelled && !needsConfirm,
			"cancelled":    cancelled,
			"needsConfirm": needsConfirm,
			"confirmToken": confirmToken,
			"inspect":      inspect,
			"summary":      summary,
		})
	}))

	mux.HandleFunc("/api/backup/import-confirm", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			ConfirmToken string `json:"confirmToken"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		summary, err := s.ctrl.ConfirmPendingBackupImport(body.ConfirmToken)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "summary": summary})
	}))

	mux.HandleFunc("/api/backup/import", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		data, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		summary, err := s.ctrl.ImportBackupBytes(data)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, summary)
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

	mux.HandleFunc("/api/keychain/keys", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"keys": s.ctrl.keychain.ListKeys()})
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

	mux.HandleFunc("/api/clipboard", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Op   string `json:"op"`
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		switch req.Op {
		case "get":
			writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "text": getClipboardText()})
		case "set":
			if err := setClipboardText(req.Text); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]interface{}{"ok": false, "error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
		default:
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": "unknown op"})
		}
	}))

	mux.HandleFunc("/api/notification", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Op        string `json:"op"`
			ID        string `json:"id"`
			WidgetID  string `json:"widgetId"`
			Title     string `json:"title"`
			Subtitle  string `json:"subtitle"`
			Body      string `json:"body"`
			OpenURL   string `json:"openUrl"`
			TriggerAt string `json:"triggerAt"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		switch req.Op {
		case "schedule":
			var trig *time.Time
			if strings.TrimSpace(req.TriggerAt) != "" {
				if t, err := time.Parse(time.RFC3339, req.TriggerAt); err == nil {
					trig = &t
				}
			}
			scheduled := s.ctrl.notifs.Schedule(ScriptNotification{
				ID:        req.ID,
				WidgetID:  req.WidgetID,
				Title:     req.Title,
				Subtitle:  req.Subtitle,
				Body:      req.Body,
				OpenURL:   req.OpenURL,
				TriggerAt: trig,
			})
			writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "notification": scheduled})
		case "remove":
			s.ctrl.notifs.Remove(req.ID)
			writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
		case "removeAllPending":
			s.ctrl.notifs.RemoveAllPending()
			writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
		case "allPending":
			writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "notifications": s.ctrl.notifs.Pending()})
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
		// Returns everything the widget host needs to execute & render the widget or Smart Stack cards.
		cfg, ok := s.ctrl.store.GetWidget(id)
		if !ok {
			http.NotFound(w, r)
			return
		}
		type cardPayload struct {
			Item         StackItem `json:"item"`
			ScriptSource string    `json:"scriptSource"`
			ScriptErr    string    `json:"scriptErr,omitempty"`
		}
		var sourceItems []StackItem
		if cfg.IsStack() {
			sourceItems = cfg.Stack.EnabledItems()
			if len(sourceItems) == 0 {
				sourceItems = cfg.EffectiveItems()
			}
		} else {
			sourceItems = cfg.EffectiveItems()
		}
		cards := make([]cardPayload, 0, len(sourceItems))
		firstSrc, firstErr := "", ""
		usesSysInfo := false
		for i, it := range sourceItems {
			src, err := s.ctrl.store.ReadScript(it.ScriptName)
			errStr := ""
			if err != nil {
				errStr = fmt.Sprintf("Unable to read script %q: %v", it.ScriptName, err)
			}
			if i == 0 {
				firstSrc = src
				firstErr = errStr
			}
			if !usesSysInfo && scriptUsesSystemMetrics(src) {
				usesSysInfo = true
			}
			cards = append(cards, cardPayload{
				Item:         it,
				ScriptSource: src,
				ScriptErr:    errStr,
			})
		}
		sw, sh, sc := 1920, 1080, 1.0
		if s.ctrl.host != nil {
			sw, sh, sc = s.ctrl.host.ScreenMetrics()
		}
		var sysSnap SystemMetrics
		if usesSysInfo {
			sysSnap = s.ctrl.sysmon.Snapshot()
		} else {
			sysSnap = s.ctrl.sysmon.PeekSnapshot()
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
			"scriptSource": firstSrc,
			"scriptErr":    firstErr,
			"cards":        cards,
			"sysinfo":      sysSnap,
		})

	case "result":
		var body struct {
			ItemID       string   `json:"itemId"`
			OK           bool     `json:"ok"`
			DurationMs   int64    `json:"durationMs"`
			Error        string   `json:"error"`
			RefreshAfter string   `json:"refreshAfter"`
			ScriptURL    string   `json:"scriptUrl"`
			Relevance    *float64 `json:"relevance"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.ctrl.ReportWidgetResult(id, body.ItemID, body.OK, body.DurationMs, body.Error, body.RefreshAfter, body.ScriptURL, body.Relevance)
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
			ItemID     string `json:"itemId"`
			ElementURL string `json:"elementUrl"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.ctrl.HandleWidgetClick(id, body.ItemID, body.ElementURL)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case "action":
		var body struct {
			ItemID    string `json:"itemId"`
			ActionURL string `json:"actionUrl"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.ctrl.HandleScriptedAction(id, body.ItemID, body.ActionURL)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	case "stack-index":
		var body struct {
			Index int `json:"index"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.ctrl.SetWidgetStackIndex(id, body.Index)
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
