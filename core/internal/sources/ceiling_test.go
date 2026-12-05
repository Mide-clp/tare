package sources

import (
	"errors"
	"testing"
	"time"
)

func TestCeilingStopsAtTheDailyCountAndResetsAtMidnightUTC(t *testing.T) {
	now := time.Date(2026, 12, 5, 23, 59, 0, 0, time.UTC)
	c := &Ceiling{Source: CoinGecko, Daily: 3, Now: func() time.Time { return now }}
	for i := 0; i < 3; i++ {
		if err := c.Allow(); err != nil {
			t.Fatalf("call %d refused: %v", i+1, err)
		}
	}
	if err := c.Allow(); !errors.Is(err, ErrCeiling) {
		t.Fatalf("call 4: got %v, want ErrCeiling", err)
	}
	now = now.Add(2 * time.Minute) // 00:01 UTC the next day
	if err := c.Allow(); err != nil {
		t.Fatalf("after 00:00 UTC: %v", err)
	}
	if got := UntilReset(time.Date(2026, 12, 5, 22, 30, 0, 0, time.UTC)); got != 90*time.Minute {
		t.Fatalf("UntilReset = %v, want 1h30m", got)
	}
	if err := (&Ceiling{Daily: 0}).Allow(); err != nil {
		t.Fatalf("no ceiling refused a call: %v", err)
	}
}
