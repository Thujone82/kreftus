//go:build windows

package main

import (
	"errors"
	"fmt"
	"time"
)

func (a *application) toggleRecord(byHotkey bool) {
	a.mu.Lock()
	st := a.state
	a.mu.Unlock()

	if st == stateRecording {
		a.stopRecord(false, byHotkey)
		return
	}
	if st != stateIdle {
		return
	}
	cfg := a.store.GetSettings()
	if err := a.rec.startWithOptions(a.hwnd, cfg.RecordMouse, cfg.RecordKeyboard); err != nil {
		a.pushToast("error", err.Error())
		return
	}
	a.mu.Lock()
	a.note = ""
	a.state = stateRecording
	a.mu.Unlock()
	procSetTimer.Call(a.msgHwnd, timerRecord, 200, 0)
	a.pushState()
}

func (a *application) stopRecord(limited bool, byHotkey bool) {
	a.mu.Lock()
	if a.state != stateRecording {
		a.mu.Unlock()
		return
	}
	appendTo := a.appendToMacroID
	a.appendToMacroID = ""
	a.mu.Unlock()

	raw := a.rec.stop()
	procKillTimer.Call(a.msgHwnd, timerRecord)
	cfg := a.store.GetSettings()
	if byHotkey {
		raw = TrimTrailingHotkey(raw, cfg.HotkeyRecord)
	}
	steps := BuildSteps(raw, DefaultBuildOptions(cfg.MergeTyping))

	var note string
	switch {
	case limited:
		note = "Stopped at limit"
	case len(steps) == 0:
		note = "Nothing recorded"
	default:
		note = fmt.Sprintf("Recorded %d steps", len(steps))
	}

	a.mu.Lock()
	a.state = stateIdle
	a.note = note
	a.mu.Unlock()

	if len(steps) > 0 {
		if appendTo != "" {
			if existing, ok := a.store.GetMacro(appendTo); ok {
				existing.Steps = append(existing.Steps, steps...)
				saved, err := a.store.UpsertMacro(existing)
				if err != nil {
					a.pushToast("error", "Failed to save macro: "+err.Error())
				} else {
					a.mu.Lock()
					a.activeMacroID = saved.ID
					a.mu.Unlock()
					a.pushToast("success", fmt.Sprintf("Appended %d steps to %s", len(steps), saved.Name))
				}
			}
		} else {
			macros, _, _, _ := a.store.Snapshot()
			name := NextMacroName(macros, time.Now())
			saved, err := a.store.UpsertMacro(Macro{
				Name:  name,
				Steps: steps,
				Speed: 1.0,
			})
			if err != nil {
				a.pushToast("error", "Failed to save macro: "+err.Error())
			} else {
				a.mu.Lock()
				a.activeMacroID = saved.ID
				a.mu.Unlock()
				a.pushToast("success", fmt.Sprintf("Saved %s (%d steps)", saved.Name, len(steps)))
			}
		}
	}
	a.pushState()
}

func (a *application) startCountdownWith(macroID string, delayStr string, fromStep int) {
	a.mu.Lock()
	st := a.state
	a.mu.Unlock()
	if st != stateIdle {
		return
	}
	m, ok := a.store.GetMacro(macroID)
	if !ok || len(m.Steps) == 0 {
		a.mu.Lock()
		a.note = "Select or record a macro with steps first"
		note := a.note
		a.mu.Unlock()
		a.pushToast("warn", note)
		a.pushState()
		return
	}
	if delayStr == "" {
		delayStr = a.store.GetSettings().DefaultCountdown
	}
	delay, err := parseDelay(delayStr)
	if err != nil {
		a.pushToast("error", err.Error())
		return
	}
	a.mu.Lock()
	a.activeMacroID = m.ID
	a.playFromStep = fromStep
	a.activeSchedule = nil
	a.mu.Unlock()
	if delay == 0 {
		a.beginPlayback()
		return
	}
	a.mu.Lock()
	a.note = ""
	a.state = stateCountdown
	a.countdownDeadline = time.Now().Add(delay)
	a.mu.Unlock()
	procSetTimer.Call(a.msgHwnd, timerCountdown, 100, 0)
	a.pushStatus()
}

