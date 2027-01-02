package main

import (
	"sync"
	"testing"
	"time"
)

func TestNotificationManagerImmediateAndScheduled(t *testing.T) {
	var mu sync.Mutex
	var got []ScriptNotification
	nm := NewNotificationManager(func(n ScriptNotification) {
		mu.Lock()
		got = append(got, n)
		mu.Unlock()
	})
	defer nm.Stop()

	// Immediate notification
	n1 := nm.Schedule(ScriptNotification{Title: "Now", Body: "Immediate"})
	if n1.ID == "" {
		t.Fatal("expected generated notification ID")
	}
	time.Sleep(40 * time.Millisecond)
	mu.Lock()
	if len(got) != 1 || got[0].Title != "Now" {
		mu.Unlock()
		t.Fatalf("expected immediate notification delivered, got %+v", got)
	}
	mu.Unlock()

	// Delayed notification + cancel
	future := time.Now().Add(2 * time.Second)
	n2 := nm.Schedule(ScriptNotification{ID: "cancel-me", Title: "Later", TriggerAt: &future})
	if len(nm.Pending()) != 1 || nm.Pending()[0].ID != n2.ID {
		t.Fatalf("expected 1 pending notification, got %+v", nm.Pending())
	}
	nm.Remove("cancel-me")
	if len(nm.Pending()) != 0 {
		t.Fatalf("expected 0 pending after Remove, got %+v", nm.Pending())
	}

	// Short delayed notification actually fires
	soon := time.Now().Add(40 * time.Millisecond)
	nm.Schedule(ScriptNotification{ID: "soon", Title: "Soon", Body: "Fired", TriggerAt: &soon})
	time.Sleep(120 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || got[1].ID != "soon" {
		t.Fatalf("expected delayed notification fired, got %+v", got)
	}

	// RemoveAllPending clears multiple
	f2 := time.Now().Add(5 * time.Second)
	nm.Schedule(ScriptNotification{ID: "a", TriggerAt: &f2})
	nm.Schedule(ScriptNotification{ID: "b", TriggerAt: &f2})
	if len(nm.Pending()) != 2 {
		t.Fatalf("expected 2 pending, got %d", len(nm.Pending()))
	}
	nm.RemoveAllPending()
	if len(nm.Pending()) != 0 {
		t.Fatalf("expected 0 pending after RemoveAllPending, got %d", len(nm.Pending()))
	}
}
