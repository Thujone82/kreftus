//go:build windows

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const minInstallerExeBytes = 500 * 1024

func performSelfUpdate(ctrl *AppController) (string, error) {
	manifest, err := fetchVersionManifest(defaultVersionManifestURL)
	if err != nil {
		return "", fmt.Errorf("fetch version manifest: %w", err)
	}
	if cmp, ok := compareSemver(manifest.Version, appVersion); ok && cmp <= 0 {
		return "", fmt.Errorf("already running v%s (latest published is v%s)", appVersion, manifest.Version)
	}
	expectedHash := ""
	if manifest.SHA256 != nil {
		expectedHash = strings.ToLower(strings.TrimSpace(manifest.SHA256[runtime.GOARCH]))
	}
	if expectedHash == "" {
		return "", fmt.Errorf("published manifest missing SHA-256 hash for %s; please download manually", runtime.GOARCH)
	}

	exePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve executable path: %w", err)
	}
	exeDir := filepath.Dir(exePath)
	if !isDirWritable(exeDir) {
		return "", fmt.Errorf("installation directory %s is not writable; please download manually", exeDir)
	}

	dlURL := appendCacheBuster(downloadURLForArch(runtime.GOARCH), time.Now().Unix())
	client := &http.Client{Timeout: 60 * time.Second}
	req, err := http.NewRequest(http.MethodGet, dlURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Scripted/"+appVersion)
	req.Header.Set("Cache-Control", "no-cache")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download update: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("download server returned HTTP %d", resp.StatusCode)
	}

	tmpPath := exePath + ".update.tmp"
	_ = os.Remove(tmpPath)
	outFile, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", fmt.Errorf("create temp installer: %w", err)
	}

	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(outFile, hasher), io.LimitReader(resp.Body, 128<<20))
	closeErr := outFile.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		if copyErr != nil {
			return "", fmt.Errorf("write update binary: %w", copyErr)
		}
		return "", fmt.Errorf("finalize update binary: %w", closeErr)
	}

	if written < minInstallerExeBytes {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("downloaded file too small (%d bytes)", written)
	}

	// Verify PE/MZ header
	hdrFile, err := os.Open(tmpPath)
	if err == nil {
		var sig [2]byte
		_, _ = io.ReadFull(hdrFile, sig[:])
		_ = hdrFile.Close()
		if sig[0] != 'M' || sig[1] != 'Z' {
			_ = os.Remove(tmpPath)
			return "", fmt.Errorf("downloaded file is not a valid Windows executable")
		}
	}

	actualHash := hex.EncodeToString(hasher.Sum(nil))
	if actualHash != expectedHash {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("SHA-256 verification failed (expected %s, got %s)", expectedHash, actualHash)
	}

	pid := os.Getpid()
	batPath := filepath.Join(os.TempDir(), fmt.Sprintf("scripted-update-%d.cmd", pid))
	oldPath := exePath + ".old"
	script := buildSelfUpdateScript(pid, exePath, tmpPath, oldPath, os.Args[1:])

	if err := os.WriteFile(batPath, []byte(script), 0o644); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("write updater helper: %w", err)
	}

	cmd := exec.Command("cmd.exe", "/C", batPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		_ = os.Remove(tmpPath)
		_ = os.Remove(batPath)
		return "", fmt.Errorf("launch updater helper: %w", err)
	}

	go func() {
		time.Sleep(350 * time.Millisecond)
		if ctrl != nil && ctrl.host != nil {
			ctrl.host.Quit()
		}
	}()
	return manifest.Version, nil
}

func quoteCmdArg(arg string) string {
	if arg == "" {
		return `""`
	}
	escaped := strings.ReplaceAll(arg, `"`, `""`)
	if strings.ContainsAny(escaped, " \t&()<>^|") {
		return `"` + escaped + `"`
	}
	return escaped
}

func buildSelfUpdateScript(pid int, exePath, tmpPath, oldPath string, args []string) string {
	argLine := ""
	if len(args) > 0 {
		quoted := make([]string, 0, len(args))
		for _, a := range args {
			quoted = append(quoted, quoteCmdArg(a))
		}
		argLine = " " + strings.Join(quoted, " ")
	}
	return fmt.Sprintf("@echo off\r\n"+
		"setlocal\r\n"+
		"set /a tries=0\r\n"+
		":waitloop\r\n"+
		"set /a tries+=1\r\n"+
		"if %%tries%% GEQ 45 goto cleanup\r\n"+
		"tasklist /FI \"PID eq %d\" 2>NUL | find /I \" %d \" >NUL\r\n"+
		"if %%errorlevel%%==0 (\r\n"+
		"  timeout /T 1 /NOBREAK >NUL\r\n"+
		"  goto waitloop\r\n"+
		")\r\n"+
		"if exist \"%s\" del /F /Q \"%s\" >NUL 2>&1\r\n"+
		"move /Y \"%s\" \"%s\" >NUL 2>&1\r\n"+
		"if errorlevel 1 goto cleanup\r\n"+
		"move /Y \"%s\" \"%s\" >NUL 2>&1\r\n"+
		"if errorlevel 1 (\r\n"+
		"  move /Y \"%s\" \"%s\" >NUL 2>&1\r\n"+
		"  goto cleanup\r\n"+
		")\r\n"+
		"if exist \"%s\" del /F /Q \"%s\" >NUL 2>&1\r\n"+
		"start \"\" \"%s\"%s\r\n"+
		":cleanup\r\n"+
		"del /F /Q \"%%~f0\" >NUL 2>&1\r\n",
		pid, pid,
		oldPath, oldPath,
		exePath, oldPath,
		tmpPath, exePath,
		oldPath, exePath,
		oldPath, oldPath,
		exePath, argLine,
	)
}
