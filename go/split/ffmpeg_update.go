package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	ffmpegUpdateCacheTTL = 24 * time.Hour
	gyanReleaseURL       = "https://www.gyan.dev/ffmpeg/builds/release-version"
	evermeetReleaseURL   = "https://evermeet.cx/ffmpeg/info/ffmpeg/release"
)

var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

// FFmpegUpdateInfo describes the detected FFmpeg version status and update capability.
type FFmpegUpdateInfo struct {
	Checked         bool   `json:"checked"`
	Checking        bool   `json:"checking"`
	LatestVersion   string `json:"latestVersion,omitempty"`
	UpdateAvailable bool   `json:"updateAvailable"`
	UpToDate        bool   `json:"upToDate"`
	IsNightly       bool   `json:"isNightly,omitempty"`
	InstallMethod   string `json:"installMethod,omitempty"` // "winget" | "scoop" | "brew" | "choco" | "manual" | "system"
	CanAutoUpdate   bool   `json:"canAutoUpdate"`
	CanAutoInstall  bool   `json:"canAutoInstall"`
	InstallerMethod string `json:"installerMethod,omitempty"` // "winget" | "scoop" | "brew" | "manual" | "system"
	InstallCmd      string `json:"installCmd,omitempty"`
	UpdateCmd       string `json:"updateCmd,omitempty"`
	DownloadURL     string `json:"downloadUrl,omitempty"`
	Updating        bool   `json:"updating"`
	UpdatePhase     string `json:"updatePhase,omitempty"`
	UpdateError     string `json:"updateError,omitempty"`
}

func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// parseFFmpegSemver parses release version strings like "7.1", "7.1.1",
// "n7.1.1-essentials_build", or Debian "7:7.1.1-1". Nightly/git/date strings return ok=false.
func parseFFmpegSemver(v string) (major, minor, patch int, ok bool) {
	s := strings.TrimSpace(v)
	if s == "" {
		return 0, 0, 0, false
	}
	// Strip optional package epoch prefix such as "7:7.1.1-1"
	if idx := strings.IndexByte(s, ':'); idx > 0 {
		prefix := s[:idx]
		if isASCIIDigits(prefix) {
			s = strings.TrimSpace(s[idx+1:])
		}
	}
	// Strip leading v/V/n/N only when followed by a digit
	if len(s) >= 2 && (s[0] == 'v' || s[0] == 'V' || s[0] == 'n' || s[0] == 'N') && s[1] >= '0' && s[1] <= '9' {
		s = s[1:]
	}
	// Trim suffixes starting at first '-', '+', '_', '~', or whitespace
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '-', '+', '_', '~', ' ', '\t':
			s = s[:i]
		}
	}
	parts := strings.Split(s, ".")
	if len(parts) != 2 && len(parts) != 3 {
		return 0, 0, 0, false
	}
	for _, p := range parts {
		if !isASCIIDigits(p) {
			return 0, 0, 0, false
		}
	}
	maj, err := strconv.Atoi(parts[0])
	if err != nil || maj >= 1900 {
		return 0, 0, 0, false
	}
	min, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, 0, false
	}
	pat := 0
	if len(parts) == 3 {
		pat, err = strconv.Atoi(parts[2])
		if err != nil {
			return 0, 0, 0, false
		}
	}
	return maj, min, pat, true
}

// compareFFmpegSemver compares two FFmpeg release version strings.
// Returns -1 if a < b, 0 if a == b, 1 if a > b.
func compareFFmpegSemver(a, b string) (int, bool) {
	am, an, ap, okA := parseFFmpegSemver(a)
	bm, bn, bp, okB := parseFFmpegSemver(b)
	if !okA || !okB {
		return 0, false
	}
	if am != bm {
		if am < bm {
			return -1, true
		}
		return 1, true
	}
	if an != bn {
		if an < bn {
			return -1, true
		}
		return 1, true
	}
	if ap != bp {
		if ap < bp {
			return -1, true
		}
		return 1, true
	}
	return 0, true
}

