package pipeline

import (
	"context"
	"math/big"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/swaps"
)

func TestSharesAddUp(t *testing.T) {
	total := big.NewInt(10_000_000_000) // 10 SOL
	cases := []struct {
		name string
		w    []float64
		want []int64
		ok   bool
	}{
		{"in proportion", []float64{3, 1}, []int64{7_500_000_000, 2_500_000_000}, true},
		{"one unknown takes the rest", []float64{-1, 0.5}, []int64{9_500_000_000, 500_000_000}, true},
		{"one unknown, the known worth it all", []float64{-1, 20}, []int64{0, 10_000_000_000}, true},
		{"two unknown: not split", []float64{-1, -1, 2}, []int64{0, 0, 0}, false},
	}
	for _, c := range cases {
		got, ok := Shares(total, c.w, 9)
		sum := new(big.Int)
		for i, g := range got {
			sum.Add(sum, g)
			if g.Int64() != c.want[i] {
				t.Errorf("%s: share %d is %s, want %d", c.name, i, g, c.want[i])
			}
		}
		if ok != c.ok || (ok && sum.Cmp(total) != 0) {
			t.Errorf("%s: ok %v, shares add to %s", c.name, ok, sum)
		}
	}
	// rounding: three equal shares of 10 lamports still add to 10
	got, _ := Shares(big.NewInt(10), []float64{1, 1, 1}, 9)
	if s := got[0].Int64() + got[1].Int64() + got[2].Int64(); s != 10 {
		t.Errorf("thirds add to %d", s)
	}
}

// A transaction that bought two tokens for 6 SOL is stored with 6 SOL on each
// row. After the split, the rows hold 6 SOL between them, in proportion to
// what each token was worth (here, at the wallet's own trades of each an
// hour later), and every sum of the rows (as the totals read them) books
// 6 SOL once.
func TestSplitSharedTwoTokens(t *testing.T) {
	e, w := newSynthetic(t)
	ctx := context.Background()
	from, to := time.Now().Add(-48*time.Hour), time.Now()
	id, err := e.AddWallet(ctx, w.Wallet, "Two tokens", &from, &to)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-24 * time.Hour).UTC().Truncate(time.Second)
	add := func(sig, mint, side, tokRaw, quoteRaw string, when time.Time, reason *string, price *float64) {
		t.Helper()
		status := "priced"
		if reason != nil {
			status = "left_out"
		}
		if _, err := e.DB.Exec(ctx, `insert into swaps (wallet_id, signature, mint, side, token_raw, token_decimals, quote_mint, quote_raw, quote_decimals,
			swap_price, slot, block_time, status, left_out_reason) values ($1, $2, $3, $4, $5::numeric, 6, $6, $7::numeric, 9, $8, 1, $9, $10, $11)`,
			id, sig, mint, side, tokRaw, swaps.WSOL, quoteRaw, price, when, status, reason); err != nil {
			t.Fatal(err)
		}
	}
	t2t := "token_to_token"
	pa, pb := 0.002, 0.001 // SOL a token
	// the shared transaction: 2,000 A (worth 4 SOL) and 2,000 B (worth 2 SOL) for 6 SOL
	add("shared", "MintA", "buy", "2000000000", "6000000000", at, &t2t, nil)
	add("shared", "MintB", "buy", "2000000000", "6000000000", at, &t2t, nil)
	// the wallet's own trades of each, an hour later: their prices weigh the split
	add("ownA", "MintA", "sell", "1000000000", "2000000000", at.Add(time.Hour), nil, &pa)
	add("ownB", "MintB", "sell", "1000000000", "1000000000", at.Add(time.Hour), nil, &pb)

	if err := e.SplitShared(ctx, id); err != nil {
		t.Fatal(err)
	}
	share := map[string]int64{}
	rows, err := e.DB.Query(ctx, `select mint, quote_raw::bigint, tx_quote_raw::bigint from swaps where wallet_id = $1 and signature = 'shared'`, id)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var m string
		var q, tq int64
		if err := rows.Scan(&m, &q, &tq); err != nil {
			t.Fatal(err)
		}
		if tq != 6_000_000_000 {
			t.Errorf("%s keeps the whole %d, want 6 SOL", m, tq)
		}
		share[m] = q
	}
	rows.Close()
	if share["MintA"] != 4_000_000_000 || share["MintB"] != 2_000_000_000 {
		t.Fatalf("shares %v, want 4 and 2 SOL", share)
	}
	// every total sums the rows: 6 SOL bought, once
	var bought int64
	_ = e.DB.QueryRow(ctx, `select sum(quote_raw)::bigint from swaps where wallet_id = $1 and side = 'buy'`, id).Scan(&bought)
	if bought != 6_000_000_000 {
		t.Fatalf("bought %d lamports, want 6 SOL once", bought)
	}
	// split once: a second pass changes nothing
	if err := e.SplitShared(ctx, id); err != nil {
		t.Fatal(err)
	}
	var again int64
	_ = e.DB.QueryRow(ctx, `select quote_raw::bigint from swaps where wallet_id = $1 and signature = 'shared' and mint = 'MintA'`, id).Scan(&again)
	if again != 4_000_000_000 {
		t.Fatalf("split again: %d", again)
	}
}
