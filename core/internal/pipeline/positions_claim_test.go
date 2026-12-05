package pipeline

import (
	"context"
	"testing"

	"github.com/mide-clp/tare/internal/testdb/synth"
)

// H14 check 2: a position whose average cost is diluted (a buy not priced,
// or units that arrived by transfer) claims no cost and no profit.
func TestNoProfitClaimOnAnIncompleteBasis(t *testing.T) {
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
	rows, err := e.DB.Query(ctx, `select state, cost_usd is not null, realised_usd is not null, count(*) from positions where wallet_id = $1 group by 1, 2, 3`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	incomplete := 0
	for rows.Next() {
		var state string
		var cost, real bool
		var n int
		if err := rows.Scan(&state, &cost, &real, &n); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: cost %v, realised %v: %d", state, cost, real, n)
		switch state {
		case "complex", "free":
			incomplete += n
			if cost || real {
				t.Errorf("%s positions claim a figure", state)
			}
		case "open", "closed", "inherited":
			if !cost || !real {
				t.Errorf("%s positions lost their figures", state)
			}
		}
	}
	if incomplete == 0 {
		t.Error("the synthetic wallet should have positions with an incomplete basis")
	}
}
