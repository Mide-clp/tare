package api

import (
	"context"
	"encoding/csv"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/tare/internal/pipeline"
)

// SolscanBase is the explorer the drawer links to.
const SolscanBase = "https://solscan.io"

type tradePoint struct {
	TradeID string    `json:"trade_id"`
	At      time.Time `json:"at"`
	Block   int64     `json:"block_number"`
	Side    string    `json:"side"`
	SizeSOL *float64  `json:"size_sol"`
	Price   float64   `json:"price"`
	CostBps *float64  `json:"cost_bps,omitempty"`
	TxShort string    `json:"tx_hash_short"`
}

func shortSig(s string) string {
	if len(s) <= 10 {
		return s
	}
	return s[:4] + "…" + s[len(s)-3:]
}

// tradesOf reads a pool's stored trades with each one's price of mint in
// the unit the swap was compared in.
func (s *Server) tradesOf(ctx context.Context, db *pgxpool.Pool, x SwapRow, where string, args ...any) ([]tradePoint, error) {
	rows, err := db.Query(ctx, `select c.trade_id, c.block_time, c.block_number, c.kind, c.from_token, c.to_token, c.from_amount, c.to_amount,
		c.price_from_usd, c.price_to_usd, c.volume_usd, c.tx_hash `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []tradePoint{}
	for rows.Next() {
		var p tradePoint
		var from, to, tx string
		var fa, ta float64
		var pf, pt, vol *float64
		if err := rows.Scan(&p.TradeID, &p.At, &p.Block, &p.Side, &from, &to, &fa, &ta, &pf, &pt, &vol, &tx); err != nil {
			return nil, err
		}
		p.TxShort = shortSig(tx)
		switch {
		case to == x.Mint && ta > 0:
			p.Side = "buy"
			if x.InUSD {
				p.Price = f0(pt)
			} else {
				p.Price = fa / ta
			}
		case from == x.Mint && fa > 0:
			p.Side = "sell"
			if x.InUSD {
				p.Price = f0(pf)
			} else {
				p.Price = ta / fa
			}
		default:
			continue
		}
		if vol != nil && x.SolUSD != nil && *x.SolUSD > 0 {
			v := *vol / *x.SolUSD
			p.SizeSOL = &v
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func firstSentence(s string) string {
	if i := strings.Index(s, ". "); i > 0 {
		return s[:i+1]
	}
	return s
}

func (s *Server) swapDetail(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	ctx := r.Context()
	q := r.URL.Query()
	where := `where s.signature = $1 and s.wallet_id = $2`
	args := []any{r.PathValue("sig"), wl.ID}
	if m := q.Get("mint"); m != "" {
		args = append(args, m)
		where += fmt.Sprintf(` and s.mint = $%d`, len(args))
	}
	xs, err := s.swapRows(ctx, where+` order by s.id limit 1`, args...)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	if len(xs) == 0 {
		fail(w, http.StatusNotFound, "not_found", "There is no such swap.")
		return
	}
	x := xs[0]
	var b struct {
		Method, Reason, ArrivalID *string
		Gap, Median, MAD          *float64
		Hashes                    []string
	}
	_ = s.DB.QueryRow(ctx, `select method, grade_reason, arrival_trade_id, arrival_gap_s, comparable_median_bps, comparable_mad_bps, snapshot_hashes
		from benchmarks where swap_id = $1`, x.ID).Scan(&b.Method, &b.Reason, &b.ArrivalID, &b.Gap, &b.Median, &b.MAD, &b.Hashes)

	var pool any
	if x.PoolAddress != nil {
		var name, dex *string
		var reserve *float64
		_ = s.mkt(wl).QueryRow(ctx, `select name, dex, reserve_usd from pools where address = $1`, *x.PoolAddress).Scan(&name, &dex, &reserve)
		pool = map[string]any{"address": *x.PoolAddress, "name": pipeline.CleanSymbolPtr(name), "dex": dex, "reserve_usd": reserve, "source": x.PoolSource, "multi_pool": x.MultiPool}
	}

	var arrival any
	comps := []tradePoint{}
	series := []tradePoint{}
	var band any
	if x.PoolAddress != nil {
		if b.ArrivalID != nil {
			as, err := s.tradesOf(ctx, s.mkt(wl), x, `from cg_trades c where c.trade_id = $1`, *b.ArrivalID)
			if err == nil && len(as) == 1 {
				a := as[0]
				arrival = map[string]any{"trade_id": a.TradeID, "at": a.At, "price": a.Price, "gap_s": b.Gap, "block_number": a.Block}
			}
		}
		cs, err := s.tradesOf(ctx, s.mkt(wl), x, `from benchmark_trades bt join cg_trades c on c.trade_id = bt.trade_id
			where bt.swap_id = $1 and bt.role = 'comparable' order by c.block_time, c.trade_id`, x.ID)
		if err == nil {
			fair := f0(x.FairPrice)
			for i := range cs {
				if fair > 0 {
					v := (cs[i].Price/fair - 1) * 1e4
					if x.Side == "sell" {
						v = -v
					}
					cs[i].CostBps = &v
				}
			}
			comps = cs
		}
		ss, err := s.tradesOf(ctx, s.mkt(wl), x, `from cg_trades c where c.pool_address = $1 and c.block_time between $2 and $3 and not c.anomalous
			order by c.block_number, c.block_time, c.trade_id`, *x.PoolAddress, x.At.Add(-5*time.Minute), x.At.Add(5*time.Minute))
		if err == nil {
			series = ss
		}
		lo, hi := f0(x.FairPrice), f0(x.FairPrice)
		for _, p := range series {
			if p.Block == x.Slot {
				if p.Price < lo {
					lo = p.Price
				}
				if p.Price > hi {
					hi = p.Price
				}
			}
		}
		if lo > 0 {
			band = map[string]any{"lo": lo, "hi": hi}
		}
	}

	var lam struct{ Base, Prio, Tip, FE int64 }
	_ = s.DB.QueryRow(ctx, `select fee_base, fee_priority, tip, front_end_fee from swaps where id = $1`, x.ID).Scan(&lam.Base, &lam.Prio, &lam.Tip, &lam.FE)
	// Fees and tips, line by line, each with where it was read
	bot, outTips, err := s.tradeFees(ctx, wl.ID, x.Signature)
	if err != nil {
		bot = lam.FE
	}
	if bot+outTips > lam.FE {
		bot, outTips = lam.FE, 0
	}
	fees := []map[string]any{}
	for _, f := range []struct {
		kind, source string
		l            int64
	}{
		{"bot", "The trading app this trade went through took this. From Solana.", bot},
		{"tip", "Paid so the trade landed sooner. From Solana.", lam.Tip + outTips},
		{"network", "Solana's fee for every transaction. From Solana.", lam.Base},
		{"priority", "Paid to Solana's validators to land the trade sooner. From Solana.", lam.Prio},
	} {
		if f.l == 0 {
			continue
		}
		var bps any
		if x.SizeSOL != nil && *x.SizeSOL > 0 {
			bps = float64(f.l) / 1e9 / *x.SizeSOL * 1e4
		}
		fees = append(fees, map[string]any{"kind": f.kind, "source": f.source, "lamports": f.l, "sol": float64(f.l) / 1e9, "bps": bps})
	}

	var split any
	if x.priced() {
		sol := *x.SolUSD
		split = map[string]any{"impact_bps": x.ImpactBps, "timing_bps": x.TimingBps, "fees_bps": x.FeesBps, "total_bps": x.CostBps,
			"impact_sol": f0(x.impactUSD) / sol, "timing_sol": f0(x.timingUSD) / sol, "fees_sol": f0(x.feesUSD) / sol, "total_sol": *x.CostUSD / sol,
			"joined": x.Joined}
	}

	others := []map[string]any{}
	if rows, err := s.mkt(wl).Query(ctx, `select o.pool_address, p.name, p.dex, o.cost_bps, o.trades_in_minute from other_pools o
		left join pools p on p.address = o.pool_address where o.swap_id = $1 order by o.cost_bps`, x.ID); err == nil {
		for rows.Next() {
			var a string
			var name, dex *string
			var c float64
			var n int
			if rows.Scan(&a, &name, &dex, &c, &n) == nil {
				others = append(others, map[string]any{"address": a, "name": pipeline.CleanSymbolPtr(name), "dex": dex, "cost_bps": c, "trades_in_minute": n})
			}
		}
		rows.Close()
	}

	snaps := []map[string]any{}
	if len(b.Hashes) > 0 {
		if rows, err := s.mkt(wl).Query(ctx, `select hash, url, fetched_at, source from snapshots where hash = any($1) order by fetched_at`, b.Hashes); err == nil {
			for rows.Next() {
				var h, u, src string
				var at time.Time
				if rows.Scan(&h, &u, &at, &src) == nil {
					snaps = append(snaps, map[string]any{"hash": h, "url": u, "fetched_at": at, "source": src})
				}
			}
			rows.Close()
		}
	}

	reason := ""
	if b.Reason != nil {
		reason = reasonWords(*b.Reason)
	} else if x.LeftOutWords != nil {
		reason = "Could not be checked: " + *x.LeftOutWords + "."
	}
	explorer := map[string]any{"tx": SolscanBase + "/tx/" + x.Signature, "token": SolscanBase + "/token/" + x.Mint}
	if x.PoolAddress != nil {
		explorer["pool"] = SolscanBase + "/account/" + *x.PoolAddress
	}
	ok(w, map[string]any{
		"swap": x, "pool": pool, "grade_line": firstSentence(reason), "grade_reason": reason, "method": b.Method,
		"arrival": arrival, "split": split, "fees": fees,
		"pool_fee_note": "The pool's own fee is part of the price you got, so it is counted in the rows above.",
		"comparables":   comps, "median_bps": b.Median, "mad_bps": b.MAD, "series": series, "band": band,
		"other_pools": others, "other_pools_note": "What the same size would have cost in this token's other pools in the same minute.",
		"premium": nil, "snapshots": snaps, "explorer": explorer,
	})
}

// --- CSV

// CSVCredit is the first line of every CSV.
const CSVCredit = "# Trades from Solana. " + dataCredit

func csvStart(w http.ResponseWriter, name string) *csv.Writer {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write([]byte(CSVCredit + "\n"))
	return csv.NewWriter(w)
}

func fmtF(p *float64, prec int) string {
	if p == nil {
		return ""
	}
	return strconv.FormatFloat(*p, 'f', prec, 64)
}

func fmtS(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (s *Server) costsCSV(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	rg := rangeOf(r, wl)
	rows, err := s.swapRows(r.Context(), `where s.wallet_id = $1 and s.block_time between $2 and $3 order by s.block_time, s.id`, wl.ID, rg.From, rg.To)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	cw := csvStart(w, fmt.Sprintf("tare-costs-wallet-%d.csv", wl.ID))
	_ = cw.Write([]string{"time_utc", "signature", "token", "mint", "side", "size_sol", "size_usd", "quote", "route", "swap_price", "fair_price",
		"price_unit", "cost_bps", "cost_bps_low", "cost_bps_high", "cost_sol", "cost_usd", "impact_bps", "timing_bps", "fees_bps",
		"impact_and_timing_joined", "grade", "market_price_exact_to", "status", "left_out_reason"})
	for _, x := range rows {
		_ = cw.Write([]string{x.At.UTC().Format(time.RFC3339), x.Signature, symbolOf(x), x.Mint, x.Side, fmtF(x.SizeSOL, 9), fmtF(x.SizeUSD, 2),
			x.Quote, fmtS(x.RouteLabel), fmtF(x.SwapPrice, 12), fmtF(x.FairPrice, 12), x.PriceUnit,
			fmtF(x.CostBps, 2), fmtF(x.CostBpsLo, 2), fmtF(x.CostBpsHi, 2), fmtF(x.CostSOL, 9), fmtF(x.CostUSD, 4),
			fmtF(x.ImpactBps, 2), fmtF(x.TimingBps, 2), fmtF(x.FeesBps, 2), strconv.FormatBool(x.Joined), fmtS(x.Grade), fmtS(x.Exact), x.Status, fmtS(x.LeftOutReason)})
	}
	cw.Flush()
}
