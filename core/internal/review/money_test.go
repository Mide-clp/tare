package review

import (
	"testing"
	"time"
)

// Net equals the sum of the trades; the deepest fall runs from the high to
// the lowest point after it; a range that crosses zero holds the average.
func TestMoneyOf(t *testing.T) {
	t0 := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	mk := func(h int, r float64) Trip { return Trip{Closed: t0.Add(time.Duration(h) * time.Hour), ResultSOL: r} }
	// closes out of order on purpose: by time the results run +2, +1, -4, +0.5, -1
	m := MoneyOf([]Trip{mk(4, -1), mk(1, 2), mk(3, -4), mk(2, 1), mk(5, 0.5)})
	if m.NetSOL != -1.5 || m.Closed != 5 || m.Wins != 3 {
		t.Fatalf("net %v closed %d wins %d", m.NetSOL, m.Closed, m.Wins)
	}
	// running total by close time: 2, 3, -1, -2, -1.5 (hours 1,2,3,4,5 hold +2,+1,-4,-1,+0.5)
	if m.Fall != 5 || m.FallFromN != 2 || m.FallToN != 4 {
		t.Fatalf("fall %v from %d to %d, want 5 from 2 to 4", m.Fall, m.FallFromN, m.FallToN)
	}
	if !(m.TypicalLo < m.Typical && m.Typical < m.TypicalHi) || m.Typical != -0.3 {
		t.Fatalf("typical %v range %v to %v", m.Typical, m.TypicalLo, m.TypicalHi)
	}
	if z := MoneyOf(nil); z.Closed != 0 || z.Fall != 0 {
		t.Fatalf("empty: %+v", z)
	}
}
