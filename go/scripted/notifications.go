package main

import (
	"sort"
	"sync"
	"time"
)

// ScriptNotification represents a local notification scheduled by a Scriptable script or system update check.
type ScriptNotification struct {
	ID        string     `json:"id"`
	WidgetID  string     `json:"widgetId,omitempty"`
	Title     string     `json:"title"`
	Subtitle  string     `json:"subtitle,omitempty"`
	Body      string     `json:"body"`
	OpenURL   string     `json:"openUrl,omitempty"`
	TriggerAt *time.Time `json:"triggerAt,omitempty"`
}

type pendingNotification struct {
	notif ScriptNotification
	timer *time.Timer
}

// NotificationManager tracks pending delayed Scriptable notifications and dispatches them on schedule.
type NotificationManager struct {
	mu        sync.Mutex
	pending   map[string]*pendingNotification
	stopped   bool
	onDeliver func(ScriptNotification)
}

// NewNotificationManager creates a NotificationManager that invokes onDeliver when a notification fires.
func NewNotificationManager(onDeliver func(ScriptNotification)) *NotificationManager {
	return &NotificationManager{
		pending:   make(map[string]*pendingNotification),
		onDeliver: onDeliver,
	}
}

// Schedule delivers a notification immediately if TriggerAt is nil/past, otherwise schedules it.
func (nm *NotificationManager) Schedule(n ScriptNotification) ScriptNotification {
	if n.ID == "" {
		n.ID = newID()
	}

	nm.mu.Lock()
	if nm.stopped {
		nm.mu.Unlock()
		return n
	}
	if prev, ok := nm.pending[n.ID]; ok {
		if prev.timer != nil {
			prev.timer.Stop()
		}
		delete(nm.pending, n.ID)
	}

	now := time.Now()
	if n.TriggerAt == nil || !n.TriggerAt.After(now) {
		cb := nm.onDeliver
		nm.mu.Unlock()
		if cb != nil {
			go cb(n)
		}
		return n
	}

	delay := n.TriggerAt.Sub(now)
	id := n.ID
	entry := &pendingNotification{notif: n}
	entry.timer = time.AfterFunc(delay, func() {
		nm.mu.Lock()
		cur, ok := nm.pending[id]
		if !ok || cur != entry || nm.stopped {
			nm.mu.Unlock()
			return
		}
		delete(nm.pending, id)
		cb := nm.onDeliver
		nm.mu.Unlock()
		if cb != nil {
			cb(entry.notif)
		}
	})
	nm.pending[id] = entry
	nm.mu.Unlock()
	return n
}

// Remove cancels a pending notification by ID.
func (nm *NotificationManager) Remove(id string) {
	nm.mu.Lock()
	if entry, ok := nm.pending[id]; ok {
		if entry.timer != nil {
			entry.timer.Stop()
		}
		delete(nm.pending, id)
	}
	nm.mu.Unlock()
}

// RemoveAllPending cancels all scheduled notifications.
func (nm *NotificationManager) RemoveAllPending() {
	nm.mu.Lock()
	for id, entry := range nm.pending {
		if entry.timer != nil {
			entry.timer.Stop()
		}
		delete(nm.pending, id)
	}
	nm.mu.Unlock()
}

// Pending returns a snapshot of currently scheduled notifications ordered by trigger time.
func (nm *NotificationManager) Pending() []ScriptNotification {
	nm.mu.Lock()
	out := make([]ScriptNotification, 0, len(nm.pending))
	for _, entry := range nm.pending {
		out = append(out, entry.notif)
	}
	nm.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].TriggerAt == nil {
			return true
		}
		if out[j].TriggerAt == nil {
			return false
		}
		return out[i].TriggerAt.Before(*out[j].TriggerAt)
	})
	return out
}

// Stop halts the manager and cancels all pending timers.
func (nm *NotificationManager) Stop() {
	nm.mu.Lock()
	nm.stopped = true
	for id, entry := range nm.pending {
		if entry.timer != nil {
			entry.timer.Stop()
		}
		delete(nm.pending, id)
	}
	nm.mu.Unlock()
}
