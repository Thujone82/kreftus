package main

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestLocalServerAuthAndState(t *testing.T) {
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctrl := NewAppController(st)
	srv, err := StartLocalServer(ctrl)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	// Unauthenticated request to /api/state must be rejected
	resp, err := http.Get(srv.baseURL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resp.StatusCode)
	}

	// Authenticated request must succeed
	req, _ := http.NewRequest("GET", srv.baseURL+"/api/state", nil)
	req.Header.Set("X-Scripted-Token", srv.Token())
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 with token, got %d", resp2.StatusCode)
	}
	var snap AppSnapshot
	if err := json.NewDecoder(resp2.Body).Decode(&snap); err != nil {
		t.Fatalf("decode AppSnapshot: %v", err)
	}
	if len(snap.SizeFormats) != len(SizeFormats) {
		t.Fatalf("expected %d size formats, got %d", len(SizeFormats), len(snap.SizeFormats))
	}

	// Authenticated /api/sysinfo must return live host metrics
	reqSys, _ := http.NewRequest("GET", srv.baseURL+"/api/sysinfo", nil)
	reqSys.Header.Set("X-Scripted-Token", srv.Token())
	respSys, err := http.DefaultClient.Do(reqSys)
	if err != nil {
		t.Fatal(err)
	}
	defer respSys.Body.Close()
	if respSys.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for /api/sysinfo, got %d", respSys.StatusCode)
	}
	var sm SystemMetrics
	if err := json.NewDecoder(respSys.Body).Decode(&sm); err != nil {
		t.Fatalf("decode SystemMetrics: %v", err)
	}
	if !sm.OK || sm.CPUCores <= 0 {
		t.Fatalf("unexpected SystemMetrics payload: %+v", sm)
	}

	// Widget payload must include pre-injected sysinfo to avoid extra XHR per refresh
	w, err := st.UpsertWidget(WidgetConfig{
		Name:       "test-hello",
		ScriptName: "hello-scripted.js",
		SizeFormat: "medium",
		Visible:    true,
	})
	if err != nil {
		t.Fatal(err)
	}
	reqPay, _ := http.NewRequest("GET", srv.baseURL+"/api/widget/"+w.ID+"/payload", nil)
	reqPay.Header.Set("X-Scripted-Token", srv.Token())
	respPay, err := http.DefaultClient.Do(reqPay)
	if err != nil {
		t.Fatal(err)
	}
	defer respPay.Body.Close()
	if respPay.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for widget payload, got %d", respPay.StatusCode)
	}
	var payload struct {
		ScriptSource string        `json:"scriptSource"`
		SysInfo      SystemMetrics `json:"sysinfo"`
	}
	if err := json.NewDecoder(respPay.Body).Decode(&payload); err != nil {
		t.Fatalf("decode widget payload: %v", err)
	}
	if payload.ScriptSource == "" || !payload.SysInfo.OK || payload.SysInfo.CPUCores <= 0 {
		t.Fatalf("expected scriptSource and valid sysinfo in widget payload, got len=%d sysinfo=%+v", len(payload.ScriptSource), payload.SysInfo)
	}

	// Unauthenticated /api/keychain/keys must return 401
	kcNoAuth, err := http.Get(srv.baseURL + "/api/keychain/keys")
	if err != nil {
		t.Fatal(err)
	}
	kcNoAuth.Body.Close()
	if kcNoAuth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for /api/keychain/keys without token, got %d", kcNoAuth.StatusCode)
	}

	// Authenticated /api/keychain/keys returns list
	kcReq, _ := http.NewRequest("GET", srv.baseURL+"/api/keychain/keys", nil)
	kcReq.Header.Set("X-Scripted-Token", srv.Token())
	kcResp, err := http.DefaultClient.Do(kcReq)
	if err != nil {
		t.Fatal(err)
	}
	defer kcResp.Body.Close()
	if kcResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for /api/keychain/keys, got %d", kcResp.StatusCode)
	}
}
