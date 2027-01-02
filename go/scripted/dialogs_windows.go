//go:build windows

package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const (
	hkeyCurrentUser = 0x80000001
	keySetValue     = 0x0002
	keyQueryValue   = 0x0001
	regSZ           = 1
	regDword        = 4

	ofnAllowMultiSelect = 0x00000200
	ofnFileMustExist    = 0x00001000
	ofnPathMustExist    = 0x00000800
	ofnNoChangeDir      = 0x00000008
	ofnExplorer         = 0x00080000
	ofnOverwritePrompt  = 0x00000002

	cryptProtectUIForbidden = 0x01
)

type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	Flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        unsafe.Pointer
	dwReserved        uint32
	FlagsEx           uint32
}

type dataBlob struct {
	cbData uint32
	pbData *byte
}

func openScriptFilesDialog(owner uintptr, initialDir string) ([]string, bool) {
	buf := make([]uint16, 32768)
	filter := buildNullSeparatedUTF16(
		"Scriptable Scripts (*.js)", "*.js",
		"All Files (*.*)", "*.*",
	)
	title := utf16Ptr("Import Scriptable Scripts")
	var initPtr *uint16
	if initialDir != "" {
		initPtr = utf16Ptr(initialDir)
	}

	ofn := openFileNameW{
		lStructSize:     uint32(unsafe.Sizeof(openFileNameW{})),
		hwndOwner:       owner,
		lpstrFilter:     &filter[0],
		nFilterIndex:    1,
		lpstrFile:       &buf[0],
		nMaxFile:        uint32(len(buf)),
		lpstrInitialDir: initPtr,
		lpstrTitle:      title,
		Flags:           ofnExplorer | ofnAllowMultiSelect | ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir,
	}

	r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(filter)
	runtime.KeepAlive(title)
	runtime.KeepAlive(initPtr)
	runtime.KeepAlive(buf)
	if r == 0 {
		return nil, false
	}

	parts := splitNullSeparatedUTF16(buf)
	if len(parts) == 0 {
		return nil, false
	}
	if len(parts) == 1 {
		return []string{parts[0]}, true
	}
	dir := parts[0]
	out := make([]string, 0, len(parts)-1)
	for _, f := range parts[1:] {
		out = append(out, filepath.Join(dir, f))
	}
	return out, true
}

