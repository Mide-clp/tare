package api

import (
	"testing"
	"time"
)

// The bridge's printed lines add up to the printed result, and the card's
// words say the same sum.
func TestSumWordsAddUpToTheHeadline(t *testing.T) {
	f := Figures{BoughtSOL: 863.8995, SoldSOL: 972.4532, ReceivedSoldSOL: 154.9708, FeesSOL: 7.0272, Realised: 47.7328,
		HeldCostSOL: 99.4838, HeldValueSOL: 17.0140, FallbackN: 10, FallbackSOL: 2.69, CostOutSOL: 1.6933, Total: -34.7370}
	var sum int64
	for _, s := range f.bridge() {
		sum += s.Cents
	}
	if sum != -3474 {
		t.Fatalf("bridge sums to %d cents, want -3474", sum)
	}
	want := "Sold 972.45 SOL. Less 154.97 SOL of sales whose cost Tare does not know, 863.90 SOL paid for buys and 7.03 SOL in fees and tips. " +
		"Plus 17.01 SOL, what is still held is worth now; it cost 99.48 SOL. 10 of them are valued at what they could be sold for. " +
		"Plus 1.70 SOL of cost that left with tokens sent away. Result: \u221234.74 SOL"
	if got := f.SumWords(); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if got, want := f.SumLine(), "\u221234.74 SOL = sold 817.48 \u2212 paid 863.90 \u2212 fees 7.03 + held now 17.01 + 1.70 sent away"; got != want {
		t.Fatalf("card line: got %q, want %q", got, want)
	}
}

// A year's window names both years, never "7 Dec to 7 Dec".
func TestWindowWordsAcrossAYear(t *testing.T) {
	a := time.Date(2025, 12, 7, 0, 0, 0, 0, time.UTC)
	if got := windowWords(a, a.AddDate(1, 0, 0)); got != "7 Dec 2025 to 7 Dec 2026" {
		t.Fatalf("got %q", got)
	}
}
