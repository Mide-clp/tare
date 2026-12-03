package pipeline

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/tare/internal/callctx"
	"github.com/mide-clp/tare/internal/cg"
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

// PnLPages bounds the pages of CoinGecko's wallet P&L one check reads
// (100 tokens each, largest realised P&L first).
const PnLPages = 10

// PnLCheck reads CoinGecko's realised P&L for the tokens the report traded
// (F17), paging until every one is found or PnLPages run out. Replayed
// reports skip it: recordings never hold the wallet's lifetime P&L.
func (e *Engine) PnLCheck(ctx context.Context, id int64) error {
	ctx = callctx.WithWallet(ctx, id)
	status := "done"
	var rows []cg.PnLToken
	if e.CG.Replaying() {
		status = "not_in_recording"
	} else {
		var addr string
		if err := e.DB.QueryRow(ctx, `select address from wallets where id = $1`, id).Scan(&addr); err != nil {
			return err
		}
		want := map[string]bool{}
		r, err := e.DB.Query(ctx, `select distinct mint from position_log where wallet_id = $1 and side in ('buy', 'sell')`, id)
		if err != nil {
			return err
		}
		for r.Next() {
			var m string
			if r.Scan(&m) == nil {
				want[m] = true
			}
		}
		r.Close()
		left := len(want)
		for page := 1; page <= PnLPages && left > 0; page++ {
			pg, err := e.CG.WalletPnL(ctx, addr, page)
			if err != nil {
				e.Logf("wallet %d: P&L check: %v", id, err)
				status = "unavailable"
				break
			}
			for _, t := range pg.Tokens {
				if want[t.Mint] {
					want[t.Mint] = false
					left--
					rows = append(rows, t)
				}
			}
			if len(pg.Tokens) == 0 || page*100 >= pg.Total {
				break
			}
		}
	}
	tx, err := e.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `delete from cg_wallet_pnl where wallet_id = $1`, id); err != nil {
		return err
	}
	if status == "done" {
		b := &pgx.Batch{}
		for _, t := range rows {
			b.Queue(`insert into cg_wallet_pnl (wallet_id, mint, symbol, realised_usd, buys, sells) values ($1, $2, $3, $4, $5, $6)
				on conflict do nothing`, id, t.Mint, CleanSymbolPtr(&t.Symbol), t.RealisedUSD, t.Buys, t.Sells)
		}
		if err := tx.SendBatch(ctx, b).Close(); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `update wallets set pnl_check = $2, pnl_check_at = now() where id = $1`, id, status); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