func saveBackupFileDialog(owner uintptr, defaultName string) (string, bool) {
	buf := make([]uint16, 4096)
	if defaultName != "" {
		copyUTF16(buf, defaultName)
	}
	filter := buildNullSeparatedUTF16(
		"Scripted Backup Archive (*.zip)", "*.zip",
		"All Files (*.*)", "*.*",
	)
	title := utf16Ptr("Export Scripted Backup")
	defExt := utf16Ptr("zip")
	ofn := openFileNameW{
		lStructSize:  uint32(unsafe.Sizeof(openFileNameW{})),
		hwndOwner:    owner,
		lpstrFilter:  &filter[0],
		nFilterIndex: 1,
		lpstrFile:    &buf[0],
		nMaxFile:     uint32(len(buf)),
		lpstrTitle:   title,
		lpstrDefExt:  defExt,
		Flags:        ofnExplorer | ofnOverwritePrompt | ofnPathMustExist | ofnNoChangeDir,
	}
	r, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(filter)
	runtime.KeepAlive(title)
	runtime.KeepAlive(defExt)
	runtime.KeepAlive(buf)
	if r == 0 {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

func openBackupFileDialog(owner uintptr) (string, bool) {
	buf := make([]uint16, 4096)
	filter := buildNullSeparatedUTF16(
		"Scripted Backup Archive (*.zip)", "*.zip",
		"All Files (*.*)", "*.*",
	)
	title := utf16Ptr("Import Scripted Backup")
	ofn := openFileNameW{
		lStructSize:  uint32(unsafe.Sizeof(openFileNameW{})),
		hwndOwner:    owner,
		lpstrFilter:  &filter[0],
		nFilterIndex: 1,
		lpstrFile:    &buf[0],
		nMaxFile:     uint32(len(buf)),
		lpstrTitle:   title,
		Flags:        ofnExplorer | ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir,
	}
	r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(filter)
	runtime.KeepAlive(title)
	runtime.KeepAlive(buf)
	if r == 0 {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

func buildNullSeparatedUTF16(pairs ...string) []uint16 {
	var out []uint16
	for _, s := range pairs {
		u, _ := syscall.UTF16FromString(s)
		out = append(out, u...)
	}
	out = append(out, 0)
	return out
}

func splitNullSeparatedUTF16(buf []uint16) []string {
	var out []string
	start := 0
	for i := 0; i < len(buf); i++ {
		if buf[i] == 0 {
			if i == start {
				break
			}
			out = append(out, syscall.UTF16ToString(buf[start:i]))
			start = i + 1
		}
	}
	return out
}

func openURLWindows(rawURL string) error {
	rawURL = strings.TrimSpace(rawURL)
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" && scheme != "mailto" {
		return fmt.Errorf("unsupported URL scheme %q", parsed.Scheme)
	}
	verb := utf16Ptr("open")
	target := utf16Ptr(rawURL)
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, swShow)
	runtime.KeepAlive(verb)
	runtime.KeepAlive(target)
	if r <= 32 {
		return fmt.Errorf("ShellExecuteW failed with code %d", r)
	}
	return nil
}

func runCommandWindows(command, args string) error {
	command = strings.TrimSpace(command)
	args = strings.TrimSpace(args)
	if command == "" {
		return errors.New("empty command")
	}
	// If user put arguments inside the command box without separate args, split cleanly when not an existing file.
	if args == "" && !fileExistsOnDisk(command) && strings.Contains(command, " ") {
		parts := splitCommandLine(command)
		if len(parts) > 1 {
			command = parts[0]
			args = strings.Join(parts[1:], " ")
		}
	}
	verb := utf16Ptr("open")
	file := utf16Ptr(command)
	var params *uint16
	if args != "" {
		params = utf16Ptr(args)
	}
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), uintptr(unsafe.Pointer(params)), 0, swShow)
	runtime.KeepAlive(verb)
	runtime.KeepAlive(file)
	runtime.KeepAlive(params)
	if r <= 32 {
		return fmt.Errorf("failed to launch %q (code %d)", command, r)
	}
	return nil
}

func fileExistsOnDisk(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func splitCommandLine(s string) []string {
	var parts []string
	var cur strings.Builder
	inQuote := false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
		case r == ' ' && !inQuote:
			if cur.Len() > 0 {
				parts = append(parts, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	return parts
}

func revealInExplorer(path string) error {
	cmd := exec.Command("explorer.exe", path)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

func setStartWithWindows(enabled bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	absExe, err := filepath.Abs(exe)
	if err != nil {
		return err
	}
	subKey := utf16Ptr(`Software\Microsoft\Windows\CurrentVersion\Run`)
	valName := utf16Ptr("Scripted")
	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKey)), 0, keySetValue, uintptr(unsafe.Pointer(&hKey)))
	runtime.KeepAlive(subKey)
	if r != 0 {
		return fmt.Errorf("RegOpenKeyExW failed (%d)", r)
	}
	defer procRegCloseKey.Call(hKey)

	if !enabled {
		_, _, _ = procRegDeleteValueW.Call(hKey, uintptr(unsafe.Pointer(valName)))
		runtime.KeepAlive(valName)
		return nil
	}
	cmdVal := fmt.Sprintf(`"%s" --minimized`, absExe)
	u, err := syscall.UTF16FromString(cmdVal)
	if err != nil {
		return err
	}
	r, _, _ = procRegSetValueExW.Call(hKey, uintptr(unsafe.Pointer(valName)), 0, regSZ, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)*2))
	runtime.KeepAlive(valName)
	runtime.KeepAlive(u)
	if r != 0 {
		return fmt.Errorf("RegSetValueExW failed (%d)", r)
	}
	return nil
}

