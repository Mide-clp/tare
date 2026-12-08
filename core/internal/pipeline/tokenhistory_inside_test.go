package pipeline

import (
	"context"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/testdb/synth"
)

// A transaction of the wallet's token account that the wallet does not have is read with the token's history,
// also when it is no older than the wallet's own history. A history listed before that was so is listed once more.
func TestTokenHistoryTakesWhatTheWalletLacksInsideItsHistory(t *testing.T) {
	e, w := newSynthetic(t)
	ctx := context.Background()
	from, to := synth.Start, synth.End
	id, err := e.AddWallet(ctx, w.Wallet, "Synthetic wallet", &from, &to)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	var mint, sig string
	if err := e.DB.QueryRow(ctx, `select mint, signature from swaps where wallet_id = $1 and mint <> '' and block_time >
		(select min(block_time) from txs where wallet_id = $1) order by block_time desc limit 1`, id).Scan(&mint, &sig); err != nil {
		t.Fatal(err)
	}
	lose := func() {
		t.Helper()
		for _, q := range []string{`delete from swaps where wallet_id = $1 and signature = $2`, `delete from txs where wallet_id = $1 and signature = $2`} {
			if _, err := e.DB.Exec(ctx, q, id, sig); err != nil {
				t.Fatal(err)
			}
		}
	}
	lose()
	n, err := e.ReadTokenHistory(ctx, id, mint)
	if err != nil || n != 1 {
		t.Fatalf("listed %d, %v; want the one transaction the wallet lacks", n, err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	var back bool
	if err := e.DB.QueryRow(ctx, `select exists (select 1 from swaps where wallet_id = $1 and signature = $2 and status <> 'left_out')`, id, sig).Scan(&back); err != nil || !back {
		t.Fatalf("the transaction's trade is not back: %v", err)
	}
	listed := func(at time.Time) int {
		t.Helper()
		lose()
		if _, err := e.DB.Exec(ctx, `update token_history set listed_at = $3 where wallet_id = $1 and mint = $2`, id, mint, at); err != nil {
			t.Fatal(err)
		}
		n, err := e.ReadTokenHistory(ctx, id, mint)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := listed(TokenHistorySince.Add(time.Hour)); n != 0 {
		t.Fatalf("a history listed since the change was listed again: %d", n)
	}
	if n := listed(TokenHistorySince.Add(-time.Hour)); n != 1 {
		t.Fatalf("a history listed before the change: %d listed, want 1", n)
	}
}
