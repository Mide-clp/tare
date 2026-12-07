package api

import (
	"net/http"
	"time"

	"github.com/mide-clp/tare/internal/pipeline"
)

// tokenView is One token: GET /api/wallets/{id}/tokens/{mint}: what the
// report's trades of one token cost, the position Tare keeps for it, and how
// far its market price moved between the first and the last of those trades.
// The trades themselves are GET /api/wallets/{id}/swaps?mint=.
func (s *Server) tokenView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	mint := r.PathValue("mint")
	rg := rangeOf(r, wl)
	rows, err := s.swapRows(ctx, `where s.wallet_id = $1 and s.block_time between $2 and $3 and s.mint = $4 order by s.block_time, s.id`,
		wl.ID, rg.From, rg.To, mint)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	if len(rows) == 0 {
		fail(w, http.StatusNotFound, "no_trades", "This report has no trades of that token.")
		return
	}
	var sym, name *string
	_ = s.DB.QueryRow(ctx, `select symbol, name from tokens where mint = $1`, mint).Scan(&sym, &name)
	sym, name = pipeline.CleanSymbolPtr(sym), pipeline.CleanSymbolPtr(name)
	var position map[string]any
	var state string
	var qty float64
	var cost, real, mark *float64
	if err := s.DB.QueryRow(ctx, `select state, qty_raw::float8 / power(10, decimals), cost_usd, realised_usd, mark_usd
		from positions where wallet_id = $1 and mint = $2`, wl.ID, mint).Scan(&state, &qty, &cost, &real, &mark); err == nil {
		position = map[string]any{"state": state, "qty": qty, "cost_usd": cost, "realised_usd": real, "mark_usd": mark}
	}
	buys, sells := 0, 0
	var ps []string
	seen := map[string]bool{}
	for _, x := range rows {
		if x.Side == "buy" {
			buys++
		} else {
			sells++
		}
		if x.PoolAddress != nil && !seen[*x.PoolAddress] {
			seen[*x.PoolAddress] = true
			ps = append(ps, *x.PoolAddress)
		}
	}
	// the market price at the user's own first and last trade of it: the
	// pools' stored trade nearest each (within 15 minutes), so the move is the
	// one the user lived through, not the hours around it
	// (the first and last priced ones: Tare fetched the pool's trades around those)
	var first, last time.Time
	for _, x := range rows {
		if x.priced() {
			if first.IsZero() {
				first = x.At
			}
			last = x.At
		}
	}
	var move map[string]any
	var at0, at1 time.Time
	var p0, p1 *float64
	price := `select block_time, case when from_token = $2 then price_from_usd else price_to_usd end from cg_trades
		where pool_address = any($1) and (from_token = $2 or to_token = $2) and not anomalous
		and block_time between $3::timestamptz - interval '15 minutes' and $3::timestamptz + interval '15 minutes'
		order by abs(extract(epoch from block_time - $3::timestamptz)) limit 1`
	e0 := s.mkt(wl).QueryRow(ctx, price, ps, mint, first).Scan(&at0, &p0)
	e1 := s.mkt(wl).QueryRow(ctx, price, ps, mint, last).Scan(&at1, &p1)
	if e0 == nil && e1 == nil && p0 != nil && p1 != nil && *p0 > 0 && last.Sub(first) >= 5*time.Minute && at1.After(at0) {
		move = map[string]any{"from": at0, "to": at1, "price_from_usd": *p0, "price_to_usd": *p1,
			"pct": 100 * (*p1 - *p0) / *p0, "words": "The market price at your first and at your last trade of it."}
	}
	// the price over the period, hour by hour, in SOL: the last minute candle
	// of each hour that Tare holds for the pool most of these trades were in
	// (no call is made for it; an hour with no candle is left out)
	type point struct {
		At       time.Time `json:"at"`
		PriceSOL float64   `json:"price_sol"`
	}
	series := []point{}
	if main := mainPool(rows); main != "" {
		if pr, err := s.mkt(wl).Query(ctx, `with h as (select distinct on (date_trunc('hour', ts)) ts, close from cg_candles
			where pool_address = $1 and timeframe = 'minute' and currency = 'usd' and close > 0 and ts between $2 and $3
			order by date_trunc('hour', ts), ts desc)
			select date_trunc('hour', h.ts), h.close / u.price from h
			join lateral (select price from sol_usd where minute <= h.ts and minute > h.ts - interval '1 hour' and price > 0 order by minute desc limit 1) u on true
			order by 1`, main, rg.From, rg.To); err == nil {
			for pr.Next() {
				var p point
				if pr.Scan(&p.At, &p.PriceSOL) == nil {
					series = append(series, p)
				}
			}
			pr.Close()
		}
	}
	ok(w, map[string]any{
		"series": series,
		"wallet": wl, "range": rg, "mint": mint, "symbol": sym, "name": name,
		"trades": len(rows), "buys": buys, "sells": sells, "first_at": first, "last_at": last,
		"totals": totals(rows), "position": position, "price_move": move,
		"data_source": dataCredit,
	})
}

// mainPool is the pool most of the trades went through, "" with none.
func mainPool(rows []SwapRow) string {
	n := map[string]int{}
	best := ""
	for _, x := range rows {
		if x.PoolAddress == nil {
			continue
		}
		n[*x.PoolAddress]++
		if best == "" || n[*x.PoolAddress] > n[best] {
			best = *x.PoolAddress
		}
	}
	return best
}