func isWindowsDarkMode() bool {
	subKey := utf16Ptr(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`)
	valName := utf16Ptr("AppsUseLightTheme")
	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKey)), 0, keyQueryValue, uintptr(unsafe.Pointer(&hKey)))
	runtime.KeepAlive(subKey)
	if r != 0 {
		return true
	}
	defer procRegCloseKey.Call(hKey)

	var val uint32 = 1
	var typ uint32
	size := uint32(unsafe.Sizeof(val))
	r, _, _ = procRegQueryValueExW.Call(hKey, uintptr(unsafe.Pointer(valName)), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&val)), uintptr(unsafe.Pointer(&size)))
	runtime.KeepAlive(valName)
	if r != 0 || typ != regDword {
		return true
	}
	return val == 0
}

// protectSecret encrypts bytes with Windows DPAPI (current user scope).
func protectSecret(plain []byte) ([]byte, error) {
	if len(plain) == 0 {
		return []byte{}, nil
	}
	in := dataBlob{cbData: uint32(len(plain)), pbData: &plain[0]}
	var out dataBlob
	r, _, err := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(&in)),
		0, 0, 0, 0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(plain)
	if r == 0 {
		return nil, fmt.Errorf("CryptProtectData failed: %w", err)
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	res := make([]byte, out.cbData)
	copy(res, unsafe.Slice(out.pbData, out.cbData))
	return res, nil
}

// unprotectSecret decrypts Windows DPAPI-protected bytes.
func unprotectSecret(cipher []byte) ([]byte, error) {
	if len(cipher) == 0 {
		return []byte{}, nil
	}
	in := dataBlob{cbData: uint32(len(cipher)), pbData: &cipher[0]}
	var out dataBlob
	r, _, err := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(&in)),
		0, 0, 0, 0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(cipher)
	if r == 0 {
		return nil, fmt.Errorf("CryptUnprotectData failed: %w", err)
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	res := make([]byte, out.cbData)
	copy(res, unsafe.Slice(out.pbData, out.cbData))
	return res, nil
}

// getClipboardText reads CF_UNICODETEXT from the Windows clipboard.
func getClipboardText() string {
	r, _, _ := procOpenClipboard.Call(0)
	if r == 0 {
		return ""
	}
	defer procCloseClipboard.Call()

	hData, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if hData == 0 {
		return ""
	}
	ptr, _, _ := procGlobalLock.Call(hData)
	if ptr == 0 {
		return ""
	}
	defer procGlobalUnlock.Call(hData)

	// Read null-terminated UTF-16 string up to a generous 1M code units cap.
	u16 := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), 1<<20)
	n := 0
	for n < len(u16) && u16[n] != 0 {
		n++
	}
	return syscall.UTF16ToString(u16[:n])
}

// setClipboardText writes text as CF_UNICODETEXT to the Windows clipboard.
func setClipboardText(text string) error {
	u, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}
	byteLen := uintptr(len(u) * 2)

	r, _, err := procOpenClipboard.Call(0)
	if r == 0 {
		return fmt.Errorf("OpenClipboard failed: %w", err)
	}
	defer procCloseClipboard.Call()

	_, _, _ = procEmptyClipboard.Call()

	hMem, _, err := procGlobalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return fmt.Errorf("GlobalAlloc failed: %w", err)
	}
	ptr, _, err := procGlobalLock.Call(hMem)
	if ptr == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return fmt.Errorf("GlobalLock failed: %w", err)
	}
	dst := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(u))
	copy(dst, u)
	_, _, _ = procGlobalUnlock.Call(hMem)

	setRes, _, err := procSetClipboardData.Call(cfUnicodeText, hMem)
	if setRes == 0 {
		// Windows only takes ownership if SetClipboardData succeeds.
		_, _, _ = procGlobalFree.Call(hMem)
		return fmt.Errorf("SetClipboardData failed: %w", err)
	}
	return nil
}
