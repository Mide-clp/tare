package planner

import (
	"context"
	"errors"
	"os"
	"strconv"
	"testing"

	"github.com/mide-clp/tare/internal/jupiter"
)

// TestAgainstJupiterLive asks Jupiter for MARIE, JUP, Gt9b and a dead token
// at 0.1 to 1,000 SOL and checks that the largest single pool's estimate
// (pool sizes as stored on 7 Dec 2026) is close to Jupiter's or has a
// reason. It calls Jupiter, so it runs only with TARE_LIVE_JUPITER=1.
func TestAgainstJupiterLive(t *testing.T) {
	if os.Getenv("TARE_LIVE_JUPITER") == "" {
		t.Skip("set TARE_LIVE_JUPITER=1 to ask Jupiter")
	}
	const sol = 61.29570618967133
	tokens := []struct {
		name, mint string
		reserveUSD float64
	}{
		{"MARIE", "9yzErCcHKpEkHAwV61yfQ4Fi24yR8s8TiPsy4gJkF1Tq", 1.38857680432842e-06},
		{"JUP", "JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN", 1424313.4292},
		{"Gt9b", "Gt9brNVXP7gdGtUqZLcJAhbZTjLEcKrA53F18fRSEeAp", 1633.7737},
		{"dead", "AFEGQ39gtzfcPMyEP93PeJhjd6F5KzSaZZp1N2Bupump", 4.44799746272517e-07},
	}
	c := jupiter.New()
	ctx := context.Background()
	for _, tk := range tokens {
		reserve := tk.reserveUSD / sol
		for _, size := range []float64{0.1, 1, 10, 100, 1000} {
			pool := -1.0
			if Usable(reserve) {
				pool = PoolImpact(reserve, size)
			}
			q, err := c.Impact(ctx, tk.mint, false, size)
			switch {
			case errors.Is(err, jupiter.ErrNoRoute):
				t.Logf("%-5s %7.1f SOL: Jupiter no way, largest pool %s", tk.name, size, poolWords(pool))
				if tk.name != "dead" && size <= 10 {
					t.Errorf("%s %.1f SOL: no route", tk.name, size)
				}
				continue
			case err != nil:
				t.Fatalf("%s %.1f SOL: %v", tk.name, size, err)
			}
			multi := len(q.Pools) > 1
			gap := ""
			if pool >= 0 {
				gap = GapWords(q.ImpactPct, pool, multi)
			}
			t.Logf("%-5s %7.1f SOL: Jupiter %.3f%% (%d pools), largest pool %s %s", tk.name, size, q.ImpactPct, len(q.Pools), poolWords(pool), gap)
			if tk.name == "dead" {
				t.Errorf("dead token routed at %.1f SOL", size)
			}
			if pool >= 99 {
				t.Errorf("%s %.1f SOL: one pool reads %.1f%%", tk.name, size, pool)
			}
		}
		if tk.name == "dead" {
			continue
		}
		q, _ := c.Impact(ctx, tk.mint, false, 1)
		l, err := c.Largest(ctx, tk.mint, false, 1, q.ImpactPct)
		if err != nil {
			t.Fatalf("%s largest: %v", tk.name, err)
		}
		t.Logf("%-5s Jupiter: under 1%% %.2f SOL, under 5%% %.2f SOL, %d quotes", tk.name, l.Under1, l.Under5, l.Quotes)
		if l.Quotes > jupiter.MaxSearch {
			t.Errorf("%s: %d quotes", tk.name, l.Quotes)
		}
	}
}

func poolWords(p float64) string {
	if p < 0 {
		return "none (nearly empty)"
	}
	return formatPct(p)
}

func formatPct(p float64) string { return strconv.FormatFloat(p, 'f', 3, 64) + "%" }
