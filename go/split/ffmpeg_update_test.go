package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseAndCompareFFmpegSemver(t *testing.T) {
	valid := []struct {
		in             string
		maj, min, pat  int
	}{
		{"7.1", 7, 1, 0},
		{"7.1.1", 7, 1, 1},
		{"8.0", 8, 0, 0},
		{"n7.1.1-essentials_build", 7, 1, 1},
		{"7:7.1.1-1", 7, 1, 1},
		{"v8.0.2+extra", 8, 0, 2},
	}
	for _, tc := range valid {
		maj, min, pat, ok := parseFFmpegSemver(tc.in)
		if !ok || maj != tc.maj || min != tc.min || pat != tc.pat {
			t.Fatalf("parseFFmpegSemver(%q) = (%d,%d,%d,%v), want (%d,%d,%d,true)", tc.in, maj, min, pat, ok, tc.maj, tc.min, tc.pat)
		}
	}

	invalid := []string{"", "N", "N-118234-gabc", "20250101", "git", "2025.01"}
	for _, in := range invalid {
		if maj, min, pat, ok := parseFFmpegSemver(in); ok {
			t.Fatalf("parseFFmpegSemver(%q) = (%d,%d,%d,true), want ok=false", in, maj, min, pat)
		}
	}

	cmpCases := []struct {
		a, b string
		want int
	}{
		{"7.1", "8.0", -1},
		{"7.1", "7.1.0", 0},
		{"7.1.2", "7.1.1", 1},
		{"n7.1.1-essentials_build", "7:7.1.1-1", 0},
	}
	for _, tc := range cmpCases {
		got, ok := compareFFmpegSemver(tc.a, tc.b)
		if !ok || got != tc.want {
			t.Fatalf("compareFFmpegSemver(%q, %q) = (%d,%v), want (%d,true)", tc.a, tc.b, got, ok, tc.want)
		}
	}
}

func TestDetectFFmpegInstallMethod(t *testing.T) {
	noEval := func(p string) (string, error) { return p, nil }
	hasAll := func(name string) (string, error) { return name, nil }
	hasNone := func(name string) (string, error) { return "", errors.New("not found") }

	tests := []struct {
		name      string
		goos      string
		path      string
		evalFn    func(string) (string, error)
		lookFn    func(string) (string, error)
		wantMeth  string
		wantPkg   string
		wantAuto  bool
		wantCmd   string
	}{
		{
			name:     "windows winget link",
			goos:     "windows",
			path:     `C:\Users\me\AppData\Local\Microsoft\WinGet\Links\ffmpeg.exe`,
			evalFn:   noEval,
			lookFn:   hasAll,
			wantMeth: "winget",
			wantPkg:  "Gyan.FFmpeg",
			wantAuto: true,
			wantCmd:  "winget upgrade --id Gyan.FFmpeg --source winget",
		},
		{
			name:     "windows winget essentials package",
			goos:     "windows",
			path:     `C:\Users\me\AppData\Local\Microsoft\WinGet\Packages\Gyan.FFmpeg.Essentials_Microsoft.Winget.Source_8wekyb3d8bbwe\ffmpeg-7.1-essentials_build\bin\ffmpeg.exe`,
			evalFn:   noEval,
			lookFn:   hasAll,
			wantMeth: "winget",
			wantPkg:  "Gyan.FFmpeg.Essentials",
			wantAuto: true,
			wantCmd:  "winget upgrade --id Gyan.FFmpeg.Essentials --source winget",
		},
		{
			name:     "windows scoop shim",
			goos:     "windows",
			path:     `C:\Users\me\scoop\shims\ffmpeg.exe`,
			evalFn:   noEval,
			lookFn:   hasAll,
			wantMeth: "scoop",
			wantAuto: true,
			wantCmd:  "scoop update ffmpeg",
		},
		{
			name:     "windows chocolatey",
			goos:     "windows",
			path:     `C:\ProgramData\chocolatey\bin\ffmpeg.exe`,
			evalFn:   noEval,
			lookFn:   hasAll,
			wantMeth: "choco",
			wantAuto: false,
			wantCmd:  "choco upgrade ffmpeg",
		},
		{
			name:     "windows manual",
			goos:     "windows",
			path:     `C:\ffmpeg\bin\ffmpeg.exe`,
			evalFn:   noEval,
			lookFn:   hasAll,
			wantMeth: "manual",
			wantAuto: false,
			wantCmd:  "",
		},
		{
			name:     "darwin homebrew",
			goos:     "darwin",
			path:     `/opt/homebrew/bin/ffmpeg`,
			evalFn:   noEval,
			lookFn:   hasAll,
			wantMeth: "brew",
			wantAuto: true,
			wantCmd:  "brew upgrade ffmpeg",
		},
		{
			name:     "darwin manual",
			goos:     "darwin",
			path:     `/Applications/Tools/ffmpeg`,
			evalFn:   noEval,
			lookFn:   hasNone,
			wantMeth: "manual",
			wantAuto: false,
			wantCmd:  "brew upgrade ffmpeg",
		},
		{
			name:     "linux system",
			goos:     "linux",
			path:     `/usr/bin/ffmpeg`,
			evalFn:   noEval,
			lookFn:   hasAll,
			wantMeth: "system",
			wantAuto: false,
			wantCmd:  "sudo apt update && sudo apt install --only-upgrade ffmpeg",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			meth, pkg, auto, cmd, dl := detectFFmpegInstallMethod(tc.goos, tc.path, tc.evalFn, tc.lookFn)
			if meth != tc.wantMeth || pkg != tc.wantPkg || auto != tc.wantAuto || cmd != tc.wantCmd || dl == "" {
				t.Fatalf("got (%q,%q,%v,%q,%q), want (%q,%q,%v,%q,non-empty)",
					meth, pkg, auto, cmd, dl, tc.wantMeth, tc.wantPkg, tc.wantAuto, tc.wantCmd)
			}
		})
	}
}

