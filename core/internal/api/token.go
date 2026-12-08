package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/mide-clp/tare/internal/pipeline"
)

// tokenView is One token: GET /api/wallets/{id}/tokens/{token}, the token
// named by its mint, symbol or name: what the report's trades of it in the
// period cost, the position Tare keeps for it, and how far its market price
// moved between the first and the last of those trades. A token the report
// traded only outside the period answers with no trades and when it was
// traded (ever), so the page can say so. The trades themselves are
// GET /api/wallets/{id}/swaps?mint=.
func (s *Server) tokenView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	mint, found, err := s.resolveToken(ctx, wl.ID, r.PathValue("mint"))
	if err != nil {
		s.dbFail(w, err)
		return
	}
	if !found {
		fail(w, http.StatusNotFound, "no_trades", "This report has no trades of that token.")
		return
	}
	rg := rangeOf(r, wl)
	rows, err := s.swapRows(ctx, `where s.wallet_id = $1 and s.block_time between $2 and $3 and s.mint = $4 order by s.block_time, s.id`,
		wl.ID, rg.From, rg.To, mint)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	var sym, name *string
	_ = s.DB.QueryRow(ctx, `select symbol, name from tokens where mint = $1`, mint).Scan(&sym, &name)
	sym, name = pipeline.CleanSymbolPtr(sym), pipeline.CleanSymbolPtr(name)
	label := "Unnamed token " + pipeline.Short(mint)
	if sym != nil {
		label = *sym
	} else if name != nil {
		label = *name
	}
	links := map[string]string{"explorer": SolscanBase + "/token/" + mint,
		"geckoterminal": "https://www.geckoterminal.com/solana/tokens/" + mint}
	// every trade of it the report holds, whatever the period
	var ever struct {
		N           int
		First, Last *time.Time
	}
	_ = s.DB.QueryRow(ctx, `select count(*)::int, min(block_time), max(block_time) from swaps where wallet_id = $1 and mint = $2`,
		wl.ID, mint).Scan(&ever.N, &ever.First, &ever.Last)
	everOut := map[string]any{"trades": ever.N, "first_at": ever.First, "last_at": ever.Last}
	if len(rows) == 0 {
		ok(w, map[string]any{"wallet": wl, "range": rg, "mint": mint, "symbol": sym, "name": name, "label": label, "links": links,
			"trades": 0, "buys": 0, "sells": 0, "totals": totals(rows), "series": []any{}, "ever": everOut, "data_source": dataCredit})
		return
	}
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
	// the first and last trade of it, priced or not: what the page shows
	var firstAt, lastAt time.Time
	for _, x := range rows {
		if firstAt.IsZero() || x.At.Before(firstAt) {
			firstAt = x.At
		}
		if x.At.After(lastAt) {
			lastAt = x.At
		}
		if x.priced() {
			if first.IsZero() || x.At.Before(first) {
				first = x.At
			}
			if x.At.After(last) {
				last = x.At
			}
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
		// in SOL, as the chart is: SOL's own dollar price moves too
		if s0, s1 := s.solUSDAt(ctx, wl, at0), s.solUSDAt(ctx, wl, at1); s0 > 0 && s1 > 0 {
			f, t := *p0/s0, *p1/s1
			move = map[string]any{"from": at0, "to": at1, "price_from_usd": *p0, "price_to_usd": *p1, "price_from_sol": f, "price_to_sol": t,
				"pct": 100 * (t - f) / f, "words": "The market price in SOL at your first and at your last trade of it."}
		}
	}
	// the price over the period, hour by hour, in SOL: each hour's close from
	// the pool most of these trades were in, from its minute candles where Tare
	// holds them, else its hourly candles (read pool by pool for the exits).
	// SOL's price in that hour comes from sol_usd, else the SOL/USDC pool's
	// hourly candles. No call is made for it; an hour with no candle is left out.
	type point struct {
		At       time.Time `json:"at"`
		PriceSOL float64   `json:"price_sol"`
	}
	series := []point{}
	solPool := ""
	if s.Engine != nil {
		solPool = s.Engine.Cfg.SOLUSDPool
	}
	if main := mainPool(rows); main != "" {
		if pr, err := s.mkt(wl).Query(ctx, `with c as (select distinct on (date_trunc('hour', ts)) date_trunc('hour', ts) h,
				case when timeframe = 'hour' then ts + interval '59 minutes' else ts end at_ts, close
			from cg_candles where pool_address = $1 and timeframe in ('minute', 'hour') and currency = 'usd' and close > 0 and ts between $2 and $3
			order by date_trunc('hour', ts), (timeframe = 'minute') desc, ts desc)
			select c.h, c.close / coalesce(u.price, v.close) from c
			left join lateral (select price from sol_usd where minute <= c.at_ts and minute > c.at_ts - interval '1 hour' and price > 0 order by minute desc limit 1) u on true
			left join lateral (select close from cg_candles where pool_address = $4 and timeframe = 'hour' and currency = 'usd' and close > 0
				and ts <= c.at_ts and ts > c.at_ts - interval '3 hours' order by ts desc limit 1) v on true
			where coalesce(u.price, v.close) > 0
			order by 1`, main, rg.From, rg.To, solPool); err == nil {
			for pr.Next() {
				var p point
				if pr.Scan(&p.At, &p.PriceSOL) == nil {
					series = append(series, p)
				}
			}
			pr.Close()
		}
	}
	// the token's trades may begin before the wallet's stored history: its
	// older transactions are read for it once, in the background, and the
	// page says so while they come
	if s.Engine != nil && (wl.Status == "ready" || wl.Status == "pricing") {
		go func(id int64, mint string) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			if n, err := s.Engine.ReadTokenHistory(ctx, id, mint); err != nil {
				s.logf("token history for wallet %d, %s: %v", id, pipeline.Short(mint), err)
			} else if n > 0 {
				s.logf("token history for wallet %d, %s: %d older transactions to read", id, pipeline.Short(mint), n)
			}
		}(wl.ID, mint)
	}
	var readingBack bool
	_ = s.DB.QueryRow(ctx, `select exists (select 1 from token_history h join wallets w on w.id = h.wallet_id where h.wallet_id = $1 and h.mint = $2
		and (h.listed_at is null or (h.queued > 0 and (w.status in ('queued', 'reading', 'pricing') or exists
			(select 1 from token_sigs k join sig_queue q on q.wallet_id = k.wallet_id and q.signature = k.signature where k.wallet_id = $1 and k.mint = $2)))))`,
		wl.ID, mint).Scan(&readingBack)
	ok(w, map[string]any{
		"reading_back": readingBack,
		"series":       series,
		"wallet":       wl, "range": rg, "mint": mint, "symbol": sym, "name": name, "label": label, "links": links, "ever": everOut,
		"trades": len(rows), "buys": buys, "sells": sells, "first_at": firstAt, "last_at": lastAt,
		"totals": totals(rows), "position": position, "price_move": move,
		"data_source": dataCredit,
	})
}

