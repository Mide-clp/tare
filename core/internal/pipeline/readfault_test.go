package pipeline

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/sources"
	"github.com/mide-clp/tare/internal/testdb/synth"
)

// A report that is reading more history keeps what it has when the node fails or the day's calls run out.
// It stays open, and the read goes on later from the transactions still waiting.
func TestAReadCutOffKeepsTheReportAndGoesOn(t *testing.T) {
	for _, c := range []struct {
		name  string
		fault error
		wait  time.Duration
	}{
		{"node fault", errors.New("node answered 503"), RetryAfter + time.Minute},
		{"day's calls used", sources.ErrCeiling, 25 * time.Hour},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, w := newSynthetic(t)
			now := synth.Now
			e.Cfg.Now = func() time.Time { return now }
			ctx := context.Background()
			from, to := synth.Start, synth.End
			id, err := e.AddWallet(ctx, w.Wallet, "Synthetic wallet", &from, &to)
			if err != nil {
				t.Fatal(err)
			}
			if err := e.RunUntilIdle(ctx); err != nil {
				t.Fatal(err)
			}
			// more history is queued, as when a token's older buys are read
			if _, err := e.DB.Exec(ctx, `insert into sig_queue (wallet_id, signature, slot, block_time)
				select wallet_id, signature, slot, block_time from txs where wallet_id = $1 order by slot limit 3`, id); err != nil {
				t.Fatal(err)
			}
			if _, err := e.DB.Exec(ctx, `update wallets set status = 'reading', extending = true where id = $1`, id); err != nil {
				t.Fatal(err)
			}
			e.Chain.Allow = func(context.Context) error { return c.fault }
			if _, err := e.Step(ctx); err != nil {
				t.Fatal(err)
			}
			var status string
			var resume *time.Time
			var waiting int
			state := func() {
				t.Helper()
				if err := e.DB.QueryRow(ctx, `select status, resume_at, (select count(*) from sig_queue where wallet_id = $1) from wallets where id = $1`, id).
					Scan(&status, &resume, &waiting); err != nil {
					t.Fatal(err)
				}
			}
			state()
			if status != "ready" || resume == nil || waiting != 3 {
				t.Fatalf("cut off: status %s, resume %v, %d waiting; want an open report that goes on later with 3 waiting", status, resume, waiting)
			}
			e.Chain.Allow = nil
			now = now.Add(c.wait)
			if err := e.RunUntilIdle(ctx); err != nil {
				t.Fatal(err)
			}
			state()
			if status != "ready" || resume != nil || waiting != 0 {
				t.Fatalf("later: status %s, resume %v, %d waiting; want a finished report with none waiting", status, resume, waiting)
			}
		})
	}
}
