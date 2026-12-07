package api

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/mide-clp/tare/internal/pipeline"
	pnlpkg "github.com/mide-clp/tare/internal/pnl"
)

type txRow struct {
	Signature    string    `json:"signature"`
	At           time.Time `json:"at"`
	Slot         int64     `json:"slot"`
	Kind         string    `json:"kind"`
	Failed       bool      `json:"failed"`
	FeeSOL       float64   `json:"fee_sol"`
	PrioritySOL  *float64  `json:"priority_sol"`
	TipSOL       float64   `json:"tip_sol"`
	SOLDelta     float64   `json:"sol_delta"`
	Symbol       *string   `json:"symbol"`
	Mint         *string   `json:"mint"`
	TokenDelta   *string   `json:"token_delta"`
	Decimals     *int      `json:"decimals"`
	Venue        *string   `json:"venue"`
	Router       *string   `json:"router"`
	Counterparty *string   `json:"counterparty"`
}

// txKinds are the kinds the transactions list can filter on.
var txKinds = map[string]bool{"swap": true, "transfer_in": true, "transfer_out": true, "failed": true, "other": true}

const txSQL = `with t as (
  select x.signature, x.block_time, x.slot, x.failed, x.fee_lamports, x.sol_delta,
    sw.mint as sw_mint, sw.side, sw.token_raw, sw.token_decimals, sw.venue, sw.router, sw.fee_priority,
    lg.kind as lkind, lg.mint as lmint, lg.amount_raw as lraw, lg.decimals as ldec, lg.counterparty_hash,
    coalesce((select -sum(l.amount_raw) from ledger l where l.wallet_id = x.wallet_id and l.signature = x.signature and l.kind = 'tip'), 0)::bigint as tip,
    case when x.failed then 'failed' when sw.mint is not null then 'swap' when lg.kind is not null then lg.kind else 'other' end as kind
  from txs x
  left join lateral (select * from swaps s where s.wallet_id = x.wallet_id and s.signature = x.signature order by s.id limit 1) sw on true
  left join lateral (select * from ledger l where l.wallet_id = x.wallet_id and l.signature = x.signature
    and l.kind in ('transfer_in', 'transfer_out') order by (l.mint = '') desc, l.id limit 1) lg on true
  where x.wallet_id = $1 and x.block_time between $2 and $3
)
select t.signature, t.block_time, t.slot, t.kind, t.failed, t.fee_lamports, t.fee_priority, t.tip, t.sol_delta,
  tk.symbol, coalesce(t.sw_mint, nullif(t.lmint, '')),
  case when t.sw_mint is not null then (case when t.side = 'sell' then '-' else '' end) || t.token_raw::text
       when t.lmint <> '' then t.lraw::text end,
  coalesce(t.token_decimals, case when t.lmint <> '' then t.ldec end), t.venue, t.router, t.counterparty_hash
from t left join tokens tk on tk.mint = coalesce(t.sw_mint, nullif(t.lmint, ''))`