// resolveToken finds the token a page names among the report's traded
// tokens: by mint, else by symbol or name (cleaned, any case), the most
// traded first.
func (s *Server) resolveToken(ctx context.Context, walletID int64, arg string) (string, bool, error) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return "", false, nil
	}
	var n int
	if err := s.DB.QueryRow(ctx, `select count(*)::int from swaps where wallet_id = $1 and mint = $2`, walletID, arg).Scan(&n); err != nil {
		return "", false, err
	}
	if n > 0 {
		return arg, true, nil
	}
	rows, err := s.DB.Query(ctx, `select s.mint, t.symbol, t.name from swaps s left join tokens t on t.mint = s.mint
		where s.wallet_id = $1 group by s.mint, t.symbol, t.name order by count(*) desc, s.mint`, walletID)
	if err != nil {
		return "", false, err
	}
	defer rows.Close()
	want := strings.ToLower(pipeline.CleanSymbol(arg))
	if want == "" {
		return "", false, nil
	}
	byName := ""
	for rows.Next() {
		var m string
		var sym, name *string
		if rows.Scan(&m, &sym, &name) != nil {
			continue
		}
		if sym != nil && strings.ToLower(pipeline.CleanSymbol(*sym)) == want {
			return m, true, nil
		}
		if byName == "" && name != nil && strings.ToLower(pipeline.CleanSymbol(*name)) == want {
			byName = m
		}
	}
	return byName, byName != "", rows.Err()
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

// solUSDAt is SOL's dollar price nearest t: its minute price within 30
// minutes, else the SOL/USDC pool's or CoinGecko's hourly price within 90.
// 0 when none is stored.
func (s *Server) solUSDAt(ctx context.Context, wl Wallet, t time.Time) float64 {
	var v float64
	if s.mkt(wl).QueryRow(ctx, `select price from sol_usd where minute between $1::timestamptz - interval '30 minutes' and $1::timestamptz + interval '30 minutes'
		and price > 0 order by abs(extract(epoch from minute - $1::timestamptz)) limit 1`, t).Scan(&v) == nil && v > 0 {
		return v
	}
	pools := []string{pipeline.SOLCoin}
	if s.Engine != nil {
		pools = append([]string{s.Engine.Cfg.SOLUSDPool}, pools...)
	}
	if s.mkt(wl).QueryRow(ctx, `select close from cg_candles where pool_address = any($2) and timeframe = 'hour' and currency = 'usd' and close > 0
		and ts between $1::timestamptz - interval '90 minutes' and $1::timestamptz + interval '90 minutes'
		order by abs(extract(epoch from ts - $1::timestamptz)) limit 1`, t, pools).Scan(&v) == nil && v > 0 {
		return v
	}
	return 0
}