func normalizeSlashLower(p string) string {
	return strings.ToLower(strings.ReplaceAll(p, `\`, "/"))
}

func isWinGetPackagePath(p string) bool {
	np := normalizeSlashLower(p)
	return strings.Contains(np, "/microsoft/winget/packages/")
}

func findBrewBinary(lookPath func(string) (string, error)) (string, bool) {
	if lookPath != nil {
		if p, err := lookPath("brew"); err == nil && p != "" {
			return p, true
		}
	}
	return "", false
}

func lookPathWithBrewFallback(name string) (string, error) {
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	if runtime.GOOS == "darwin" && name == "brew" {
		for _, cand := range []string{"/opt/homebrew/bin/brew", "/usr/local/bin/brew"} {
			if info, err := os.Stat(cand); err == nil && !info.IsDir() {
				return cand, nil
			}
		}
	}
	return "", exec.ErrNotFound
}

func detectFFmpegInstallMethod(
	goos, ffmpegPath string,
	evalSymlinks func(string) (string, error),
	lookPath func(string) (string, error),
) (method, pkgID string, canAuto bool, updateCmd, downloadURL string) {
	rawNorm := normalizeSlashLower(ffmpegPath)
	resolvedNorm := rawNorm
	if evalSymlinks != nil && ffmpegPath != "" {
		if r, err := evalSymlinks(ffmpegPath); err == nil && r != "" {
			resolvedNorm = normalizeSlashLower(r)
		}
	}
	has := func(sub string) bool {
		return strings.Contains(rawNorm, sub) || strings.Contains(resolvedNorm, sub)
	}
	hasPrefix := func(pre string) bool {
		return strings.HasPrefix(rawNorm, pre) || strings.HasPrefix(resolvedNorm, pre)
	}
	hasCmd := func(name string) bool {
		if lookPath == nil {
			return false
		}
		_, err := lookPath(name)
		return err == nil
	}

	switch goos {
	case "windows":
		downloadURL = "https://www.gyan.dev/ffmpeg/builds/"
		if has("/microsoft/winget/") {
			pkgID = "Gyan.FFmpeg"
			switch {
			case has("gyan.ffmpeg.essentials"):
				pkgID = "Gyan.FFmpeg.Essentials"
			case has("gyan.ffmpeg.shared"):
				pkgID = "Gyan.FFmpeg.Shared"
			case has("btbn.ffmpeg"):
				pkgID = "BtbN.FFmpeg.GPL"
			}
			method = "winget"
			canAuto = hasCmd("winget")
			updateCmd = fmt.Sprintf("winget upgrade --id %s --source winget", pkgID)
			return
		}
		if has("/scoop/") {
			method = "scoop"
			canAuto = hasCmd("scoop")
			updateCmd = "scoop update ffmpeg"
			return
		}
		if has("/chocolatey/") {
			method = "choco"
			canAuto = false
			updateCmd = "choco upgrade ffmpeg"
			return
		}
		method = "manual"
		canAuto = false
		updateCmd = ""
		return

	case "darwin":
		downloadURL = "https://evermeet.cx/ffmpeg/"
		if hasPrefix("/opt/homebrew/") || has("/cellar/ffmpeg/") || has("/homebrew/") || has("/usr/local/opt/ffmpeg") {
			method = "brew"
			_, canAuto = findBrewBinary(lookPath)
			updateCmd = "brew upgrade ffmpeg"
			return
		}
		method = "manual"
		canAuto = false
		updateCmd = "brew upgrade ffmpeg"
		return

	case "linux":
		downloadURL = "https://ffmpeg.org/download.html#build-linux"
		method = "system"
		canAuto = false
		updateCmd = "sudo apt update && sudo apt install --only-upgrade ffmpeg"
		return

	default:
		downloadURL = "https://ffmpeg.org/download.html"
		method = "manual"
		canAuto = false
		updateCmd = ""
		return
	}
}

// DetectFFmpegInstallMethod inspects ffmpegPath on the current OS to determine how it was installed
// and whether Split can trigger an in-app package-manager upgrade.
func DetectFFmpegInstallMethod(ffmpegPath string) (method, pkgID string, canAuto bool, updateCmd, downloadURL string) {
	return detectFFmpegInstallMethod(runtime.GOOS, ffmpegPath, filepath.EvalSymlinks, lookPathWithBrewFallback)
}

func detectFFmpegInstaller(goos string, lookPath func(string) (string, error)) (method, pkgID string, canAuto bool, installCmd, downloadURL string) {
	hasCmd := func(name string) bool {
		if lookPath == nil {
			return false
		}
		_, err := lookPath(name)
		return err == nil
	}

	switch goos {
	case "windows":
		downloadURL = "https://www.gyan.dev/ffmpeg/builds/"
		if hasCmd("winget") {
			return "winget", "Gyan.FFmpeg", true, "winget install --id Gyan.FFmpeg -e --source winget", downloadURL
		}
		if hasCmd("scoop") {
			return "scoop", "", true, "scoop install ffmpeg", downloadURL
		}
		return "manual", "", false, "winget install Gyan.FFmpeg", downloadURL
	case "darwin":
		downloadURL = "https://evermeet.cx/ffmpeg/"
		if _, ok := findBrewBinary(lookPath); ok {
			return "brew", "", true, "brew install ffmpeg", downloadURL
		}
		return "manual", "", false, "brew install ffmpeg", downloadURL
	case "linux":
		return "system", "", false, "sudo apt install ffmpeg", "https://ffmpeg.org/download.html#build-linux"
	default:
		return "manual", "", false, "", "https://ffmpeg.org/download.html"
	}
}

// DetectFFmpegInstaller detects the best available package manager on this OS for installing FFmpeg.
func DetectFFmpegInstaller() (method, pkgID string, canAuto bool, installCmd, downloadURL string) {
	return detectFFmpegInstaller(runtime.GOOS, lookPathWithBrewFallback)
}

// BuildFFmpegUpdateInfo builds the frontend-ready FFmpeg update descriptor for the current tool state.
func BuildFFmpegUpdateInfo(tools ToolStatus, latestVersion string, checked, checking bool) FFmpegUpdateInfo {
	method, _, canAuto, updateCmd, downloadURL := DetectFFmpegInstallMethod(tools.FFmpegPath)
	instMethod, _, canInstall, installCmd, instDownloadURL := DetectFFmpegInstaller()
	if downloadURL == "" {
		downloadURL = instDownloadURL
	}
	info := FFmpegUpdateInfo{
		Checked:         checked,
		Checking:        checking,
		LatestVersion:   strings.TrimSpace(latestVersion),
		InstallMethod:   method,
		CanAutoUpdate:   canAuto,
		CanAutoInstall:  canInstall,
		InstallerMethod: instMethod,
		InstallCmd:      installCmd,
		UpdateCmd:       updateCmd,
		DownloadURL:     downloadURL,
	}
	if tools.FFmpegVersion != "" {
		if _, _, _, ok := parseFFmpegSemver(tools.FFmpegVersion); !ok {
			info.IsNightly = true
		}
	}
	if checked && info.LatestVersion != "" && tools.FFmpegVersion != "" && !info.IsNightly {
		if cmp, ok := compareFFmpegSemver(tools.FFmpegVersion, info.LatestVersion); ok {
			if cmp < 0 {
				info.UpdateAvailable = true
			} else {
				info.UpToDate = true
			}
		}
	}
	return info
}

func fetchLatestFFmpegVersionFromURLs(ctx context.Context, client *http.Client, gyanURL, evermeetURL string) (string, error) {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	doGet := func(url string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Split-Video-Splitter")
		return client.Do(req)
	}

	var firstErr error
	if gyanURL != "" {
		resp, err := doGet(gyanURL)
		if err != nil {
			firstErr = err
		} else {
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, 256))
			_ = resp.Body.Close()
			if readErr == nil && resp.StatusCode == http.StatusOK {
				ver := strings.TrimSpace(string(body))
				if _, _, _, ok := parseFFmpegSemver(ver); ok {
					return ver, nil
				}
				firstErr = fmt.Errorf("invalid release version from gyan.dev: %q", ver)
			} else if readErr != nil {
				firstErr = readErr
			} else {
				firstErr = fmt.Errorf("gyan.dev returned HTTP %d", resp.StatusCode)
			}
		}
	}

	if evermeetURL != "" {
		resp, err := doGet(evermeetURL)
		if err != nil {
			if firstErr != nil {
				return "", fmt.Errorf("%v; fallback: %w", firstErr, err)
			}
			return "", err
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		_ = resp.Body.Close()
		if readErr == nil && resp.StatusCode == http.StatusOK {
			var payload struct {
				Version string `json:"version"`
			}
			if err := json.Unmarshal(body, &payload); err == nil {
				ver := strings.TrimSpace(payload.Version)
				if _, _, _, ok := parseFFmpegSemver(ver); ok {
					return ver, nil
				}
				return "", fmt.Errorf("invalid release version from evermeet.cx: %q", ver)
			} else {
				return "", fmt.Errorf("invalid JSON from evermeet.cx: %w", err)
			}
		}
		if readErr != nil {
			return "", readErr
		}
		return "", fmt.Errorf("evermeet.cx returned HTTP %d", resp.StatusCode)
	}

	if firstErr != nil {
		return "", firstErr
	}
	return "", fmt.Errorf("no FFmpeg version sources configured")
}

// FetchLatestFFmpegVersion queries the latest stable FFmpeg release version with a short timeout.
func FetchLatestFFmpegVersion(ctx context.Context) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 5 * time.Second}
	return fetchLatestFFmpegVersionFromURLs(cctx, client, gyanReleaseURL, evermeetReleaseURL)
}

func cleanUpdateLine(raw string) string {
	s := ansiEscapeRe.ReplaceAllString(raw, "")
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// Filter single-char spinners and pure progress-bar/symbol noise
	switch s {
	case "-", `\`, "|", "/", "...":
		return ""
	}
	alnum := 0
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			alnum++
		}
	}
	if alnum < 4 {
		return ""
	}
	if len(s) > 64 {
		s = s[:61] + "..."
	}
	return s
}

func formatUpdatePhase(method, line string) string {
	low := strings.ToLower(line)
	switch {
	case strings.Contains(low, "downloading"):
		return "Downloading latest FFmpeg..."
	case strings.Contains(low, "verifying") || strings.Contains(low, "hash"):
		return "Verifying download..."
	case strings.Contains(low, "extracting"):
		return "Extracting archive..."
	case strings.Contains(low, "starting package install") || strings.Contains(low, "installing") || strings.Contains(low, "pouring"):
		return "Installing FFmpeg..."
	case strings.Contains(low, "successfully installed") || strings.Contains(low, "updated"):
		return "Finalizing update..."
	case line != "":
		return line
	}
	switch method {
	case "winget":
		return "Updating via WinGet..."
	case "scoop":
		return "Updating via Scoop..."
	case "brew":
		return "Updating via Homebrew..."
	default:
		return "Updating FFmpeg..."
	}
}

func isWinGetNoMatchError(outStr string) bool {
	return strings.Contains(strings.ToLower(outStr), "no installed package found matching input criteria")
}

func isWinGetMultiMatchError(outStr string) bool {
	return strings.Contains(strings.ToLower(outStr), "multiple installed packages found")
}

func classifyWinGetError(pkgID, outStr string, waitErr error) error {
	outLow := strings.ToLower(outStr)
	if strings.Contains(outLow, "no applicable update found") ||
		strings.Contains(outLow, "no available upgrade found") ||
		strings.Contains(outLow, "no newer package versions are available") {
		return fmt.Errorf("WinGet does not have a newer build published yet — use the Download link if you want it now")
	}
	if isWinGetNoMatchError(outStr) {
		return fmt.Errorf("WinGet could not match installed package %s — try running \"winget install --id %s -e --source winget\" or use the Download link", pkgID, pkgID)
	}
	if outStr != "" {
		lines := strings.Split(outStr, "\n")
		last := strings.TrimSpace(lines[len(lines)-1])
		if last != "" {
			return fmt.Errorf("winget upgrade failed: %s", last)
		}
	}
	return fmt.Errorf("winget upgrade failed: %w", waitErr)
}

func runStreamingCommand(ctx context.Context, method, bin string, args []string, onPhase func(string)) (string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	hideSubprocessWindow(cmd)

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	if onPhase != nil {
		onPhase(formatUpdatePhase(method, ""))
	}

	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		return "", fmt.Errorf("failed to start %s: %w", method, err)
	}

	var tailMu sync.Mutex
	var tailBuf strings.Builder
	const maxTail = 4096
	appendTail := func(s string) {
		if s == "" {
			return
		}
		tailMu.Lock()
		tailBuf.WriteString(s)
		tailBuf.WriteByte('\n')
		if tailBuf.Len() > maxTail {
			cur := tailBuf.String()
			tailBuf.Reset()
			tailBuf.WriteString(cur[len(cur)-maxTail:])
		}
		tailMu.Unlock()
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 1024)
		var pending strings.Builder
		var lastEmit time.Time
		emitLine := func(raw string) {
			cleaned := cleanUpdateLine(raw)
			if cleaned == "" {
				return
			}
			appendTail(cleaned)
			if onPhase != nil && (lastEmit.IsZero() || time.Since(lastEmit) >= 150*time.Millisecond) {
				lastEmit = time.Now()
				onPhase(formatUpdatePhase(method, cleaned))
			}
		}
		for {
			n, readErr := pr.Read(buf)
			if n > 0 {
				chunk := buf[:n]
				for _, b := range chunk {
					if b == '\r' || b == '\n' {
						if pending.Len() > 0 {
							emitLine(pending.String())
							pending.Reset()
						}
					} else {
						pending.WriteByte(b)
					}
				}
			}
			if readErr != nil {
				if pending.Len() > 0 {
					emitLine(pending.String())
				}
				return
			}
		}
	}()

	waitErr := cmd.Wait()
	_ = pw.Close()
	<-done
	_ = pr.Close()

	tailMu.Lock()
	outStr := strings.TrimSpace(tailBuf.String())
	tailMu.Unlock()
	return outStr, waitErr
}

// RunFFmpegAutoUpdate upgrades FFmpeg in-place using the detected package manager (WinGet, Scoop, or Homebrew).
func RunFFmpegAutoUpdate(ctx context.Context, ffmpegPath string, onPhase func(string)) error {
	method, pkgID, canAuto, _, _ := DetectFFmpegInstallMethod(ffmpegPath)
	if !canAuto {
		return fmt.Errorf("automatic update is not available for this FFmpeg installation")
	}

	switch method {
	case "winget":
		wingetBin, err := exec.LookPath("winget")
		if err != nil {
			return fmt.Errorf("winget executable not found on PATH")
		}
		args := []string{
			"upgrade", "--id", pkgID, "--source", "winget",
			"--accept-package-agreements",
			"--accept-source-agreements",
			"--disable-interactivity",
		}
		outStr, waitErr := runStreamingCommand(ctx, method, wingetBin, args, onPhase)
		if waitErr != nil && ctx.Err() == nil && isWinGetNoMatchError(outStr) {
			queryArgs := []string{
				"upgrade", "-q", pkgID, "--source", "winget",
				"--accept-package-agreements",
				"--accept-source-agreements",
				"--disable-interactivity",
			}
			outStr, waitErr = runStreamingCommand(ctx, method, wingetBin, queryArgs, onPhase)
		}
		if waitErr != nil && ctx.Err() == nil && (isWinGetNoMatchError(outStr) || isWinGetMultiMatchError(outStr)) {
			installArgs := []string{
				"install", "--id", pkgID, "-e", "--source", "winget",
				"--accept-package-agreements",
				"--accept-source-agreements",
				"--disable-interactivity",
			}
			outStr, waitErr = runStreamingCommand(ctx, method, wingetBin, installArgs, onPhase)
		}
		if waitErr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return classifyWinGetError(pkgID, outStr, waitErr)
		}
		return nil

	case "scoop":
		scoopBin, err := exec.LookPath("scoop")
		if err != nil {
			return fmt.Errorf("scoop executable not found on PATH")
		}
		outStr, waitErr := runStreamingCommand(ctx, method, scoopBin, []string{"update", "ffmpeg"}, onPhase)
		if waitErr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if outStr != "" {
				lines := strings.Split(outStr, "\n")
				last := strings.TrimSpace(lines[len(lines)-1])
				if last != "" {
					return fmt.Errorf("%s upgrade failed: %s", method, last)
				}
			}
			return fmt.Errorf("%s upgrade failed: %w", method, waitErr)
		}
		return nil

	case "brew":
		brewBin, err := lookPathWithBrewFallback("brew")
		if err != nil {
			return fmt.Errorf("brew executable not found")
		}
		outStr, waitErr := runStreamingCommand(ctx, method, brewBin, []string{"upgrade", "ffmpeg"}, onPhase)
		if waitErr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if outStr != "" {
				lines := strings.Split(outStr, "\n")
				last := strings.TrimSpace(lines[len(lines)-1])
				if last != "" {
					return fmt.Errorf("%s upgrade failed: %s", method, last)
				}
			}
			return fmt.Errorf("%s upgrade failed: %w", method, waitErr)
		}
		return nil

	default:
		return fmt.Errorf("unsupported package manager %q", method)
	}
}

// RunFFmpegAutoInstall installs FFmpeg using the best available package manager on this OS (WinGet, Scoop, or Homebrew).
func RunFFmpegAutoInstall(ctx context.Context, onPhase func(string)) error {
	method, pkgID, canAuto, _, _ := DetectFFmpegInstaller()
	if !canAuto {
		return fmt.Errorf("automatic installation is not available on this system")
	}

	switch method {
	case "winget":
		wingetBin, err := exec.LookPath("winget")
		if err != nil {
			return fmt.Errorf("winget executable not found on PATH")
		}
		args := []string{
			"install", "--id", pkgID, "-e", "--source", "winget",
			"--accept-package-agreements",
			"--accept-source-agreements",
			"--disable-interactivity",
		}
		outStr, waitErr := runStreamingCommand(ctx, method, wingetBin, args, onPhase)
		if waitErr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if strings.Contains(strings.ToLower(outStr), "already installed") {
				return nil
			}
			if outStr != "" {
				lines := strings.Split(outStr, "\n")
				last := strings.TrimSpace(lines[len(lines)-1])
				if last != "" {
					return fmt.Errorf("winget install failed: %s", last)
				}
			}
			return fmt.Errorf("winget install failed: %w", waitErr)
		}
		return nil

	case "scoop":
		scoopBin, err := exec.LookPath("scoop")
		if err != nil {
			return fmt.Errorf("scoop executable not found on PATH")
		}
		outStr, waitErr := runStreamingCommand(ctx, method, scoopBin, []string{"install", "ffmpeg"}, onPhase)
		if waitErr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if outStr != "" {
				lines := strings.Split(outStr, "\n")
				last := strings.TrimSpace(lines[len(lines)-1])
				if last != "" {
					return fmt.Errorf("%s install failed: %s", method, last)
				}
			}
			return fmt.Errorf("%s install failed: %w", method, waitErr)
		}
		return nil

	case "brew":
		brewBin, err := lookPathWithBrewFallback("brew")
		if err != nil {
			return fmt.Errorf("brew executable not found")
		}
		outStr, waitErr := runStreamingCommand(ctx, method, brewBin, []string{"install", "ffmpeg"}, onPhase)
		if waitErr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if outStr != "" {
				lines := strings.Split(outStr, "\n")
				last := strings.TrimSpace(lines[len(lines)-1])
				if last != "" {
					return fmt.Errorf("%s install failed: %s", method, last)
				}
			}
			return fmt.Errorf("%s install failed: %w", method, waitErr)
		}
		return nil

	default:
		return fmt.Errorf("unsupported package manager %q", method)
	}
}
