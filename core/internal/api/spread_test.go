package api

import "testing"

func TestQuartiles(t *testing.T) {
	if q1, q3 := quartiles([]float64{1, 2, 3}); q1 != nil || q3 != nil {
		t.Fatal("a spread from 3 swaps")
	}
	q1, q3 := quartiles([]float64{40, 10, 30, 20, 50})
	if *q1 != 20 || *q3 != 40 {
		t.Fatalf("q1 %v q3 %v", *q1, *q3)
	}
	q1, q3 = quartiles([]float64{4, 1, 3, 2})
	if *q1 != 1.75 || *q3 != 3.25 {
		t.Fatalf("q1 %v q3 %v", *q1, *q3)
	}
}

// Each size band and group carries q1 and q3 around its median, from the
// same priced swaps, or null with fewer than 4.
func TestCostSpreadAroundTheMedian(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	wl := a.add(e.world.Wallet)
	type spread struct {
		N, Priced int
		Median    *float64 `json:"median_bps"`
		Q1        *float64 `json:"q1_bps"`
		Q3        *float64 `json:"q3_bps"`
	}
	check := func(what string, n int, s spread) {
		if n < MinSpread {
			if s.Q1 != nil || s.Q3 != nil {
				t.Errorf("%s: a spread from %d swaps", what, n)
			}
			return
		}
		if s.Q1 == nil || s.Q3 == nil || s.Median == nil || !(*s.Q1 <= *s.Median && *s.Median <= *s.Q3) {
			t.Errorf("%s (%d swaps): q1 %v median %v q3 %v", what, n, s.Q1, s.Median, s.Q3)
		}
	}
	var out struct {
		BySize []spread `json:"by_size"`
		Groups []spread `json:"groups"`
	}
	withSpread := 0
	for _, g := range []string{"token", "venue", "hour"} {
		a.get("/api/wallets/"+wl.Token+"/costs?group="+g, &out)
		for _, b := range out.BySize {
			check("band", b.N, b)
		}
		for _, x := range out.Groups {
			check(g, x.Priced, x)
			if x.Q1 != nil {
				withSpread++
			}
		}
	}
	if withSpread == 0 {
		t.Fatal("no group has a spread")
	}
}
