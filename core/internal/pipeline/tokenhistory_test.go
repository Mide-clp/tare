package pipeline

import (
	"context"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/testdb/synth"
)

// A token's trades before the wallet's stored history are read for that token only.
// They count for that token, not as "early".
// No other token gets a trade, and the wallet's start date does not change.
// A second request does nothing.
func TestTokenHistoryReadsBackForOneToken(t *testing.T) {
	e, w := newSynthetic(t)
	ctx := context.Background()
	mid, to := synth.Start.Add(synth.End.Sub(synth.Start)/2), synth.End
	id, err := e.AddWallet(ctx, w.Wallet, "Synthetic wallet", &mid, &to)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	backTo := func() time.Time {
		t.Helper()
		var at time.Time
		if err := e.DB.QueryRow(ctx, `select min(t.block_time) from txs t where t.wallet_id = $1
			and not exists (select 1 from token_sigs k where k.wallet_id = t.wallet_id and k.signature = t.signature)`, id).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	counted := func(mint string) (int, int) {
		t.Helper()
		var mine, others int
		if err := e.DB.QueryRow(ctx, `select count(*) filter (where mint = $2), count(*) filter (where mint <> $2)
			from swaps where wallet_id = $1 and `+NotEarly, id, mint).Scan(&mine, &others); err != nil {
			t.Fatal(err)
		}
		return mine, others
	}
	// a shorter read: nothing stored before the window
	for _, q := range []string{`delete from swaps where wallet_id = $1 and block_time < $2`, `delete from txs where wallet_id = $1 and block_time < $2`} {
		if _, err := e.DB.Exec(ctx, q, id, mid); err != nil {
			t.Fatal(err)
		}
	}
	before := backTo()
	t.Logf("window from %s, stored history from %s, world from %s", mid.Format(time.DateTime), before.Format(time.DateTime), synth.Start.Format(time.DateTime))
	rows, err := e.DB.Query(ctx, `select mint from swaps where wallet_id = $1 and mint <> '' group by mint order by count(*) desc`, id)
	if err != nil {
		t.Fatal(err)
	}
	var mints []string
	for rows.Next() {
		var m string
		_ = rows.Scan(&m)
		mints = append(mints, m)
	}
	rows.Close()
	for _, m := range mints {
		mine0, others0 := counted(m)
		n, err := e.ReadTokenHistory(ctx, id, m)
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			continue
		}
		// the other tokens count as asked, so the read that follows adds this token's history only
		if _, err := e.DB.Exec(ctx, `insert into token_history (wallet_id, mint, listed_at) select $1, x, $3 from unnest($2::text[]) x
			on conflict (wallet_id, mint) do update set listed_at = excluded.listed_at`, id, mints, TokenHistorySince.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		if err := e.RunUntilIdle(ctx); err != nil {
			t.Fatal(err)
		}
		mine, others := counted(m)
		t.Logf("token %s: %d older transactions read, its trades %d to %d, others %d to %d", m[:4], n, mine0, mine, others0, others)
		if mine <= mine0 || others != others0 {
			t.Fatalf("its trades %d to %d (want more), others %d to %d (want the same)", mine0, mine, others0, others)
		}
		if got := backTo(); !got.Equal(before) {
			t.Fatalf("the wallet's stored history moved from %s to %s", before, got)
		}
		if again, err := e.ReadTokenHistory(ctx, id, m); err != nil || again != 0 {
			t.Fatalf("asked again: %d, %v", again, err)
		}
		return
	}
	t.Fatalf("no token of %d had trades before the stored history", len(mints))
}
