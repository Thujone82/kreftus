package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

type stubHost struct {
	title       string
	theme       string
	systemDark  bool
	quitCalled  bool
}

func (h *stubHost) Run() error              { return nil }
func (h *stubHost) Quit()                   { h.quitCalled = true }
func (h *stubHost) SetWindowTitle(t string) { h.title = t }
func (h *stubHost) ApplyTheme(t string)     { h.theme = t }
func (h *stubHost) IsSystemDark() bool      { return h.systemDark }

func TestLocalServerAuthAndGameplay(t *testing.T) {
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	host := &stubHost{systemDark: true}
	ctrl := NewAppController(st, host)

	ls := &LocalServer{
		ctrl:  ctrl,
		token: "test-token-123",
	}
	mux := http.NewServeMux()
	ls.registerRoutes(mux)

	// 1. Unauthorized API call must be rejected
	req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// 2. Authorized state fetch
	req = httptest.NewRequest(http.MethodGet, "/api/state", nil)
	req.Header.Set("X-Hexsweep-Token", ls.token)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with token, got %d", rec.Code)
	}
	var snap GameSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	if snap.Cols != 24 || snap.Rows != 20 || snap.TotalMines != 56 {
		t.Fatalf("unexpected default expert snapshot: %dx%d mines=%d", snap.Cols, snap.Rows, snap.TotalMines)
	}

	// 3. New beginner game updates window title and difficulty
	body := bytes.NewBufferString(`{"difficulty":"beginner"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/new-game", body)
	req.Header.Set("X-Hexsweep-Token", ls.token)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("new-game status=%d", rec.Code)
	}
	if host.title != "Hexsweep - Beginner" {
		t.Fatalf("expected window title 'Hexsweep - Beginner', got %q", host.title)
	}

	// 4. Reveal and flag
	req = httptest.NewRequest(http.MethodPost, "/api/reveal", bytes.NewBufferString(`{"col":4,"row":4}`))
	req.Header.Set("X-Hexsweep-Token", ls.token)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("reveal status=%d", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &snap)
	if snap.RevealedCount == 0 {
		t.Fatal("expected revealedCount > 0 after first click")
	}

	// 5. Theme change triggers host.ApplyTheme
	req = httptest.NewRequest(http.MethodPost, "/api/settings", bytes.NewBufferString(`{"theme":"light"}`))
	req.Header.Set("X-Hexsweep-Token", ls.token)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || host.theme != "light" {
		t.Fatalf("expected host theme 'light', got %q (code=%d)", host.theme, rec.Code)
	}

	// 6. Embedded icon serves PNG
	req = httptest.NewRequest(http.MethodGet, "/icon.png", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("expected image/png icon, got code=%d ct=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
}
