package sources

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/callctx"
)

func TestCeilingStopsAtTheDailyCountAndResetsAtMidnightUTC(t *testing.T) {
	now := time.Date(2026, 12, 5, 23, 59, 0, 0, time.UTC)
	c := &Ceiling{Source: CoinGecko, Daily: 3, Now: func() time.Time { return now }}
	for i := 0; i < 3; i++ {
		if err := c.Allow(context.Background()); err != nil {
			t.Fatalf("call %d refused: %v", i+1, err)
		}
	}
	if err := c.Allow(context.Background()); !errors.Is(err, ErrCeiling) {
		t.Fatalf("call 4: got %v, want ErrCeiling", err)
	}
	now = now.Add(2 * time.Minute) // 00:01 UTC the next day
	if err := c.Allow(context.Background()); err != nil {
		t.Fatalf("after 00:00 UTC: %v", err)
	}
	if got := UntilReset(time.Date(2026, 12, 5, 22, 30, 0, 0, time.UTC)); got != 90*time.Minute {
		t.Fatalf("UntilReset = %v, want 1h30m", got)
	}
	if err := (&Ceiling{Daily: 0}).Allow(context.Background()); err != nil {
		t.Fatalf("no ceiling refused a call: %v", err)
	}
}

// Background work (cross-checks, the key usage poll) stops at its share of
// the day, so a visitor's new wallet still finds room after it.
func TestCeilingKeepsRoomForVisitorsAfterBackgroundWork(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	c := &Ceiling{Source: CoinGecko, Daily: 4, Now: func() time.Time { return now }}
	bg := callctx.WithBackground(context.Background())
	for i := 0; i < 2; i++ {
		if err := c.Allow(bg); err != nil {
			t.Fatalf("background call %d refused: %v", i+1, err)
		}
	}
	if err := c.Allow(bg); !errors.Is(err, ErrCeiling) {
		t.Fatalf("background call 3: got %v, want ErrCeiling at half", err)
	}
	for i := 0; i < 2; i++ {
		if err := c.Allow(context.Background()); err != nil {
			t.Fatalf("visitor call %d refused after background stopped: %v", i+1, err)
		}
	}
}
