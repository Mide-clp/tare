package synth

import (
	"testing"

	"github.com/mide-clp/tare/internal/swaps"
)

func TestWorldDecodes(t *testing.T) {
	w := New()
	if len(w.Txs) < 120 {
		t.Fatalf("only %d txs", len(w.Txs))
	}
	kinds := map[string]int{}
	legs, priced := 0, 0
	for _, tx := range w.Txs {
		f, err := swaps.Derive(tx.Raw, w.Wallet, swaps.DefaultLabels())
		if err != nil {
			t.Fatalf("%s: %v", tx.Label, err)
		}
		if f.Signature != tx.Sig {
			t.Fatalf("sig mismatch %s", tx.Label)
		}
		kinds[tx.Kind]++
		legs += len(f.Legs)
		if tx.Kind == "swap" {
			if len(f.Legs) != 1 {
				t.Fatalf("%s: %d legs, entries %+v", tx.Label, len(f.Legs), f.Entries)
			}
			l := f.Legs[0]
			if l.Side != tx.Side {
				t.Fatalf("%s side %s want %s", tx.Label, l.Side, tx.Side)
			}
			want := tx.QuoteAmt / tx.TokenAmt
			if got := l.Price(); got/want-1 > 1e-5 || got/want-1 < -1e-5 {
				t.Fatalf("%s price %g want %g (q %s/%d t %s)", tx.Label, got, want, l.QuoteRaw, l.QuoteDecimals, l.TokenRaw)
			}
			priced++
		}
	}
	t.Logf("kinds %v legs %d", kinds, legs)
}
