package tokencheck

import "testing"

func TestWords(t *testing.T) {
	for in, want := range map[string]string{
		"A few wallets hold 66%.": "a few wallets hold 66%.", "Its maker can.": "its maker can.",
		"CoinGecko lists.": "CoinGecko lists.", "3.0% of it.": "3.0% of it.", "PumpSwap pools.": "PumpSwap pools.",
	} {
		if got := lowerFirst(in); got != want {
			t.Errorf("lowerFirst(%q) = %q", in, got)
		}
	}
	for x, want := range map[float64]string{0: "$0", 21.919: "$21.92", 1226.6: "$1,227", 1234567: "$1.2 million", 0.004: "under $0.01"} {
		if got := usd(x); got != want {
			t.Errorf("usd(%v) = %q", x, got)
		}
	}
	for x, want := range map[float64]string{61.4: "61%", 7.13: "7.1%", 0.494: "0.49%", 0.001: "under 0.01%", -8.15: "8.2%"} {
		if got := pct(x); got != want {
			t.Errorf("pct(%v) = %q", x, got)
		}
	}
	for x, want := range map[float64]string{26324768.2: "26,324,768", 12.345678: "12.35", 1e9: "1,000,000,000"} {
		if got := amount(x); got != want {
			t.Errorf("amount(%v) = %q", x, got)
		}
	}
}
