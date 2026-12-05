package swaps_test

import (
	"testing"

	"github.com/mide-clp/tare/internal/swaps"
	"github.com/mide-clp/tare/internal/testdb/synth"
)

// F18: a fee paid to an account Tare has no label for is still found, taken
// out of the trade's price and kept as a payment.
func TestUnlabelledBotFeeIsFound(t *testing.T) {
	_, raw := synth.Build(jupiterBuy(false))
	f, err := swaps.Derive(raw, wallet, swaps.DefaultLabels())
	if err != nil {
		t.Fatal(err)
	}
	l := f.Legs[0]
	if l.FrontEndFee != 1_250_000 || l.Tip != 400_000 {
		t.Fatalf("bot fee %d tip %d", l.FrontEndFee, l.Tip)
	}
	if l.QuoteRaw != "1250000000" {
		t.Fatalf("quote %s: the fee is still in the price", l.QuoteRaw)
	}
	if len(f.Payments) != 1 || f.Payments[0].Account != frontEnd || f.Payments[0].Lamports != 1_250_000 {
		t.Fatalf("payments %+v", f.Payments)
	}
}

// SOL moved into a temporary account that is closed in the same transaction
// (a wrap) is not a fee, and neither is a payment as large as the trade.
func TestWrapsAndLargeTransfersAreNotFees(t *testing.T) {
	temp, friend := synth.Key("golden:temp-wsol"), synth.Key("golden:friend")
	s := jupiterBuy(false)
	s.SigLabel = "golden-wrap"
	s.Outer = append(s.Outer,
		synth.Ix{Program: synth.SystemProgram, Accounts: []string{wallet, temp}, Data: append([]byte{2, 0, 0, 0}, synth.U64(500_000_000)...)},
		synth.Ix{Program: synth.SystemProgram, Accounts: []string{wallet, friend}, Data: append([]byte{2, 0, 0, 0}, synth.U64(2_000_000_000)...)})
	s.PreLamports[temp], s.PostLamports[temp] = 0, 0
	s.PreLamports[friend], s.PostLamports[friend] = 1, 2_000_000_001
	s.PostLamports[wallet] -= 2_000_000_000
	_, raw := synth.Build(s)
	f, err := swaps.Derive(raw, wallet, swaps.DefaultLabels())
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Payments) != 1 || f.Payments[0].Account != frontEnd {
		t.Fatalf("payments %+v", f.Payments)
	}
	if f.Legs[0].FrontEndFee != 1_250_000 {
		t.Fatalf("bot fee %d", f.Legs[0].FrontEndFee)
	}
}

// A failed transaction pays its fee and nothing else.
func TestFailedTransactionHasNoPayments(t *testing.T) {
	_, raw := synth.Build(jupiterBuy(true))
	f, err := swaps.Derive(raw, wallet, swaps.DefaultLabels())
	if err != nil {
		t.Fatal(err)
	}
	if !f.Failed || len(f.Payments) != 0 || f.FeeLamports != 125_000 {
		t.Fatalf("failed %v payments %+v fee %d", f.Failed, f.Payments, f.FeeLamports)
	}
}