func (a *application) onCountdownTick() {
	a.mu.Lock()
	if a.state != stateCountdown {
		a.mu.Unlock()
		return
	}
	remain := time.Until(a.countdownDeadline)
	a.mu.Unlock()
	if remain <= 0 {
		procKillTimer.Call(a.msgHwnd, timerCountdown)
		a.beginPlayback()
		return
	}
	a.pushStatus()
}

func (a *application) beginPlayback() {
	procKillTimer.Call(a.msgHwnd, timerCountdown)
	a.mu.Lock()
	macroID := a.activeMacroID
	fromStep := a.playFromStep
	activeSched := a.activeSchedule
	a.mu.Unlock()

	m, ok := a.store.GetMacro(macroID)
	if !ok || len(m.Steps) == 0 {
		a.mu.Lock()
		a.state = stateIdle
		a.note = "Record a macro first"
		a.mu.Unlock()
		a.pushState()
		return
	}

	startIdx := fromStep
	if startIdx < 0 || startIdx >= len(m.Steps) {
		startIdx = 0
	}
	steps := append([]Step(nil), m.Steps[startIdx:]...)
	speed := m.Speed
	if speed <= 0 {
		speed = 1.0
	}
	plays := 1
	var gap time.Duration
	if activeSched != nil {
		if activeSched.PlaysPerRun > 1 {
			plays = activeSched.PlaysPerRun
		}
		if activeSched.PlayGapMs > 0 {
			gap = time.Duration(activeSched.PlayGapMs) * time.Millisecond
		}
	}

	abort := make(chan struct{})
	a.playMu.Lock()
	a.playAbort = abort
	a.playMu.Unlock()

	a.mu.Lock()
	a.note = ""
	a.state = statePlaying
	a.mu.Unlock()
	a.playingStepIdx.Store(int32(startIdx))
	a.pushStatus()

	cfg := a.store.GetSettings()
	wasVisible, _, _ := procIsWindowVisible.Call(a.hwnd)
	if cfg.HideWhilePlaying && wasVisible != 0 {
		procShowWindow.Call(a.hwnd, swHide)
	}

	go func() {
		select {
		case <-abort:
			postMessage(a.msgHwnd, wmAppPlaybackDone, 1, uintptr(wasVisible))
			return
		case <-time.After(playbackSettle):
		}

		var err error
		totalBlocked := 0
		for p := 0; p < plays; p++ {
			var blocked int
			blocked, err = playSteps(steps, speed, abort, func(idx int) {
				a.playingStepIdx.Store(int32(startIdx + idx))
				a.pushStatus()
			})
			totalBlocked += blocked
			if err != nil {
				break
			}
			if p+1 < plays && gap > 0 {
				if !sleepAbort(gap, abort) {
					err = errAborted
					break
				}
			}
		}

		wp := uintptr(0)
		if errors.Is(err, errAborted) {
			wp |= 1
		}
		if totalBlocked > 0 {
			wp |= 2
		}
		postMessage(a.msgHwnd, wmAppPlaybackDone, wp, uintptr(wasVisible))
	}()
}