func TestFetchLatestFFmpegVersionFromURLs(t *testing.T) {
	ctx := context.Background()

	// Primary plain-text success
	gyanOK := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("8.0.1\n"))
	}))
	defer gyanOK.Close()

	ver, err := fetchLatestFFmpegVersionFromURLs(ctx, gyanOK.Client(), gyanOK.URL, "")
	if err != nil || ver != "8.0.1" {
		t.Fatalf("primary success: got (%q, %v), want (\"8.0.1\", nil)", ver, err)
	}

	// Primary failure falling back to Evermeet JSON
	gyanFail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "oops", http.StatusInternalServerError)
	}))
	defer gyanFail.Close()

	evermeetOK := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"8.0"}`))
	}))
	defer evermeetOK.Close()

	ver, err = fetchLatestFFmpegVersionFromURLs(ctx, gyanFail.Client(), gyanFail.URL, evermeetOK.URL)
	if err != nil || ver != "8.0" {
		t.Fatalf("fallback success: got (%q, %v), want (\"8.0\", nil)", ver, err)
	}

	// Invalid HTML error body rejected
	htmlErr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html><body>502 Bad Gateway</body></html>"))
	}))
	defer htmlErr.Close()

	if ver, err := fetchLatestFFmpegVersionFromURLs(ctx, htmlErr.Client(), htmlErr.URL, htmlErr.URL); err == nil {
		t.Fatalf("expected error for HTML response, got %q", ver)
	}
}

func TestBuildFFmpegUpdateInfo(t *testing.T) {
	outdated := BuildFFmpegUpdateInfo(ToolStatus{Ready: true, FFmpegVersion: "7.1", FFmpegPath: `C:\ffmpeg\bin\ffmpeg.exe`}, "8.0", true, false)
	if !outdated.UpdateAvailable || outdated.UpToDate || outdated.IsNightly {
		t.Fatalf("expected outdated info, got %+v", outdated)
	}

	upToDate := BuildFFmpegUpdateInfo(ToolStatus{Ready: true, FFmpegVersion: "8.0", FFmpegPath: `C:\ffmpeg\bin\ffmpeg.exe`}, "8.0", true, false)
	if !upToDate.UpToDate || upToDate.UpdateAvailable || upToDate.IsNightly {
		t.Fatalf("expected up-to-date info, got %+v", upToDate)
	}

	nightly := BuildFFmpegUpdateInfo(ToolStatus{Ready: true, FFmpegVersion: "N-118234-gabc", FFmpegPath: `C:\ffmpeg\bin\ffmpeg.exe`}, "8.0", true, false)
	if !nightly.IsNightly || nightly.UpdateAvailable || nightly.UpToDate {
		t.Fatalf("expected nightly info with no update nag, got %+v", nightly)
	}

	missing := BuildFFmpegUpdateInfo(ToolStatus{Ready: false}, "8.0", true, false)
	if missing.DownloadURL == "" {
		t.Fatalf("expected DownloadURL to be populated when FFmpeg is missing, got %+v", missing)
	}
	if missing.UpdateAvailable || missing.UpToDate {
		t.Fatalf("expected no update flags when FFmpeg is missing, got %+v", missing)
	}
}

func TestDetectFFmpegInstaller(t *testing.T) {
	only := func(allowed ...string) func(string) (string, error) {
		return func(name string) (string, error) {
			for _, a := range allowed {
				if name == a {
					return a, nil
				}
			}
			return "", errors.New("not found")
		}
	}

	tests := []struct {
		name     string
		goos     string
		lookFn   func(string) (string, error)
		wantMeth string
		wantPkg  string
		wantAuto bool
		wantCmd  string
	}{
		{
			name:     "windows winget",
			goos:     "windows",
			lookFn:   only("winget", "scoop"),
			wantMeth: "winget",
			wantPkg:  "Gyan.FFmpeg",
			wantAuto: true,
			wantCmd:  "winget install --id Gyan.FFmpeg -e --source winget",
		},
		{
			name:     "windows scoop fallback",
			goos:     "windows",
			lookFn:   only("scoop"),
			wantMeth: "scoop",
			wantAuto: true,
			wantCmd:  "scoop install ffmpeg",
		},
		{
			name:     "windows manual fallback",
			goos:     "windows",
			lookFn:   only(),
			wantMeth: "manual",
			wantAuto: false,
			wantCmd:  "winget install Gyan.FFmpeg",
		},
		{
			name:     "darwin brew",
			goos:     "darwin",
			lookFn:   only("brew"),
			wantMeth: "brew",
			wantAuto: true,
			wantCmd:  "brew install ffmpeg",
		},
		{
			name:     "darwin manual",
			goos:     "darwin",
			lookFn:   only(),
			wantMeth: "manual",
			wantAuto: false,
			wantCmd:  "brew install ffmpeg",
		},
		{
			name:     "linux system",
			goos:     "linux",
			lookFn:   only(),
			wantMeth: "system",
			wantAuto: false,
			wantCmd:  "sudo apt install ffmpeg",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			meth, pkg, auto, cmd, dl := detectFFmpegInstaller(tc.goos, tc.lookFn)
			if meth != tc.wantMeth || pkg != tc.wantPkg || auto != tc.wantAuto || cmd != tc.wantCmd || dl == "" {
				t.Fatalf("got (%q,%q,%v,%q,%q), want (%q,%q,%v,%q,non-empty)",
					meth, pkg, auto, cmd, dl, tc.wantMeth, tc.wantPkg, tc.wantAuto, tc.wantCmd)
			}
		})
	}
}

func TestClassifyWinGetError(t *testing.T) {
	baseErr := errors.New("exit status 1")

	for _, msg := range []string{
		"No available upgrade found.",
		"No applicable update found.",
		"No newer package versions are available from the configured sources.",
	} {
		err := classifyWinGetError("Gyan.FFmpeg.Essentials", msg, baseErr)
		if err == nil || !containsAll(err.Error(), "does not have a newer build published yet") {
			t.Fatalf("classifyWinGetError(%q) = %v, want 'does not have a newer build published yet'", msg, err)
		}
	}

	mismatch := classifyWinGetError("Gyan.FFmpeg.Essentials", "No installed package found matching input criteria.", baseErr)
	if mismatch == nil ||
		!containsAll(mismatch.Error(), "could not match installed package Gyan.FFmpeg.Essentials") ||
		!containsAll(mismatch.Error(), "winget install --id Gyan.FFmpeg.Essentials -e --source winget") ||
		containsAll(mismatch.Error(), "newer build published yet") {
		t.Fatalf("classifyWinGetError(mismatch) = %v, want mismatch error with install fallback suggestion", mismatch)
	}

	if !isWinGetNoMatchError("No installed package found matching input criteria.") {
		t.Fatalf("expected isWinGetNoMatchError to match")
	}
	if !isWinGetMultiMatchError("Multiple installed packages found matching input criteria.") {
		t.Fatalf("expected isWinGetMultiMatchError to match")
	}
	if isWinGetNoMatchError("No available upgrade found.") || isWinGetMultiMatchError("No available upgrade found.") {
		t.Fatalf("unexpected match for unrelated WinGet message")
	}
}

func containsAll(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || indexSub(s, sub) >= 0)
}

func indexSub(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
