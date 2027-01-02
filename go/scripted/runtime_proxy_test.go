package main

import (
	"encoding/base64"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestExecuteProxyRequest(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(`{"ok":true,"host":"demo"}`))
	}))
	defer ts.Close()

	res := executeProxyRequest(ProxyRequestPayload{
		URL:    ts.URL,
		Method: "GET",
		Headers: map[string]string{
			"Authorization": "Bearer test-token",
		},
		TimeoutSec: 5,
	})
	if !res.OK || res.StatusCode != 200 {
		t.Fatalf("expected 200 OK, got %+v", res)
	}
	if res.MimeType != "application/json" {
		t.Fatalf("unexpected mimeType: %q", res.MimeType)
	}
	raw, err := base64.StdEncoding.DecodeString(res.BodyBase64)
	if err != nil || string(raw) != `{"ok":true,"host":"demo"}` {
		t.Fatalf("unexpected body: %q err=%v", string(raw), err)
	}

	// Reject non-http schemes
	bad := executeProxyRequest(ProxyRequestPayload{URL: "file:///C:/Windows/win.ini"})
	if bad.OK {
		t.Fatal("expected file:// scheme rejection")
	}
}

func TestExecuteProxyRequestReusesSharedTransport(t *testing.T) {
	if defaultProxyTransport == nil || insecureProxyTransport == nil || defaultProxyTransport == insecureProxyTransport {
		t.Fatal("expected distinct non-nil shared proxy transports")
	}

	var newConns atomic.Int32
	ts := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("pong"))
	}))
	ts.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			newConns.Add(1)
		}
	}
	ts.Start()
	defer ts.Close()

	for i := 0; i < 4; i++ {
		res := executeProxyRequest(ProxyRequestPayload{URL: ts.URL, Method: "GET", TimeoutSec: 5})
		if !res.OK || res.StatusCode != 200 {
			t.Fatalf("call %d failed: %+v", i, res)
		}
	}
	if got := newConns.Load(); got != 1 {
		t.Fatalf("expected 1 pooled TCP connection across 4 sequential calls, got %d", got)
	}
}

func TestSandboxedFileManagerOps(t *testing.T) {
	root := t.TempDir()

	// Write & read string
	w := executeFSOp(root, FSRequest{Op: "writeString", Path: "/documents/cache.json", Content: `{"a":1}`})
	if !w.OK {
		t.Fatalf("writeString failed: %+v", w)
	}
	ex := executeFSOp(root, FSRequest{Op: "fileExists", Path: "/documents/cache.json"})
	if !ex.OK || !ex.Exists {
		t.Fatalf("expected file to exist: %+v", ex)
	}
	rd := executeFSOp(root, FSRequest{Op: "readString", Path: "/documents/cache.json"})
	if !rd.OK || rd.Content != `{"a":1}` {
		t.Fatalf("readString mismatch: %+v", rd)
	}

	// Path traversal attempt is safely jailed inside root (cannot escape root)
	resolved, err := resolveSandboxedPath(root, "/documents/../../../../Windows/win.ini")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	absRoot, _ := filepath.Abs(root)
	if len(resolved) < len(absRoot) || resolved[:len(absRoot)] != absRoot {
		t.Fatalf("path escaped sandbox: %s not under %s", resolved, absRoot)
	}

	// List contents
	ls := executeFSOp(root, FSRequest{Op: "listContents", Path: "/documents"})
	if !ls.OK || len(ls.Entries) != 1 || ls.Entries[0] != "cache.json" {
		t.Fatalf("listContents mismatch: %+v", ls)
	}
}

func TestKeychainRoundTrip(t *testing.T) {
	ks := NewKeychainStore(filepath.Join(t.TempDir(), "keychain.json"))
	if ks.Contains("api_key") {
		t.Fatal("expected empty keychain")
	}
	if err := ks.Set("api_key", "super-secret-value"); err != nil {
		t.Fatalf("Keychain.Set failed: %v", err)
	}
	if !ks.Contains("api_key") {
		t.Fatal("expected api_key to exist")
	}
	got, ok := ks.Get("api_key")
	if !ok || got != "super-secret-value" {
		t.Fatalf("Keychain.Get mismatch: ok=%v got=%q", ok, got)
	}
	if err := ks.Remove("api_key"); err != nil {
		t.Fatalf("Keychain.Remove failed: %v", err)
	}
	if ks.Contains("api_key") {
		t.Fatal("expected api_key to be removed")
	}
}

func TestKeychainListKeys(t *testing.T) {
	ks := NewKeychainStore(filepath.Join(t.TempDir(), "keychain.json"))
	_ = ks.Set("zebra", "1")
	_ = ks.Set("alpha", "2")
	_ = ks.Set("middle", "3")
	keys := ks.ListKeys()
	if len(keys) != 3 || keys[0] != "alpha" || keys[1] != "middle" || keys[2] != "zebra" {
		t.Fatalf("expected sorted keys [alpha middle zebra], got %v", keys)
	}
}

func TestExecuteProxyRequestMultipartAndNoRedirect(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/upload":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			f, _, err := r.FormFile("file")
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			defer f.Close()
			buf := make([]byte, 32)
			n, _ := f.Read(buf)
			_, _ = w.Write([]byte(r.FormValue("note") + ":" + string(buf[:n])))
		case "/redirect":
			http.Redirect(w, r, "/final", http.StatusFound)
		case "/final":
			_, _ = w.Write([]byte("landed"))
		}
	}))
	defer ts.Close()

	res := executeProxyRequest(ProxyRequestPayload{
		URL:    ts.URL + "/upload",
		Method: "POST",
		Multipart: []ProxyMultipartPart{
			{Name: "note", Value: "hello"},
			{Name: "file", Filename: "test.txt", DataBase64: base64.StdEncoding.EncodeToString([]byte("world")), ContentType: "text/plain"},
		},
		TimeoutSec: 5,
	})
	if !res.OK || res.StatusCode != 200 {
		t.Fatalf("multipart request failed: %+v", res)
	}
	raw, _ := base64.StdEncoding.DecodeString(res.BodyBase64)
	if string(raw) != "hello:world" {
		t.Fatalf("expected hello:world, got %q", string(raw))
	}

	followFalse := false
	redirRes := executeProxyRequest(ProxyRequestPayload{
		URL:             ts.URL + "/redirect",
		Method:          "GET",
		FollowRedirects: &followFalse,
		TimeoutSec:      5,
	})
	if !redirRes.OK || redirRes.StatusCode != http.StatusFound {
		t.Fatalf("expected 302 when FollowRedirects=false, got %+v", redirRes)
	}
}
