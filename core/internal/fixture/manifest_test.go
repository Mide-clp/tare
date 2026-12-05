package fixture

import (
	"testing"
	"time"
)

// Replay reads as far back as the recording did: to review_from when the set
// has it, else the report's own window (sets made before 5 Dec).
func TestManifestReviewWindow(t *testing.T) {
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	m := Manifest{Now: now, WindowFrom: now.AddDate(0, 0, -30), WindowTo: now}
	if got := m.ReviewWindow(); got != 30*24*time.Hour {
		t.Fatalf("no review_from: %v, want the 30-day window", got)
	}
	rf := now.AddDate(0, 0, -180)
	m.ReviewFrom = &rf
	if got := m.ReviewWindow(); got != 180*24*time.Hour {
		t.Fatalf("review_from 180 days back: %v", got)
	}
	inside := now.AddDate(0, 0, -10)
	m.ReviewFrom = &inside
	if got := m.ReviewWindow(); got != 30*24*time.Hour {
		t.Fatalf("review_from inside the window: %v, want the window", got)
	}
}
