package pipeline

import (
	"context"
	"testing"
)

// The review reads back past the report's window: trades before it are
// stored as early, never priced, and left out of the report's count.
func TestEarlyTradesReadForTheReviewOnly(t *testing.T) {
	e, w := newSynthetic(t)
	ctx := context.Background()
	start, end := w.Txs[0].At, w.Txs[0].At
	for _, x := range w.Txs {
		if x.At.Before(start) {
			start = x.At
		}
		if x.At.After(end) {
			end = x.At
		}
	}
	mid := start.Add(end.Sub(start) / 2)
	id, err := e.AddWallet(ctx, w.Wallet, "", false, &mid, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	var early, earlyPriced, inWindow, found int
	if err := e.DB.QueryRow(ctx, `select count(*) filter (where left_out_reason = 'early'),
		count(*) filter (where left_out_reason = 'early' and (status <> 'left_out' or block_time >= $2)),
		count(*) filter (where block_time >= $2), (select swaps_found from wallets where id = $1)
		from swaps where wallet_id = $1`, id, mid).Scan(&early, &earlyPriced, &inWindow, &found); err != nil {
		t.Fatal(err)
	}
	t.Logf("early %d, in the window %d, found %d", early, inWindow, found)
	if early == 0 || earlyPriced != 0 || found != inWindow {
		t.Fatalf("early %d (wrong %d), in window %d, counted %d", early, earlyPriced, inWindow, found)
	}
}
