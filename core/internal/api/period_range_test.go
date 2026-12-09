package api

import (
	"net/http/httptest"
	"testing"
	"time"
)

// period=1y starts where the page's 1 year starts: 365 days before the
// report's last read, or the report's start when that is later; from= and
// to= still win.
func TestPeriodStartsWhereThePageDoes(t *testing.T) {
	from, to := time.Date(2025, 12, 7, 12, 6, 0, 0, time.UTC), time.Date(2026, 12, 8, 18, 14, 50, 0, time.UTC)
	wl := Wallet{WindowFrom: &from, WindowTo: &to}
	page := time.Date(2025, 12, 8, 18, 14, 50, 0, time.UTC)
	for q, want := range map[string]time.Time{
		"period=1y":                           page,
		"":                                    from,
		"period=1y&from=2026-01-01T00:00:00Z": time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		"period=7d":                           to.Add(-7 * 24 * time.Hour),
		"period=zz":                           from,
	} {
		if rg := rangeOf(httptest.NewRequest("GET", "/x?"+q, nil), wl); !rg.From.Equal(want) || !rg.To.Equal(to) {
			t.Errorf("%q: %v to %v, want %v", q, rg.From, rg.To, want)
		}
	}
	late := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	if rg := rangeOf(httptest.NewRequest("GET", "/x?period=1y", nil), Wallet{WindowFrom: &late, WindowTo: &to}); !rg.From.Equal(late) {
		t.Errorf("a report starting later: %v", rg.From)
	}
}
