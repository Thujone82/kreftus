package main

import (
	"strings"
	"sync"
	"time"
)

const (
	minAutoRefreshDelay = 15 * time.Second
	maxAutoRefreshDelay = 24 * time.Hour
	minIntervalDelay    = 10 * time.Second
)

// RefreshScheduler schedules periodic background refreshes for all visible widgets.
type RefreshScheduler struct {
	mu      sync.Mutex
	due     map[string]time.Time
	wakeCh  chan struct{}
	stopCh  chan struct{}
	stopped bool
	onFire  func(widgetID string)
}

// NewRefreshScheduler creates a scheduler that invokes onFire(id) whenever a widget is due.
func NewRefreshScheduler(onFire func(widgetID string)) *RefreshScheduler {
	return &RefreshScheduler{
		due:    make(map[string]time.Time),
		wakeCh: make(chan struct{}, 1),
		stopCh: make(chan struct{}),
		onFire: onFire,
	}
}

// ComputeNextRefresh determines the next refresh time for a widget based on its config
// and an optional refreshAfterDate returned by the script.
func ComputeNextRefresh(w WidgetConfig, now time.Time, refreshAfter *time.Time, defaultSec int) *time.Time {
	return computeNextRefreshWithMode(w.Visible, w.RefreshMode, w.RefreshSeconds, now, refreshAfter, defaultSec)
}

// ComputeNextCardRefresh determines the next refresh time for an individual Smart Stack card.
func ComputeNextCardRefresh(w WidgetConfig, item StackItem, now time.Time, refreshAfter *time.Time, defaultSec int) *time.Time {
	return computeNextRefreshWithMode(w.Visible && item.Enabled, item.RefreshMode, item.RefreshSeconds, now, refreshAfter, defaultSec)
}

func computeNextRefreshWithMode(visible bool, mode string, fallbackSec int, now time.Time, refreshAfter *time.Time, defaultSec int) *time.Time {
	if !visible || mode == "manual" {
		return nil
	}
	if fallbackSec <= 0 {
		fallbackSec = defaultSec
	}
	if fallbackSec <= 0 {
		fallbackSec = 600
	}

	if mode == "interval" {
		d := time.Duration(fallbackSec) * time.Second
		if d < minIntervalDelay {
			d = minIntervalDelay
		}
		t := now.Add(d)
		return &t
	}

	// "auto": honor script refreshAfterDate when present and valid, else fallback interval.
	if refreshAfter != nil {
		d := refreshAfter.Sub(now)
		if d < minAutoRefreshDelay {
			d = minAutoRefreshDelay
		}
		if d > maxAutoRefreshDelay {
			d = maxAutoRefreshDelay
		}
		t := now.Add(d)
		return &t
	}
	d := time.Duration(fallbackSec) * time.Second
	if d < minAutoRefreshDelay {
		d = minAutoRefreshDelay
	}
	t := now.Add(d)
	return &t
}

// Schedule sets or clears the next refresh time for a widget or card key.
func (s *RefreshScheduler) Schedule(widgetID string, next *time.Time) {
	s.mu.Lock()
	if next == nil {
		delete(s.due, widgetID)
	} else {
		s.due[widgetID] = *next
	}
	s.mu.Unlock()
	s.wake()
}

// Remove cancels any pending refresh for a widget key.
func (s *RefreshScheduler) Remove(widgetID string) {
	s.Schedule(widgetID, nil)
}

// RemovePrefix cancels the widget's key as well as all card keys ("<id>:<itemId>").
func (s *RefreshScheduler) RemovePrefix(prefix string) {
	if prefix == "" {
		return
	}
	s.mu.Lock()
	delete(s.due, prefix)
	sub := prefix + ":"
	for k := range s.due {
		if strings.HasPrefix(k, sub) {
			delete(s.due, k)
		}
	}
	s.mu.Unlock()
	s.wake()
}

func (s *RefreshScheduler) wake() {
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
}

// Start launches the scheduler loop in a goroutine.
func (s *RefreshScheduler) Start() {
	go s.loop()
}

// Stop halts the scheduler loop cleanly.
func (s *RefreshScheduler) Stop() {
	s.mu.Lock()
	if !s.stopped {
		s.stopped = true
		close(s.stopCh)
	}
	s.mu.Unlock()
}

func (s *RefreshScheduler) loop() {
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()

	for {
		now := time.Now()
		var fireIDs []string
		var earliest time.Time

		s.mu.Lock()
		for id, t := range s.due {
			if !t.After(now) {
				fireIDs = append(fireIDs, id)
				delete(s.due, id)
			} else if earliest.IsZero() || t.Before(earliest) {
				earliest = t
			}
		}
		s.mu.Unlock()

		for _, id := range fireIDs {
			if s.onFire != nil {
				s.onFire(id)
			}
		}

		wait := time.Hour
		if !earliest.IsZero() {
			wait = time.Until(earliest)
			if wait < 250*time.Millisecond {
				wait = 250 * time.Millisecond
			}
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(wait)

		select {
		case <-s.stopCh:
			return
		case <-s.wakeCh:
		case <-timer.C:
		}
	}
}
