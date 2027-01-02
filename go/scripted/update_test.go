package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
		ok   bool
	}{
		{"1.1.0", "1.0.0", 1, true},
		{"v1.1.1", "1.1.0", 1, true},
		{"2.0.0", "1.9.9", 1, true},
		{"1.1.0", "1.1.0", 0, true},
		{"1.0.0", "1.1.0", -1, true},
		{"1.0", "1.0.0", 0, false},
		{"bad", "1.0.0", 0, false},
	}
	for _, tc := range cases {
		got, ok := compareSemver(tc.a, tc.b)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Fatalf("compareSemver(%q, %q) = (%d, %v), want (%d, %v)", tc.a, tc.b, got, ok, tc.want, tc.ok)
		}
	}
}

func TestEvaluateUpdateStatus(t *testing.T) {
	// Core regression: v1.0.0 running on same/parent commit must detect remote v1.1.0 as update_available.
	if got := evaluateUpdateStatus("1.0.0", "f573c02127", "1.1.0", "f573c02127"); got != "update_available" {
		t.Fatalf("expected update_available for 1.0.0 vs 1.1.0 even with matching commit, got %q", got)
	}
	if got := evaluateUpdateStatus("1.0.0", "dev", "1.1.0", ""); got != "update_available" {
		t.Fatalf("expected update_available for older dev build vs 1.1.0, got %q", got)
	}
	if got := evaluateUpdateStatus("1.1.1", "abc1234", "1.1.1", "def5678"); got != "up_to_date" {
		t.Fatalf("expected up_to_date when versions match, got %q", got)
	}
	if got := evaluateUpdateStatus("1.1.1", "dev", "1.1.1", ""); got != "dev" {
		t.Fatalf("expected dev when versions match and commit is dev, got %q", got)
	}
	if got := evaluateUpdateStatus("1.1.1", "", "1.1.1", ""); got != "dev" {
		t.Fatalf("expected dev when versions match and commit is empty, got %q", got)
	}

	// Commit fallback when remoteVer is empty:
	if got := evaluateUpdateStatus("1.1.1", "abc1234567", "", "abc1234567"); got != "up_to_date" {
		t.Fatalf("expected up_to_date for fallback SHA match, got %q", got)
	}
	if got := evaluateUpdateStatus("1.1.1", "old1111111", "", "new2222222"); got != "update_available" {
		t.Fatalf("expected update_available for fallback SHA mismatch, got %q", got)
	}
}

func TestCheckForUpdatesWithURLs(t *testing.T) {
	manifestSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == "" {
			t.Errorf("expected cache-buster query param t")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"1.2.0","buildTime":"2026-12-06T16:50:00Z","commit":"8bfe7fd537"}`))
	}))
	defer manifestSrv.Close()

	commitsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/vnd.github+json" {
			t.Errorf("unexpected Accept header: %q", r.Header.Get("Accept"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{
			"sha": "999999999999",
			"commit": {
				"message": "Release v1.2.0\n\nExtra details",
				"author": { "date": "2026-12-06T16:51:00Z" }
			}
		}]`))
	}))
	defer commitsSrv.Close()

	rateLimitedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rate limited", http.StatusForbidden)
	}))
	defer rateLimitedSrv.Close()

	badManifestSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer badManifestSrv.Close()

	origVer := appVersion
	origCommit := buildCommit
	defer func() {
		appVersion = origVer
		buildCommit = origCommit
	}()

	// 1. Both manifest and commits OK -> update_available with enriched message
	appVersion = "1.0.0"
	buildCommit = "8bfe7fd537"
	res := checkForUpdatesWithURLs(manifestSrv.URL, commitsSrv.URL)
	if res.Status != "update_available" {
		t.Fatalf("expected update_available, got %+v", res)
	}
	if res.LatestVer != "1.2.0" || res.LatestMessage != "Release v1.2.0" {
		t.Fatalf("unexpected version/message: %+v", res)
	}
	if res.DownloadURL == "" || res.ProjectURL == "" {
		t.Fatalf("expected DownloadURL and ProjectURL to be populated: %+v", res)
	}

	// 2. Manifest OK + GitHub 403 rate-limited -> still succeeds!
	appVersion = "1.2.0"
	buildCommit = "abc1234567"
	res2 := checkForUpdatesWithURLs(manifestSrv.URL, rateLimitedSrv.URL)
	if res2.Status != "up_to_date" || res2.LatestVer != "1.2.0" {
		t.Fatalf("expected up_to_date even when GitHub commits API returns 403, got %+v", res2)
	}

	// 3. Both failing -> error
	resErr := checkForUpdatesWithURLs(badManifestSrv.URL, rateLimitedSrv.URL)
	if resErr.Status != "error" || resErr.Error == "" {
		t.Fatalf("expected error status when both manifest and commits fail, got %+v", resErr)
	}

	// 4. Manifest failing + commitsURL empty -> error
	resErr2 := checkForUpdatesWithURLs(badManifestSrv.URL, "")
	if resErr2.Status != "error" || resErr2.Error == "" {
		t.Fatalf("expected error status when manifest fails and commitsURL is empty, got %+v", resErr2)
	}
}

