package api

import (
	"context"
	"math"
	"net/http"
	"time"

	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/pnl"
	"github.com/mide-clp/tare/internal/swaps"
)

// pnlToken is one token's row: the calculation's figures with its name.
type pnlToken struct {
	*pnl.Token
	Symbol *string `json:"symbol"`
	Name   *string `json:"name"`
}

// walletPnL is GET /api/wallets/{id}/pnl: the wallet's trading profit and
// loss for the period (from, to), at average cost per token, realised and
// unrealised, per token and by day. Every trade and token transfer of the
// report is replayed, so a token bought before the period carries its cost
// in. Tokens sent to the wallet are reported apart.
func (s *Server) walletPnL(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	ctx := r.Context()
	rg := rangeOf(r, wl)

	var events []pnl.Event
	rows, err := s.DB.Query(ctx, `select s.block_time, s.mint, s.side, s.token_raw::float8 / power(10, s.token_decimals),
		s.quote_mint, s.quote_raw::float8 / power(10, s.quote_decimals),
		(s.fee_base + s.fee_priority + s.tip + s.front_end_fee)::float8 / 1e9,
		coalesce(b.sol_usd,
			(select u.price from sol_usd u where u.minute between s.block_time - interval '1 day' and s.block_time order by u.minute desc limit 1),
			(select c.close from cg_candles c where c.pool_address = $3 and c.currency = 'usd' and c.timeframe in ('hour', 'day') and c.close > 0
				and c.ts between s.block_time - interval '1 day' and s.block_time order by c.ts desc limit 1), 0)
		from swaps s left join benchmarks b on b.swap_id = s.id
		where s.wallet_id = $1 and s.block_time <= $2`, wl.ID, rg.To, s.Engine.Cfg.SOLUSDPool)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	for rows.Next() {
		var e pnl.Event
		var quote string
		var q float64
		if err := rows.Scan(&e.At, &e.Mint, &e.Kind, &e.Qty, &quote, &q, &e.Fees, &e.SOLUSD); err != nil {
			rows.Close()
			s.dbFail(w, err)
			return
		}
		switch {
		// a trade for another token is stored with no SOL side: its value is not known
		case quote == swaps.WSOL && q > 0:
			e.SOL = &q
		case (quote == swaps.USDC || quote == swaps.USDT) && q > 0 && e.SOLUSD > 0:
			v := q / e.SOLUSD
			e.SOL = &v
		}
		events = append(events, e)
	}
	rows.Close()
	rows, err = s.DB.Query(ctx, `select at, mint, kind, abs(amount_raw)::float8 / power(10, decimals) from ledger
		where wallet_id = $1 and mint <> '' and kind in ('transfer_in', 'transfer_out') and at <= $2`, wl.ID, rg.To)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	for rows.Next() {
		var e pnl.Event
		var kind string
		if err := rows.Scan(&e.At, &e.Mint, &kind, &e.Qty); err != nil {
			rows.Close()
			s.dbFail(w, err)
			return
		}
		e.Kind = map[string]string{"transfer_in": "in", "transfer_out": "out"}[kind]
		events = append(events, e)
	}
	rows.Close()

	// prices now: refreshed in the background when older than an hour, so
	// the page answers at once with the last prices and asks again after
	marking := s.markHeld(ctx, wl.ID)
	// prices now: each held token's dollar price over SOL's
	var solNow float64
	var solAt *time.Time
	_ = s.DB.QueryRow(ctx, `select price, minute from sol_usd order by minute desc limit 1`).Scan(&solNow, &solAt)
	priceNow := map[string]float64{}
	var markedAt *time.Time
	if solNow > 0 {
		rows, err = s.DB.Query(ctx, `select mint, mark_usd, marked_at from positions where wallet_id = $1 and mark_usd > 0`, wl.ID)
		if err == nil {
			for rows.Next() {
				var m string
				var v float64
				var at *time.Time
				if rows.Scan(&m, &v, &at) == nil {
					priceNow[m] = v / solNow
					if at != nil && (markedAt == nil || at.After(*markedAt)) {
						markedAt = at
					}
				}
			}
			rows.Close()
		}
	}

	res := pnl.Compute(events, rg.From, rg.To, priceNow, solNow)
	toks := make([]pnlToken, 0, len(res.Tokens))
	for _, t := range res.Tokens {
		var sym, name *string
		_ = s.DB.QueryRow(ctx, `select symbol, name from tokens where mint = $1`, t.Mint).Scan(&sym, &name)
		toks = append(toks, pnlToken{Token: t, Symbol: pipeline.CleanSymbolPtr(sym), Name: pipeline.CleanSymbolPtr(name)})
	}
	var winRate *float64
	if n := res.Wins + res.Losses; n > 0 {
		v := math.Round(float64(res.Wins)/float64(n)*1000) / 10
		winRate = &v
	}
	ok(w, map[string]any{
		"wallet": wl, "range": s.shownRange(ctx, r, wl, rg),
		"totals": map[string]any{"realised_sol": res.Realised, "unrealised_sol": res.Unrealised, "total_sol": res.Total,
			"realised_usd": res.RealUSD, "unrealised_usd": res.UnrealUSD, "total_usd": res.TotalUSD,
			"fees_sol": res.FeesSOL, "bought_sol": res.BoughtSOL, "sold_sol": res.SoldSOL, "trades": res.Trades,
			"tokens": len(res.Tokens), "wins": res.Wins, "losses": res.Losses, "win_rate_pct": winRate, "no_price": res.NoPrice,
			"received_sold_sol": res.ReceivedSoldSOL},
		"tokens": toks, "by_day": res.Days, "priced_at": markedAt, "sol_usd_now": solNow, "pricing_now": marking,
		"words": "Average cost per token. On sales: what sells in the period got, less the average cost of the units sold and the fees and tips of the period's trades. " +
			"On what is held: tokens bought and still held, at the price now, less their cost. Tokens sent to the wallet are apart: what they sold for is not trading profit.",
	})
}

// markHeld refreshes the prices now of a wallet's held tokens in the
// background, one refresh a wallet at a time. It reports whether one runs.
func (s *Server) markHeld(ctx context.Context, id int64) bool {
	if _, busy := s.marking.LoadOrStore(id, true); busy {
		return true
	}
	stale, err := s.Engine.HeldStale(ctx, id, time.Hour)
	if err != nil || !stale {
		s.marking.Delete(id)
		return false
	}
	go func() {
		defer s.marking.Delete(id)
		mctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if err := s.Engine.MarkHeld(mctx, id, time.Hour); err != nil {
			s.logf("prices now for wallet %d: %v", id, err)
		}
	}()
	return true
}
