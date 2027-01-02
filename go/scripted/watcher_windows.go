//go:build windows

package main

import (
	"os"
	"runtime"
	"sort"
	"strings"
	"time"
	"unsafe"
)

const (
	fileNotifyChangeFileName  = 0x00000001
	fileNotifyChangeSize      = 0x00000008
	fileNotifyChangeLastWrite = 0x00000010

	waitObject0 = 0
	waitTimeout = 0x00000102
)

type scriptFileMeta struct {
	size    int64
	modNano int64
}

func snapshotJSDir(dir string) map[string]scriptFileMeta {
	out := make(map[string]scriptFileMeta)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".js") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out[e.Name()] = scriptFileMeta{
			size:    info.Size(),
			modNano: info.ModTime().UnixNano(),
		}
	}
	return out
}

func diffJSDirSnapshots(prev, curr map[string]scriptFileMeta) []string {
	var changed []string
	for name, curMeta := range curr {
		if oldMeta, ok := prev[name]; !ok || oldMeta.size != curMeta.size || oldMeta.modNano != curMeta.modNano {
			changed = append(changed, name)
		}
	}
	for name := range prev {
		if _, ok := curr[name]; !ok {
			changed = append(changed, name)
		}
	}
	sort.Strings(changed)
	return changed
}

// startScriptsWatcher watches dir for .js script additions, edits, and deletions using
// Win32 FindFirstChangeNotificationW with a 300 ms debounce window.
func startScriptsWatcher(dir string, onChanged func(changedNames []string)) func() {
	stopEvent, _, _ := procCreateEventW.Call(0, 1, 0, 0)
	if stopEvent == 0 {
		return func() {}
	}

	dirPtr := utf16Ptr(dir)
	flags := uintptr(fileNotifyChangeFileName | fileNotifyChangeSize | fileNotifyChangeLastWrite)
	notifyHandle, _, _ := procFindFirstChangeNotificationW.Call(uintptr(unsafe.Pointer(dirPtr)), 0, flags)
	runtime.KeepAlive(dirPtr)
	if notifyHandle == 0 || notifyHandle == ^uintptr(0) {
		_, _, _ = procCloseHandle.Call(stopEvent)
		return func() {}
	}

	prevSnap := snapshotJSDir(dir)

	go func() {
		defer procCloseHandle.Call(stopEvent)
		defer procFindCloseChangeNotification.Call(notifyHandle)

		handles := [2]uintptr{stopEvent, notifyHandle}
		for {
			r, _, _ := procWaitForMultipleObjects.Call(2, uintptr(unsafe.Pointer(&handles[0])), 0, 0xFFFFFFFF)
			if r == waitObject0 {
				return
			}
			if r != waitObject0+1 {
				return
			}

			// Re-arm and debounce bursts of writes (e.g. editor save + temp rename).
			_, _, _ = procFindNextChangeNotification.Call(notifyHandle)
			deadline := time.Now().Add(300 * time.Millisecond)
			for {
				rem := time.Until(deadline)
				if rem <= 0 {
					break
				}
				ms := uint32(rem.Milliseconds())
				if ms == 0 {
					ms = 1
				}
				r2, _, _ := procWaitForMultipleObjects.Call(2, uintptr(unsafe.Pointer(&handles[0])), 0, uintptr(ms))
				if r2 == waitObject0 {
					return
				}
				if r2 == waitObject0+1 {
					_, _, _ = procFindNextChangeNotification.Call(notifyHandle)
					deadline = time.Now().Add(150 * time.Millisecond)
					continue
				}
				if r2 == waitTimeout {
					break
				}
				break
			}

			currSnap := snapshotJSDir(dir)
			changed := diffJSDirSnapshots(prevSnap, currSnap)
			prevSnap = currSnap
			if len(changed) > 0 && onChanged != nil {
				onChanged(changed)
			}
		}
	}()

	return func() {
		_, _, _ = procSetEvent.Call(stopEvent)
	}
}
