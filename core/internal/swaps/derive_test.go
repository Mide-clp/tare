package swaps_test

import (
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/ledger"
	"github.com/mide-clp/tare/internal/swaps"
	"github.com/mide-clp/tare/internal/testdb/synth"
)

// Golden transactions built by hand with the synthetic wire builder, so every
// lamport is known. All keys are made-up test keys.

const rent = 2_039_280

var (
	wallet   = synth.Key("golden:wallet")
	mint     = synth.Key("golden:mint")
	pool     = synth.Key("golden:pool")
	vault    = synth.Key("golden:vault")
	qvault   = synth.Key("golden:qvault")
	ata      = synth.Key("golden:ata")
	frontEnd = synth.Key("golden:front-end")
	at       = time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
)

func labels() swaps.Labels {
	l := swaps.DefaultLabels()
	l[frontEnd] = ledger.LabelFrontEndFee
	return l
}

// a Jupiter buy routed into Raydium: 1.25 SOL for 5,000 tokens, priority fee
// 120,000, Jito tip 400,000, front-end fee 1,250,000, a new token account.
func jupiterBuy(failed bool) synth.TxSpec {
	const (
		prio   = 120_000
		tip    = 400_000
		feFee  = 1_250_000
		quote  = 1_250_000_000
		tokens = 5_000_000_000 // 5,000 at 6 decimals
		pre    = 10_000_000_000
	)
	fee := uint64(5000 + prio)
	s := synth.TxSpec{SigLabel: "golden-jup-raydium", Slot: 300_000_000, BlockTime: at.Unix(), Signers: []string{wallet}, Fee: fee,
		Outer: []synth.Ix{
			{Program: synth.ComputeBudget, Data: append([]byte{3}, synth.U64(prio*5)...)},
			{Program: synth.Jupiter, Accounts: []string{wallet, ata, pool}, Data: []byte{0xe5, 0x17, 0xcb, 0x97}},
			{Program: synth.SystemProgram, Accounts: []string{wallet, synth.JitoTip}, Data: append([]byte{2, 0, 0, 0}, synth.U64(tip)...)},
			{Program: synth.SystemProgram, Accounts: []string{wallet, frontEnd}, Data: append([]byte{2, 0, 0, 0}, synth.U64(feFee)...)},
		},
		Inner:       map[int][]synth.Ix{1: {{Program: synth.RaydiumAMM, Accounts: []string{pool, vault, qvault, wallet, ata}, Data: []byte{9, 1}}}},
		PreLamports: map[string]uint64{wallet: pre, ata: 0, qvault: 900_000_000_000, synth.JitoTip: 5_000_000_000, frontEnd: 1_000_000},
		PreTok:      []synth.Balance{{Account: vault, Mint: mint, Owner: pool, Amount: 900_000_000_000, Decimals: 6}},
	}
	if failed {
		s.Failed = true
		s.PostLamports = map[string]uint64{wallet: pre - fee, qvault: 900_000_000_000, synth.JitoTip: 5_000_000_000, frontEnd: 1_000_000}
		s.PostTok = s.PreTok
		return s
	}
	s.PostLamports = map[string]uint64{wallet: pre - quote - fee - tip - feFee - rent, ata: rent, qvault: 900_000_000_000 + quote,
		synth.JitoTip: 5_000_000_000 + tip, frontEnd: 1_000_000 + feFee}
	s.PreTok = append(s.PreTok, synth.Balance{Account: ata, Mint: mint, Owner: wallet, Amount: 0, Decimals: 6})
	s.PostTok = []synth.Balance{{Account: vault, Mint: mint, Owner: pool, Amount: 900_000_000_000 - tokens, Decimals: 6},
		{Account: ata, Mint: mint, Owner: wallet, Amount: tokens, Decimals: 6}}
	return s
}

func TestJupiterIntoRaydiumIsOneRowWithFeesToTheLamport(t *testing.T) {
	sig, raw := synth.Build(jupiterBuy(false))
	f, err := swaps.Derive(raw, wallet, labels())
	if err != nil {
		t.Fatal(err)
	}
	if f.Signature != sig || f.Failed {
		t.Fatalf("sig %s failed %v", f.Signature, f.Failed)
	}
	if len(f.Legs) != 1 {
		t.Fatalf("%d legs, want one row for the routed swap", len(f.Legs))
	}
	if got := f.Route.Label(); got != "Raydium, through Jupiter" {
		t.Fatalf("route %q", got)
	}
	l := f.Legs[0]
	checks := []struct {
		name      string
		got, want int64
	}{
		{"base fee", l.FeeBase, 5000},
		{"priority fee", l.FeePriority, 120_000},
		{"tip", l.Tip, 400_000},
		{"front-end fee", l.FrontEndFee, 1_250_000},
		{"rent", abs(l.RentDelta), rent},
		{"network fee", f.FeeLamports, 125_000},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s %d, want %d", c.name, c.got, c.want)
		}
	}
	if l.Side != "buy" || l.Mint != mint || l.TokenRaw != "5000000000" || l.TokenDecimals != 6 {
		t.Fatalf("leg %+v", l)
	}
	// the quote leg is the 1.25 SOL that went to the pool, fees and rent put back
	if !l.QuoteIsSOL() || l.QuoteRaw != "1250000000" || l.QuoteDecimals != 9 {
		t.Fatalf("quote %s/%d (%s)", l.QuoteRaw, l.QuoteDecimals, l.QuoteMint)
	}
	if p := l.Price(); p < 0.00025-1e-15 || p > 0.00025+1e-15 {
		t.Fatalf("price %v", p)
	}
}

func TestFailedSwapPaysTheFeeAndHasNoLeg(t *testing.T) {
	_, raw := synth.Build(jupiterBuy(true))
	f, err := swaps.Derive(raw, wallet, labels())
	if err != nil {
		t.Fatal(err)
	}
	if !f.Failed {
		t.Fatal("not marked failed")
	}
	if f.FeeLamports != 125_000 {
		t.Fatalf("fee %d", f.FeeLamports)
	}
	for _, l := range f.Legs {
		if l.LeftOut == "" {
			t.Fatalf("a failed transaction produced a priced leg: %+v", l)
		}
	}
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
