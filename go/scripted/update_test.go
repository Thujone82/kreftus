package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEvaluateUpdateStatus(t *testing.T) {
	if got := evaluateUpdateStatus("dev", "", "abc123456789", nil, ""); got != "dev" {
		t.Fatalf("expected dev, got %q", got)
	}
	if got := evaluateUpdateStatus("", "", "abc123456789", nil, ""); got != "dev" {
		t.Fatalf("expected dev for empty commit, got %q", got)
	}
	if got := evaluateUpdateStatus("abc1234567890", "", "ABC1234567890", nil, ""); got != "up_to_date" {
		t.Fatalf("expected up_to_date for exact match, got %q", got)
	}
	if got := evaluateUpdateStatus("abc1234", "", "abc1234567890", nil, ""); got != "up_to_date" {
		t.Fatalf("expected up_to_date for short prefix match, got %q", got)
	}
	if got := evaluateUpdateStatus("parent1111111", "", "child2222222", []string{"parent1111111"}, ""); got != "up_to_date" {
		t.Fatalf("expected up_to_date when buildCommit matches remote parent, got %q", got)
	}
	if got := evaluateUpdateStatus("old1111111", "", "new2222222", []string{"mid3333333"}, ""); got != "update_available" {
		t.Fatalf("expected update_available, got %q", got)
	}
}

func TestCheckForUpdatesHTTP(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/vnd.github+json" {
			t.Errorf("unexpected Accept header: %q", r.Header.Get("Accept"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{
			"sha": "f573c0212730c026dd27f1e0332ce648d3470411",
			"commit": {
				"message": "Add drag-resizable preview areas\n\nExtra details",
				"author": { "date": "2026-12-06T16:32:19Z" }
			},
			"parents": [{ "sha": "19e6cb5f25987338bfc38c2f445e67b36adee5f6" }]
		}]`))
	}))
	defer ts.Close()

	origCommit := buildCommit
	defer func() { buildCommit = origCommit }()

	buildCommit = "0000000000000000"
	res := checkForUpdates(ts.URL)
	if res.Status != "update_available" {
		t.Fatalf("expected update_available, got %+v", res)
	}
	if res.LatestMessage != "Add drag-resizable preview areas" {
		t.Fatalf("expected first line of commit message, got %q", res.LatestMessage)
	}
	if res.DownloadURL == "" || res.ProjectURL == "" {
		t.Fatalf("expected DownloadURL and ProjectURL to be populated: %+v", res)
	}

	buildCommit = "f573c0212730c026dd27f1e0332ce648d3470411"
	res2 := checkForUpdates(ts.URL)
	if res2.Status != "up_to_date" {
		t.Fatalf("expected up_to_date, got %+v", res2)
	}

	// Non-200 error handling
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rate limited", http.StatusForbidden)
	}))
	defer errSrv.Close()
	resErr := checkForUpdates(errSrv.URL)
	if resErr.Status != "error" || resErr.Error == "" {
		t.Fatalf("expected error status on HTTP 403, got %+v", resErr)
	}
}