func TestVerifyReaderSHA256AndManifestHash(t *testing.T) {
	payload := "scripted-binary-payload"
	sum := sha256.Sum256([]byte(payload))
	wantHex := hex.EncodeToString(sum[:])

	gotHex, ok, err := verifyReaderSHA256(strings.NewReader(payload), wantHex)
	if err != nil || !ok || gotHex != wantHex {
		t.Fatalf("expected match, got hex=%q ok=%v err=%v", gotHex, ok, err)
	}

	_, okWrong, err := verifyReaderSHA256(strings.NewReader(payload), "deadbeef")
	if err != nil || okWrong {
		t.Fatalf("expected mismatch, got ok=%v err=%v", okWrong, err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"9.9.9","buildTime":"2026-12-12T15:00:00Z","commit":"abc1234","sha256":{"amd64":"` + wantHex + `","386":"` + wantHex + `"}}`))
	}))
	defer srv.Close()

	origVer := appVersion
	defer func() { appVersion = origVer }()
	appVersion = "1.2.0"

	res := checkForUpdatesWithURLs(srv.URL, "")
	if res.Status != "update_available" || !res.CanSelfUpdate || res.LatestSHA256 != wantHex {
		t.Fatalf("expected CanSelfUpdate=true and hash %q, got %+v", wantHex, res)
	}
}

func TestReleaseNotesInManifest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"2.0.0","buildTime":"2027-01-01T00:00:00Z","commit":"abc1234","releaseNotes":["Added notifications","Fixed DrawContext"]}`))
	}))
	defer srv.Close()

	origVer := appVersion
	defer func() { appVersion = origVer }()
	appVersion = "1.3.0"

	res := checkForUpdatesWithURLs(srv.URL, "")
	if len(res.ReleaseNotes) != 2 || res.ReleaseNotes[0] != "Added notifications" {
		t.Fatalf("expected release notes parsed, got %+v", res.ReleaseNotes)
	}
}

func TestBuildSelfUpdateScriptSafety(t *testing.T) {
	script := buildSelfUpdateScript(1234, `C:\Program Files\Scripted\scripted.exe`, `C:\Program Files\Scripted\scripted.exe.update.tmp`, `C:\Program Files\Scripted\scripted.exe.old`, []string{"--minimized", "--data-dir", `C:\My Data`})
	if !strings.Contains(script, "GEQ 45 goto cleanup") {
		t.Fatalf("expected retry cap in self-update script:\n%s", script)
	}
	if !strings.Contains(script, `move /Y "C:\Program Files\Scripted\scripted.exe.old" "C:\Program Files\Scripted\scripted.exe"`) {
		t.Fatalf("expected rollback move in self-update script:\n%s", script)
	}
	if !strings.Contains(script, `--minimized --data-dir "C:\My Data"`) {
		t.Fatalf("expected preserved CLI args in self-update script:\n%s", script)
	}
}
