package api

import "testing"

// The sum row shows every part, and its total is the headline.
func TestSumWordsAddUpToTheHeadline(t *testing.T) {
	f := Figures{BoughtSOL: 863.9, SoldSOL: 972.45, ReceivedSoldSOL: 154.97, FeesSOL: 7.03, Realised: 47.73,
		HeldCostSOL: 99.48, HeldValueSOL: 16.88, FallbackN: 10, FallbackSOL: 3.86, Total: -34.87}
	want := "Bought 863.90 SOL · Sold 972.45 SOL (+154.97 SOL whose cost Tare does not know, kept apart) · Fees 7.03 SOL · " +
		"Still held: cost 99.48 SOL, worth 16.88 SOL now (10 of them valued at what they could be sold for: 3.86 SOL). " +
		"Total = 47.73 + (16.88 − 99.48) = −34.87 SOL"
	if got := f.SumWords(); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if got, want := f.SumLine(), "Bought 863.90 · Sold 972.45 · Fees 7.03 · Held cost 99.48 → worth now 16.88 = −34.87 SOL"; got != want {
		t.Fatalf("card line: got %q, want %q", got, want)
	}
}
