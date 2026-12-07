package pipeline

import (
	"context"
	"testing"

	"github.com/mide-clp/tare/internal/testdb/synth"
)

// Each SOL-quoted buy whose 24 hours have passed gets its price path: 288
// steps of 5 minutes, a price at the buy, and every step's low at or under
// its high.
func TestExitPathsSynthetic(t *testing.T) {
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
	if err := e.ExitPaths(ctx, id); err != nil {
		t.Fatal(err)
	}
	var due, ok, bad, short, inverted int
	_ = e.DB.QueryRow(ctx, `select count(*) from swaps where wallet_id = $1 and side = 'buy' and quote_mint = 'So11111111111111111111111111111111111111112'
		and pool_address is not null and block_time + interval '24 hours' < $2 and `+NotEarly, id, synth.Now).Scan(&due)
	_ = e.DB.QueryRow(ctx, `select count(*) filter (where x.status = 'ok' and x.ref_sol > 0),
		count(*) filter (where x.status = 'ok' and x.ref_sol is null),
		count(*) filter (where cardinality(x.cl) <> 288),
		count(*) filter (where exists (select 1 from generate_subscripts(x.hi, 1) i where x.hi[i] < x.lo[i]))
		from exit_paths x join swaps s on s.id = x.swap_id where s.wallet_id = $1`, id).Scan(&ok, &bad, &short, &inverted)
	t.Logf("buys due %d, paths ok %d", due, ok)
	if due == 0 || ok == 0 {
		t.Fatalf("no price paths: %d buys due, %d ok", due, ok)
	}
	if bad+short+inverted != 0 {
		t.Fatalf("paths: %d ok without a price at the buy, %d not 288 steps, %d with a low over its high", bad, short, inverted)
	}
	var n int
	_ = e.DB.QueryRow(ctx, `select count(*) from exit_paths x join swaps s on s.id = x.swap_id where s.wallet_id = $1`, id).Scan(&n)
	if n != due {
		t.Fatalf("%d paths for %d buys due", n, due)
	}
}