func (a *application) onPlaybackDone(aborted, blocked, wasVisible bool) {
	a.playMu.Lock()
	a.playAbort = nil
	a.playMu.Unlock()
	a.playingStepIdx.Store(-1)

	cfg := a.store.GetSettings()
	if cfg.HideWhilePlaying && wasVisible {
		a.showMainWindow()
	}

	a.mu.Lock()
	if a.state != statePlaying {
		a.mu.Unlock()
		return
	}
	a.state = stateIdle
	macroID := a.activeMacroID
	schedPtr := a.activeSchedule
	a.activeSchedule = nil
	res := "done"
	if aborted {
		a.note = "Aborted"
		res = "aborted"
	} else {
		a.note = "Playback finished"
	}
	a.mu.Unlock()

	m, _ := a.store.GetMacro(macroID)
	trig := "manual"
	schedID := ""
	schedName := ""
	if schedPtr != nil {
		trig = "schedule"
		schedID = schedPtr.ID
		schedName = schedPtr.Name
		a.finalizeScheduleRun(schedID, res)
	}
	detail := ""
	if blocked {
		detail = "Some input was blocked (target window may be elevated/Admin)"
		a.pushToast("warn", detail)
	}
	if err := a.store.AppendHistory(HistoryEntry{
		Time:       time.Now(),
		MacroID:    m.ID,
		MacroName:  m.Name,
		ScheduleID: schedID,
		SchedName:  schedName,
		Trigger:    trig,
		Result:     res,
		Detail:     detail,
	}); err != nil {
		a.pushToast("error", "Failed to save history: "+err.Error())
	}

	a.pushState()

	// If another scheduled run was queued while we were playing, start it now.
	a.mu.Lock()
	var nextRun *queuedRun
	if len(a.runQueue) > 0 {
		q := a.runQueue[0]
		a.runQueue = a.runQueue[1:]
		nextRun = &q
	}
	a.mu.Unlock()
	if nextRun != nil {
		a.triggerScheduledMacro(nextRun.sched)
	}
}

func (a *application) abort() {
	a.mu.Lock()
	st := a.state
	a.mu.Unlock()

	switch st {
	case stateCountdown:
		procKillTimer.Call(a.msgHwnd, timerCountdown)
		a.mu.Lock()
		a.state = stateIdle
		a.note = "Aborted"
		schedPtr := a.activeSchedule
		a.activeSchedule = nil
		a.mu.Unlock()
		if schedPtr != nil {
			m, _ := a.store.GetMacro(schedPtr.MacroID)
			if err := a.store.AppendHistory(HistoryEntry{
				Time:       time.Now(),
				MacroID:    m.ID,
				MacroName:  m.Name,
				ScheduleID: schedPtr.ID,
				SchedName:  schedPtr.Name,
				Trigger:    "schedule",
				Result:     "aborted",
				Detail:     "Cancelled during pre-run countdown",
			}); err != nil {
				a.pushToast("error", "Failed to save history: "+err.Error())
			}
			a.finalizeScheduleRun(schedPtr.ID, "aborted")
		}
		a.pushState()
	case statePlaying:
		a.requestAbort()
		a.mu.Lock()
		a.note = "Aborting"
		a.mu.Unlock()
		a.pushStatus()
	}
}

func (a *application) requestAbort() {
	a.playMu.Lock()
	defer a.playMu.Unlock()
	if a.playAbort == nil {
		return
	}
	select {
	case <-a.playAbort:
	default:
		close(a.playAbort)
	}
}

func (a *application) statusText() string {
	a.mu.Lock()
	st := a.state
	note := a.note
	deadline := a.countdownDeadline
	schedPtr := a.activeSchedule
	a.mu.Unlock()

	switch st {
	case stateRecording:
		n, _, elapsed, _ := a.rec.snapshot()
		return fmt.Sprintf("Recording · %d events · %s", n, formatLength(elapsed))
	case stateCountdown:
		remain := time.Until(deadline)
		if remain < 0 {
			remain = 0
		}
		if schedPtr != nil {
			return fmt.Sprintf("Scheduled: %s in %s", schedPtr.Name, formatRemain(remain))
		}
		return "Starting in " + formatRemain(remain)
	case statePlaying:
		if note != "" {
			return note
		}
		return "Playing macro…"
	default:
		macros, schedules, _, _ := a.store.Snapshot()
		activeSched := 0
		for _, sc := range schedules {
			if sc.Enabled {
				activeSched++
			}
		}
		base := fmt.Sprintf("Ready · %d macros · %d schedules active", len(macros), activeSched)
		if note != "" {
			return note + " · " + base
		}
		return base
	}
}

func formatLength(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	return fmt.Sprintf("%.1fs", d.Seconds())
}

func formatRemain(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	d = d.Round(time.Second)
	h := d / time.Hour
	d -= h * time.Hour
	m := d / time.Minute
	d -= m * time.Minute
	s := d / time.Second
	switch {
	case h > 0:
		return fmt.Sprintf("%dh%dm%ds", h, m, s)
	default:
		return fmt.Sprintf("%dm%ds", m, s)
	}
}
