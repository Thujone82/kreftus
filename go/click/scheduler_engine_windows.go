//go:build windows

package main

import (
	"fmt"
	"time"
)

func (a *application) wakeScheduler() {
	a.applyKeepAwake()
	select {
	case a.schedWake <- struct{}{}:
	default:
	}
}

func (a *application) schedulerLoop() {
	for {
		waitDur := a.nextScheduleSleepDuration()
		var timer *time.Timer
		var timerCh <-chan time.Time
		if waitDur >= 0 {
			timer = time.NewTimer(waitDur)
			timerCh = timer.C
		}
		select {
		case <-a.schedStop:
			if timer != nil {
				timer.Stop()
			}
			return
		case <-a.schedWake:
			if timer != nil {
				timer.Stop()
			}
		case <-timerCh:
			postMessage(a.msgHwnd, wmAppScheduleFire, 0, 0)
		}
	}
}

func timePtrEqual(a, b *time.Time) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return a.Equal(*b)
}

func (a *application) nextScheduleSleepDuration() time.Duration {
	now := time.Now()
	var earliest *time.Time
	err := a.store.UpdateSchedules(func(schedules []Schedule) ([]Schedule, bool) {
		changed := false
		for i := range schedules {
			sc := &schedules[i]
			if !sc.Enabled {
				if sc.NextRun != nil {
					sc.NextRun = nil
					changed = true
				}
				continue
			}
			if sc.NextRun == nil {
				next := ComputeNextRun(*sc, now)
				if !timePtrEqual(sc.NextRun, next) {
					sc.NextRun = next
					changed = true
				}
			}
			if sc.NextRun != nil {
				if earliest == nil || sc.NextRun.Before(*earliest) {
					t := *sc.NextRun
					earliest = &t
				}
			}
		}
		return schedules, changed
	})
	if err != nil {
		a.pushToast("error", "Failed to update schedules: "+err.Error())
	}
	if earliest == nil {
		return -1
	}
	d := time.Until(*earliest)
	if d < 0 {
		return 50 * time.Millisecond
	}
	return d
}

func (a *application) onSchedulerCheckDue() {
	now := time.Now()
	var due []Schedule
	var missedHist []HistoryEntry

	err := a.store.UpdateSchedules(func(schedules []Schedule) ([]Schedule, bool) {
		changed := false
		for i := range schedules {
			sc := &schedules[i]
			if !sc.Enabled || sc.NextRun == nil {
				continue
			}
			if !sc.NextRun.After(now) {
				// If it's more than 45 seconds late (e.g. after PC sleep) and policy is Skip, log missed and advance.
				if now.Sub(*sc.NextRun) > 45*time.Second && sc.Missed == MissedSkip {
					sc.LastResult = "missed"
					sc.NextRun = ComputeNextRun(*sc, now)
					if sc.NextRun == nil {
						sc.Enabled = false
					}
					changed = true
					m, _ := a.store.GetMacro(sc.MacroID)
					missedHist = append(missedHist, HistoryEntry{
						Time:       now,
						MacroID:    sc.MacroID,
						MacroName:  m.Name,
						ScheduleID: sc.ID,
						SchedName:  sc.Name,
						Trigger:    "schedule",
						Result:     "missed",
						Detail:     "Missed while system was asleep or busy",
					})
					continue
				}
				due = append(due, *sc)
				// Advance NextRun tentatively as if this run already fired so RepeatNone + MissedRunOnceASAP
				// cannot double-fire during the pre-run warning countdown.
				sim := *sc
				t := now
				sim.LastRun = &t
				sim.RunCount++
				sc.NextRun = ComputeNextRun(sim, now.Add(time.Second))
				changed = true
			}
		}
		return schedules, changed
	})
	if err != nil {
		a.pushToast("error", "Failed to update schedules: "+err.Error())
	}

	for _, entry := range missedHist {
		if err := a.store.AppendHistory(entry); err != nil {
			a.pushToast("error", "Failed to save history: "+err.Error())
		}
	}

	for _, sc := range due {
		a.triggerScheduledMacro(sc)
	}
	a.wakeScheduler()
	a.pushState()
}

