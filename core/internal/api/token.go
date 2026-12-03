package api

import (
	"fmt"
	"net/http"
	"time"

	"github.com/mide-clp/tare/internal/pipeline"
)

// tokenView is H3 One token: GET /api/wallets/{id}/tokens/{mint}: what the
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
	// the market price from the pools' stored trades: the earliest and the
	// latest Tare holds between the first and the last trade (a swap left
	// unpriced has none fetched around it, so the times are given)
	first, last := rows[0].At, rows[len(rows)-1].At
	var move map[string]any
	var at0, at1 time.Time
	var p0, p1 *float64
	price := `select block_time, case when from_token = $2 then price_from_usd else price_to_usd end from cg_trades
		where pool_address = any($1) and (from_token = $2 or to_token = $2) and not anomalous
		and block_time between $3 and $4 order by block_time %s limit 1`
	from, to := first.Add(-time.Hour), last.Add(time.Hour)
	e0 := s.DB.QueryRow(ctx, fmt.Sprintf(price, "asc"), ps, mint, from, to).Scan(&at0, &p0)
	e1 := s.DB.QueryRow(ctx, fmt.Sprintf(price, "desc"), ps, mint, from, to).Scan(&at1, &p1)
	if e0 == nil && e1 == nil && p0 != nil && p1 != nil && *p0 > 0 && at1.Sub(at0) >= time.Hour {
		move = map[string]any{"from": at0, "to": at1, "price_from_usd": *p0, "price_to_usd": *p1,
			"pct": 100 * (*p1 - *p0) / *p0, "words": "The market price over the span of your trades of it."}
	}
	ok(w, map[string]any{
		"wallet": wl, "range": rg, "mint": mint, "symbol": sym, "name": name,
		"trades": len(rows), "buys": buys, "sells": sells, "first_at": first, "last_at": last,
		"totals": totals(rows), "position": position, "price_move": move,
		"data_source": "Data by CoinGecko API",
	})
}
