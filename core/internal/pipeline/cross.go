package pipeline

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/tare/internal/callctx"
)

// CrossCheck reads CoinGecko's own list of the wallet's trades over the
// report's window and keeps it beside Tare's swaps (F13). It never fails the
// report: a recording without the reply, or a plan without the endpoint,
// is noted on the wallet instead.
func (e *Engine) CrossCheck(ctx context.Context, id int64) error {
	ctx = callctx.WithWallet(ctx, id)
	var addr string
	var from, to *time.Time
	if err := e.DB.QueryRow(ctx, `select address, window_from, window_to from wallets where id = $1`, id).Scan(&addr, &from, &to); err != nil {
		return err
	}
	end := e.Cfg.Now()
	if to != nil {
		end = *to
	}
	start := end.Add(-e.Cfg.Window)
	if from != nil {
		start = *from
	}
	ts, err := e.CG.WalletTrades(ctx, addr, start, end)
	status := "done"
	switch {
	case errors.Is(err, clients.ErrNoFixture):
		status = "not_in_recording"
	case err != nil:
		e.Logf("wallet %d: cross-check: %v", id, err)
		status = "unavailable"
	}
	tx, err := e.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `delete from cg_wallet_trades where wallet_id = $1`, id); err != nil {
		return err
	}
	if status == "done" {
		b := &pgx.Batch{}
		for _, t := range ts {
			b.Queue(`insert into cg_wallet_trades (wallet_id, tx_hash, pool, token, kind, block_time) values ($1, $2, $3, $4, $5, $6)
				on conflict do nothing`, id, t.TxHash, t.Pool, t.Token, t.Kind, t.At)
		}
		if err := tx.SendBatch(ctx, b).Close(); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `update wallets set cross_check = $2, cross_check_at = now() where id = $1`, id, status); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