func (s *Server) txRows(ctx context.Context, wl Wallet, rg Range, kind string, limit, offset int) ([]txRow, int, error) {
	args := []any{wl.ID, rg.From, rg.To}
	cond := ""
	if kind != "" {
		args = append(args, kind)
		cond = ` where t.kind = $4`
	}
	var total int
	if err := s.DB.QueryRow(ctx, `select count(*) from (`+txSQL+cond+`) q`, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	page := ""
	if limit > 0 {
		page = fmt.Sprintf(" limit %d offset %d", limit, offset)
	}
	rows, err := s.DB.Query(ctx, txSQL+cond+` order by t.slot desc, t.signature`+page, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []txRow{}
	for rows.Next() {
		var x txRow
		var fee, tip, delta int64
		var prio *int64
		if err := rows.Scan(&x.Signature, &x.At, &x.Slot, &x.Kind, &x.Failed, &fee, &prio, &tip, &delta, &x.Symbol, &x.Mint,
			&x.TokenDelta, &x.Decimals, &x.Venue, &x.Router, &x.Counterparty); err != nil {
			return nil, 0, err
		}
		x.Symbol = pipeline.CleanSymbolPtr(x.Symbol)
		x.FeeSOL, x.TipSOL, x.SOLDelta = float64(fee)/1e9, float64(tip)/1e9, float64(delta)/1e9
		if prio != nil {
			v := float64(*prio) / 1e9
			x.PrioritySOL = &v
		}
		out = append(out, x)
	}
	return out, total, rows.Err()
}

func (s *Server) txs(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	kind := r.URL.Query().Get("kind")
	if !txKinds[kind] {
		kind = ""
	}
	rows, total, err := s.txRows(r.Context(), wl, rangeOf(r, wl), kind, intParam(r, "limit", 50, 1, 500), intParam(r, "offset", 0, 0, 1<<30))
	if err != nil {
		s.dbFail(w, err)
		return
	}
	ok(w, map[string]any{"rows": rows, "total": total})
}

func (s *Server) txsCSV(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	rows, _, err := s.txRows(r.Context(), wl, rangeOf(r, wl), "", 0, 0)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	cw := csvStart(w, fmt.Sprintf("tare-transactions-wallet-%d.csv", wl.ID))
	_ = cw.Write([]string{"time_utc", "signature", "slot", "kind", "failed", "fee_sol", "priority_sol", "tip_sol", "sol_change",
		"token", "mint", "token_change_raw", "token_decimals", "venue", "router", "counterparty_hash"})
	for _, x := range rows {
		dec := ""
		if x.Decimals != nil {
			dec = strconv.Itoa(*x.Decimals)
		}
		_ = cw.Write([]string{x.At.UTC().Format(time.RFC3339), x.Signature, strconv.FormatInt(x.Slot, 10), x.Kind, strconv.FormatBool(x.Failed),
			strconv.FormatFloat(x.FeeSOL, 'f', 9, 64), fmtF(x.PrioritySOL, 9), strconv.FormatFloat(x.TipSOL, 'f', 9, 64),
			strconv.FormatFloat(x.SOLDelta, 'f', 9, 64), fmtS(x.Symbol), fmtS(x.Mint), fmtS(x.TokenDelta), dec,
			fmtS(x.Venue), fmtS(x.Router), fmtS(x.Counterparty)})
	}
	cw.Flush()
}

// --- summary (Your wallet)

func (s *Server) summary(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	ctx := r.Context()
	rg := rangeOf(r, wl)
	args := []any{wl.ID, rg.From, rg.To}

	swapRows, err := s.swapRows(ctx, `where s.wallet_id = $1 and s.block_time between $2 and $3 order by s.block_time, s.id`, args...)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	ct, err := s.fullTotals(ctx, wl.ID, swapRows, rg.From, rg.To, true)
	if err != nil {
		s.dbFail(w, err)
		return
	}

	// Money in and out: SOL transfers plus the SOL side of swaps.
	type tot struct {
		SOLIn, SOLOut, TransfersIn, TransfersOut, FeesSOL, TipsSOL, NetSOL, CostSOL, CostUSD float64
		CostBps                                                                              *float64
		Txs, Swaps, Priced, LeftOut                                                          int
	}
	var t tot
	err = s.DB.QueryRow(ctx, `select
		coalesce(sum(amount_raw) filter (where kind = 'transfer_in' and mint = ''), 0)::float8 / 1e9,
		coalesce(-sum(amount_raw) filter (where kind = 'transfer_out' and mint = ''), 0)::float8 / 1e9,
		coalesce(-sum(amount_raw) filter (where kind = 'fee'), 0)::float8 / 1e9,
		coalesce(-sum(amount_raw) filter (where kind = 'tip'), 0)::float8 / 1e9
		from ledger where wallet_id = $1 and at between $2 and $3`, args...).Scan(&t.TransfersIn, &t.TransfersOut, &t.FeesSOL, &t.TipsSOL)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	var swapIn, swapOut float64
	_ = s.DB.QueryRow(ctx, `select coalesce(sum(quote_raw) filter (where side = 'sell'), 0)::float8 / 1e9,
		coalesce(sum(quote_raw) filter (where side = 'buy'), 0)::float8 / 1e9
		from swaps where wallet_id = $1 and block_time between $2 and $3 and quote_mint = $4`, wl.ID, rg.From, rg.To, solMint).Scan(&swapIn, &swapOut)
	t.SOLIn, t.SOLOut = t.TransfersIn+swapIn, t.TransfersOut+swapOut
	_ = s.DB.QueryRow(ctx, `select count(*), coalesce(sum(sol_delta), 0)::float8 / 1e9 from txs where wallet_id = $1 and block_time between $2 and $3`, args...).
		Scan(&t.Txs, &t.NetSOL)
	t.Swaps, t.Priced, t.LeftOut, t.CostSOL, t.CostUSD, t.CostBps = ct.Swaps, ct.Priced, ct.LeftOut, ct.CostSOL, ct.CostUSD, ct.CostBps

	// per day from the same swaps as the totals, so the days add up to them
	type dayCost struct {
		swaps int
		cost  float64
	}
	swapDays := map[string]*dayCost{}
	for _, x := range swapRows {
		k := x.At.UTC().Format("2006-01-02")
		dc := swapDays[k]
		if dc == nil {
			dc = &dayCost{}
			swapDays[k] = dc
		}
		dc.swaps++
		dc.cost += x.fullSOL()
	}
	// failed transactions' fees, on the day they were paid
	if rows, err := s.DB.Query(ctx, `select date_trunc('day', block_time)::date::text, sum(fee_lamports)::float8 / 1e9 from txs
		where wallet_id = $1 and failed and fee_payer and route is not null and block_time between $2 and $3 group by 1`, args...); err == nil {
		for rows.Next() {
			var d string
			var v float64
			if rows.Scan(&d, &v) == nil {
				dc := swapDays[d]
				if dc == nil {
					dc = &dayCost{}
					swapDays[d] = dc
				}
				dc.cost += v
			}
		}
		rows.Close()
	}
	byDay := []map[string]any{}
	if rows, err := s.DB.Query(ctx, `select d::date::text,
		coalesce((select sum(amount_raw) from ledger l where l.wallet_id = $1 and l.kind = 'transfer_in' and l.mint = '' and l.at >= d and l.at < d + interval '1 day'), 0)::float8 / 1e9
		  + coalesce((select sum(quote_raw) from swaps s where s.wallet_id = $1 and s.side = 'sell' and s.quote_mint = $4 and s.block_time >= d and s.block_time < d + interval '1 day'), 0)::float8 / 1e9,
		coalesce((select -sum(amount_raw) from ledger l where l.wallet_id = $1 and l.kind = 'transfer_out' and l.mint = '' and l.at >= d and l.at < d + interval '1 day'), 0)::float8 / 1e9
		  + coalesce((select sum(quote_raw) from swaps s where s.wallet_id = $1 and s.side = 'buy' and s.quote_mint = $4 and s.block_time >= d and s.block_time < d + interval '1 day'), 0)::float8 / 1e9,
		(select count(*) from txs x where x.wallet_id = $1 and x.block_time >= d and x.block_time < d + interval '1 day')::int,
		coalesce((select -sum(amount_raw) from ledger l where l.wallet_id = $1 and l.kind = 'fee' and l.at >= greatest(d, $2::timestamptz) and l.at < d + interval '1 day' and l.at <= $3), 0)::float8 / 1e9
		from generate_series(date_trunc('day', $2::timestamptz), $3::timestamptz, interval '1 day') d order by d`, wl.ID, rg.From, rg.To, solMint); err == nil {
		for rows.Next() {
			var d string
			var in, out, fee float64
			var n int
			if rows.Scan(&d, &in, &out, &n, &fee) == nil {
				dc := swapDays[d]
				if dc == nil {
					dc = &dayCost{}
				}
				byDay = append(byDay, map[string]any{"day": d, "sol_in": in, "sol_out": out, "txs": n,
					"swaps": dc.swaps, "cost_sol": dc.cost, "fees_sol": fee})
			}
		}
		rows.Close()
	}

	balance := []map[string]any{}
	if rows, err := s.DB.Query(ctx, `select distinct on (date_trunc('day', block_time)) date_trunc('day', block_time)::date::text, sol_after::float8 / 1e9
		from txs where wallet_id = $1 and block_time between $2 and $3 and sol_after is not null
		order by date_trunc('day', block_time), slot desc, signature desc`, args...); err == nil {
		for rows.Next() {
			var d string
			var v float64
			if rows.Scan(&d, &v) == nil {
				balance = append(balance, map[string]any{"day": d, "sol": v})
			}
		}
		rows.Close()
	}

	// One result: each token's result is the SOL from its sells less the SOL
	// into its buys and those trades' fees, in the period; the headline is
	// their sum, so the two always agree. Costs come from the same swaps.
	var money struct {
		NetSOL, BoughtSOL, SoldSOL, FeesSOL float64
	}
	costByMint := map[string]float64{}
	for _, x := range swapRows {
		costByMint[x.Mint] += x.fullSOL()
	}
	var costClosed, closedNet float64
	var closedTrades, closedTokens int
	tradesByMint, pricedByMint := map[string]int{}, map[string]int{}
	for _, x := range swapRows {
		tradesByMint[x.Mint]++
		if x.priced() {
			pricedByMint[x.Mint]++
		}
	}
	// the period's one set of numbers (Profit and loss's): bought, sold, fees
	// and result, in all and for each token; a token sold in full has its
	// result from it too, so the part on those tokens is a part of the one result
	var figs *Figures
	booked := map[string]*pnlpkg.Token{}
	if bk, err := s.book(ctx, wl, rg); err == nil {
		f := bk.figures()
		figs = &f
		for _, x := range bk.Res.Tokens {
			booked[x.Mint] = x
		}
	}
	counted := map[string]bool{}
	pnl := []map[string]any{}
	missing := []string{}
	unmarked := 0
	if rows, err := s.DB.Query(ctx, `select p.mint, t.symbol, t.name, p.state, p.qty_raw::text, p.qty_raw::float8 / power(10, p.decimals), p.decimals,
		p.cost_usd, p.realised_usd,
		-- a price now only from pools with real money in them, the holding a small part of it (as on Profit and loss)
		case when p.reserve_usd >= $5 and p.mark_usd * p.qty_raw::float8 / power(10, p.decimals) <= $6 * p.reserve_usd then p.mark_usd end, p.marked_at,
		coalesce(m.bought, 0), coalesce(m.sold, 0), coalesce(m.fees, 0)
		from positions p left join tokens t on t.mint = p.mint
		left join (select mint, sum(quote_raw) filter (where side = 'buy')::float8 / 1e9 bought, sum(quote_raw) filter (where side = 'sell')::float8 / 1e9 sold,
			sum(fee_base + fee_priority + tip + front_end_fee)::float8 / 1e9 fees
			from swaps where wallet_id = $1 and quote_mint = $2 and block_time between $3 and $4 group by mint) m on m.mint = p.mint
		where p.wallet_id = $1 order by p.realised_usd desc nulls last, p.mint`, wl.ID, solMint, rg.From, rg.To, pnlpkg.MinReserveUSD, pnlpkg.MaxShareOfReserve); err == nil {
		for rows.Next() {
			var mint, state, qty string
			var sym, name *string
			var q float64
			var dec int
			var cost, real, mark *float64
			var markedAt *time.Time
			var bought, sold, fees float64
			if rows.Scan(&mint, &sym, &name, &state, &qty, &q, &dec, &cost, &real, &mark, &markedAt, &bought, &sold, &fees) != nil {
				continue
			}
			sym, name = pipeline.CleanSymbolPtr(sym), pipeline.CleanSymbolPtr(name)
			result := sold - bought - fees
			if figs != nil {
				bought, sold, fees, result = 0, 0, 0, 0
				if x := booked[mint]; x != nil {
					bought, sold, fees, result = x.BoughtSOL, x.SoldSOL, x.FeesSOL, x.Total
				}
			}
			counted[mint] = true
			tc := costByMint[mint]
			// a token that arrived by transfer was never bought: its sales
			// are not a result, so it stays out of the money figures
			inMoney := state != "inherited"
			if inMoney {
				money.NetSOL += result
				money.BoughtSOL += bought
				money.SoldSOL += sold
				money.FeesSOL += fees
				if state == "closed" {
					costClosed += tc
					closedNet += result
					closedTrades += tradesByMint[mint]
					closedTokens++
				}
			}
			// Only a token sold in full has a result, so the rows add up to the
			// headline; one still held has lost or made nothing yet.
			var rowResult any
			if state == "closed" || !inMoney {
				rowResult = result
			}
			var avg, unreal any
			if cost != nil && q > 0 {
				avg = *cost / q
			}
			if mark != nil && cost != nil && q > 0 {
				unreal = *mark*q - *cost
			}
			if q > 0 && mark == nil {
				unmarked++
			}
			pnl = append(pnl, map[string]any{"mint": mint, "symbol": sym, "name": name, "state": state, "bought_sol": bought, "sold_sol": sold,
				"qty": qty, "decimals": dec, "avg_cost_usd": avg, "realised_usd": real, "unrealised_usd": unreal, "mark_usd": mark,
				"marked_at": markedAt, "cost_sol": tc, "trades": tradesByMint[mint], "priced": pricedByMint[mint], "fees_sol": fees, "result_sol": rowResult, "in_money": inMoney,
				"why_not_counted": map[bool]any{true: nil, false: "This token was sent to you, not bought here. Tare does not know what it cost you."}[inMoney]})
		}
		rows.Close()
	}
	// swaps of tokens with no position row (none expected) still count, as "other"
	var oBought, oSold, oFees float64
	oTrades := 0
	if rows, err := s.DB.Query(ctx, `select mint, coalesce(sum(quote_raw) filter (where side = 'buy'), 0)::float8 / 1e9,
		coalesce(sum(quote_raw) filter (where side = 'sell'), 0)::float8 / 1e9, sum(fee_base + fee_priority + tip + front_end_fee)::float8 / 1e9
		from swaps where wallet_id = $1 and quote_mint = $2 and block_time between $3 and $4 group by mint`, wl.ID, solMint, rg.From, rg.To); err == nil {
		for rows.Next() {
			var m string
			var b, so, f float64
			if rows.Scan(&m, &b, &so, &f) == nil && !counted[m] {
				oBought, oSold, oFees = oBought+b, oSold+so, oFees+f
				oTrades += tradesByMint[m]
			}
		}
		rows.Close()
	}
	if oBought != 0 || oSold != 0 {
		r := oSold - oBought - oFees
		money.NetSOL += r
		money.BoughtSOL += oBought
		money.SoldSOL += oSold
		money.FeesSOL += oFees
		pnl = append(pnl, map[string]any{"mint": nil, "symbol": "other", "state": "other", "bought_sol": oBought, "sold_sol": oSold,
			"fees_sol": oFees, "result_sol": r, "trades": oTrades})
	}
	if unmarked > 0 {
		missing = append(missing, fmt.Sprintf("Prices now: CoinGecko gave no price for %d token(s) you hold, so their open profit is blank.", unmarked))
	}
	if ct.Pending > 0 {
		missing = append(missing, fmt.Sprintf("%d swaps are still being priced.", ct.Pending))
	}
	var skipped int
	_ = s.DB.QueryRow(ctx, `select txs_skipped from wallets where id = $1`, wl.ID).Scan(&skipped)
	if skipped > 0 {
		missing = append(missing, fmt.Sprintf("%d transactions could not be read, so they are in no total.", skipped))
	}
	if wl.Status == "error" && wl.StatusNote != nil {
		missing = append(missing, *wl.StatusNote)
	}

	byKind := []map[string]any{}
	if rows, err := s.DB.Query(ctx, `select kind, count(distinct signature)::int, coalesce(abs(sum(amount_raw) filter (where mint = '')), 0)::float8 / 1e9
		from ledger where wallet_id = $1 and at between $2 and $3 group by kind order by count(*) desc`, args...); err == nil {
		for rows.Next() {
			var k string
			var n int
			var v float64
			if rows.Scan(&k, &n, &v) == nil {
				if k == "swap" {
					v = swapIn + swapOut
				}
				byKind = append(byKind, map[string]any{"kind": k, "count": n, "sol": v})
			}
		}
		rows.Close()
	}

	byVenue := []map[string]any{}
	for _, g := range groupBy(swapRows, venueOf) {
		byVenue = append(byVenue, map[string]any{"venue": g.Key, "count": g.N, "volume_sol": g.VolumeSOL})
	}

	byCp := []map[string]any{}
	if rows, err := s.DB.Query(ctx, `select counterparty_hash, count(*)::int,
		coalesce(sum(amount_raw) filter (where kind = 'transfer_in' and mint = ''), 0)::float8 / 1e9,
		coalesce(-sum(amount_raw) filter (where kind = 'transfer_out' and mint = ''), 0)::float8 / 1e9
		from ledger where wallet_id = $1 and at between $2 and $3 and counterparty_hash is not null
		group by counterparty_hash order by count(*) desc limit 20`, args...); err == nil {
		for rows.Next() {
			var h string
			var n int
			var in, out float64
			if rows.Scan(&h, &n, &in, &out) == nil {
				byCp = append(byCp, map[string]any{"counterparty": h, "label": nil, "count": n, "sol_in": in, "sol_out": out})
			}
		}
		rows.Close()
	}

	// Fees: the network fee of every transaction the wallet paid, with the
	// priority part of swaps shown on its own; tips; front-end fees.
	var netAll, prio, feFee float64
	var netN, prioN, tipN, feN int
	_ = s.DB.QueryRow(ctx, `select coalesce(sum(fee_lamports), 0)::float8 / 1e9, count(*) filter (where fee_lamports > 0)::int
		from txs where wallet_id = $1 and block_time between $2 and $3`, args...).Scan(&netAll, &netN)
	_ = s.DB.QueryRow(ctx, `select coalesce(sum(fee_priority), 0)::float8 / 1e9, count(*) filter (where fee_priority > 0)::int,
		count(*) filter (where tip > 0)::int, coalesce(sum(front_end_fee), 0)::float8 / 1e9, count(*) filter (where front_end_fee > 0)::int
		from swaps where wallet_id = $1 and block_time between $2 and $3`, args...).Scan(&prio, &prioN, &tipN, &feFee, &feN)
	fees := []map[string]any{
		{"kind": "network", "sol": netAll - prio, "count": netN},
		{"kind": "priority", "sol": prio, "count": prioN},
		{"kind": "tip", "sol": t.TipsSOL, "count": tipN},
		{"kind": "front_end", "sol": feFee, "count": feN},
	}

	largest := []map[string]any{}
	if rows, err := s.DB.Query(ctx, `select x.signature, x.block_time, x.sol_delta::float8 / 1e9,
		case when x.failed then 'failed' when exists (select 1 from swaps s where s.wallet_id = x.wallet_id and s.signature = x.signature) then 'swap'
		     else coalesce((select l.kind from ledger l where l.wallet_id = x.wallet_id and l.signature = x.signature and l.kind like 'transfer%' limit 1), 'other') end,
		(select t.symbol from swaps s join tokens t on t.mint = s.mint where s.wallet_id = x.wallet_id and s.signature = x.signature limit 1)
		from txs x where x.wallet_id = $1 and x.block_time between $2 and $3 order by abs(x.sol_delta) desc, x.slot desc limit 5`, args...); err == nil {
		for rows.Next() {
			var sig, kind string
			var at time.Time
			var v float64
			var sym *string
			if rows.Scan(&sig, &at, &v, &kind, &sym) == nil {
				largest = append(largest, map[string]any{"signature": sig, "at": at, "kind": kind, "sol": v, "symbol": pipeline.CleanSymbolPtr(sym)})
			}
		}
		rows.Close()
	}

	// the money figures are the period's one set of numbers (Profit and loss's)
	if figs != nil {
		money.BoughtSOL, money.SoldSOL, money.FeesSOL, money.NetSOL = figs.BoughtSOL, figs.SoldSOL, figs.FeesSOL, figs.Total
	}
	ok(w, map[string]any{
		"wallet": wl, "range": s.shownRange(r.Context(), r, wl, rg), "figures": figs,
		"totals": map[string]any{"sol_in": t.SOLIn, "sol_out": t.SOLOut, "transfers_in_sol": t.TransfersIn, "transfers_out_sol": t.TransfersOut,
			"fees_sol": t.FeesSOL, "tips_sol": t.TipsSOL, "net_sol": t.NetSOL, "txs": t.Txs, "swaps": t.Swaps,
			"cost_sol": t.CostSOL, "cost_sol_all": t.CostSOL, "cost_sol_closed": costClosed, "cost_usd": t.CostUSD, "cost_bps": t.CostBps, "priced": t.Priced, "left_out": t.LeftOut,
			"volume_sol": ct.VolumeSOL, "impact_sol": ct.ImpactSOL},
		"money": map[string]any{"all": map[string]any{"net_sol": money.NetSOL, "bought_sol": money.BoughtSOL, "sold_sol": money.SoldSOL,
			"fees_sol": money.FeesSOL, "cost_sol_all": t.CostSOL, "cost_sol_closed": costClosed, "failed_sol": ct.FailedSOL},
			"closed": map[string]any{"net_sol": closedNet, "cost_sol": costClosed, "before_costs_sol": closedNet + costClosed,
				"trades": closedTrades, "tokens": closedTokens},
			"words": "all is the period's figures (as on Profit and loss). closed is the part of the result on tokens bought and sold in full in the period, at average cost; " +
				"the rest of the result is on tokens still held, part sold, or of unknown cost. cost_sol_all is the full cost: every token's cost plus failed_sol, the fees of failed transactions, which belong to no token; cost_sol_closed only tokens you have fully sold."},
		"by_day": byDay, "balance": balance, "pnl_by_token": pnl, "by_kind": byKind, "by_venue": byVenue,
		"by_counterparty": byCp, "fees": fees, "largest": largest, "missing": missing,
	})
}
