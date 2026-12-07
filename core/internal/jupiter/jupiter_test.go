package jupiter

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

// A pool where each SOL buys fewer tokens as the size grows: x times y
// constant, 1,000 SOL against 1,000,000 tokens.
func pool(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	in, _ := strconv.ParseFloat(q.Get("amount"), 64)
	const x, y = 1000e9, 1e6 * 1e6
	var out float64
	if q.Get("inputMint") == SOL {
		out = y * in / (x + in)
	} else if q.Get("outputMint") == SOL {
		out = x * in / (y + in)
	}
	if q.Get("outputMint") == "none" || q.Get("inputMint") == "none" {
		w.WriteHeader(400)
		fmt.Fprint(w, `{"error":"no route"}`)
		return
	}
	fmt.Fprintf(w, `{"inAmount":"%.0f","outAmount":"%.0f","routePlan":[{"swapInfo":{"label":"Raydium"}},{"swapInfo":{"label":"Raydium"}}]}`, in, out)
}

func TestImpact(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(pool))
	defer srv.Close()
	c := New()
	c.Base = srv.URL
	ctx := context.Background()
	// 10 SOL into 1,000: about 1% worse than a 0.05 SOL trade
	q, err := c.Impact(ctx, "tok", false, 10)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(q.ImpactPct-0.985) > 0.02 {
		t.Fatalf("buy impact %.3f%%, want about 0.99%%", q.ImpactPct)
	}
	if len(q.Venues) != 1 || q.Venues[0] != "Raydium" {
		t.Fatalf("venues %v", q.Venues)
	}
	s, err := c.Impact(ctx, "tok", true, 100)
	if err != nil {
		t.Fatal(err)
	}
	if s.ImpactPct < 8 || s.ImpactPct > 10 {
		t.Fatalf("sell impact %.2f%%, want about 9%%", s.ImpactPct)
	}
	if _, err := c.Impact(ctx, "none", false, 1); !errors.Is(err, ErrNoRoute) {
		t.Fatalf("no pool: %v", err)
	}
}

// The pool above: x times y constant with 1,000 SOL, so the largest buy
// under 1% is about 10 SOL and under 5% about 52 SOL.
func TestLargest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(pool))
	defer srv.Close()
	c := New()
	c.Base = srv.URL
	ctx := context.Background()
	q, err := c.Impact(ctx, "tok", false, 1)
	if err != nil {
		t.Fatal(err)
	}
	l, err := c.Largest(ctx, "tok", false, 1, q.ImpactPct)
	if err != nil {
		t.Fatal(err)
	}
	if l.Quotes > MaxSearch {
		t.Fatalf("%d quotes, at most %d", l.Quotes, MaxSearch)
	}
	if l.Under1 < 7 || l.Under1 > 10.2 || l.Under5 < 37 || l.Under5 > 52.7 {
		t.Fatalf("largest under 1%% %.2f SOL, under 5%% %.2f SOL", l.Under1, l.Under5)
	}
	// kept: a second ask spends no quote
	again, _ := c.Largest(ctx, "tok", false, 1, q.ImpactPct)
	if again.At != l.At {
		t.Fatal("asked again within SearchTTL")
	}
	s, err := c.Largest(ctx, "tok", true, 0, 0)
	if err != nil || s.Quotes > MaxSearch || s.Under1 <= 0 || s.Under5 <= s.Under1 {
		t.Fatalf("sell %+v %v", s, err)
	}
}