func (a *application) triggerScheduledMacro(sc Schedule) {
	m, ok := a.store.GetMacro(sc.MacroID)
	if !ok || len(m.Steps) == 0 {
		a.finalizeScheduleRun(sc.ID, "skipped")
		return
	}

	a.mu.Lock()
	curState := a.state
	a.mu.Unlock()

	// Never interrupt an active user recording
	if curState == stateRecording {
		if err := a.store.AppendHistory(HistoryEntry{
			Time:       time.Now(),
			MacroID:    m.ID,
			MacroName:  m.Name,
			ScheduleID: sc.ID,
			SchedName:  sc.Name,
			Trigger:    "schedule",
			Result:     "skipped",
			Detail:     "Skipped because recording was active",
		}); err != nil {
			a.pushToast("error", "Failed to save history: "+err.Error())
		}
		a.finalizeScheduleRun(sc.ID, "skipped")
		return
	}
	// Check locked desktop
	if !isDesktopUnlocked() {
		if err := a.store.AppendHistory(HistoryEntry{
			Time:       time.Now(),
			MacroID:    m.ID,
			MacroName:  m.Name,
			ScheduleID: sc.ID,
			SchedName:  sc.Name,
			Trigger:    "schedule",
			Result:     "skipped",
			Detail:     "Skipped because workstation was locked",
		}); err != nil {
			a.pushToast("error", "Failed to save history: "+err.Error())
		}
		a.finalizeScheduleRun(sc.ID, "skipped")
		return
	}
	// Check overlap with another playing/countdown macro
	if curState != stateIdle {
		if sc.Overlap == OverlapQueue {
			a.mu.Lock()
			a.runQueue = append(a.runQueue, queuedRun{sched: sc})
			a.mu.Unlock()
			a.pushToast("info", fmt.Sprintf("Queued scheduled run: %s", sc.Name))
		} else {
			if err := a.store.AppendHistory(HistoryEntry{
				Time:       time.Now(),
				MacroID:    m.ID,
				MacroName:  m.Name,
				ScheduleID: sc.ID,
				SchedName:  sc.Name,
				Trigger:    "schedule",
				Result:     "skipped",
				Detail:     "Skipped due to overlap with active playback",
			}); err != nil {
				a.pushToast("error", "Failed to save history: "+err.Error())
			}
			a.finalizeScheduleRun(sc.ID, "skipped")
		}
		return
	}

	scCopy := sc
	a.mu.Lock()
	a.activeSchedule = &scCopy
	a.activeMacroID = m.ID
	a.playFromStep = 0
	a.mu.Unlock()

	warnSecs := a.store.GetSettings().ScheduleWarnSecs
	if warnSecs < 0 {
		warnSecs = 0
	}
	if warnSecs == 0 {
		a.beginPlayback()
		return
	}
	a.mu.Lock()
	a.state = stateCountdown
	a.countdownDeadline = time.Now().Add(time.Duration(warnSecs) * time.Second)
	a.mu.Unlock()
	a.tray.showBalloon("Scheduled Macro Starting", fmt.Sprintf("%s will play in %ds (press Abort hotkey to cancel).", sc.Name, warnSecs))
	procSetTimer.Call(a.msgHwnd, timerCountdown, 100, 0)
	a.pushState()
}

func (a *application) finalizeScheduleRun(schedID string, result string) {
	now := time.Now()
	err := a.store.UpdateSchedules(func(schedules []Schedule) ([]Schedule, bool) {
		changed := false
		for i := range schedules {
			sc := &schedules[i]
			if sc.ID != schedID {
				continue
			}
			sc.LastRun = &now
			sc.LastResult = result
			if result == "done" {
				sc.RunCount++
			}
			sc.NextRun = ComputeNextRun(*sc, now.Add(time.Second))
			if sc.NextRun == nil {
				sc.Enabled = false
			}
			changed = true
		}
		return schedules, changed
	})
	if err != nil {
		a.pushToast("error", "Failed to update schedules: "+err.Error())
	}
	a.wakeScheduler()
}
