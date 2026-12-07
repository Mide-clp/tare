package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/mide-clp/tare/internal/limits"
)

// Your limits. Four numbers a person sets for a wallet: the largest
// trade, the largest share of a pool, the most lost in a day and the most
// price impact. The page weighs the wallet's own trades over the report's
// dates against them and lists the trades that went over; Plan a trade
// weighs each size against them. Everything here is read from what is
// stored (the swaps, their checked costs, the pools' sizes and the tokens
// sold in full), so this page makes no CoinGecko or Solana call.

// limitsAccess says whether the caller may change this wallet's limits, and
// why not in plain words.
func (s *Server) limitsAccess(wl Wallet) (bool, string) {
	switch {
	case s.Info.PublicMode:
		return false, "Limits cannot be saved here."
	case !wl.Yours:
		return false, "Only someone who added this wallet can set its limits."
	}
	return true, ""
}

// limitsOwner is whose limits a request reads and writes: the signed-in user's,
// else this browser's. Nobody sees or changes another person's limits; "" when
// the caller is neither (no cookie yet), who then sees the starting values.
func limitsOwner(r *http.Request) string {
	who := whoOf(r)
	if who.UserID == 0 && who.VisitorHash == "" {
		return ""
	}
	return who.Owner()
}

// limitsBody is the limits in force (or the example), as the API sends them.
type limitsBody struct {
	Version   int        `json:"version"` // 0: none saved yet
	CreatedAt *time.Time `json:"created_at"`
	limits.Set
}

// PoolSizeNear is how close to a trade the pool's size must have been read
// for the trade's share of the pool to be worked out. A meme token's pool
// shrinks as trading stops, so a size read weeks later would make an old
// trade look far bigger than it was.
const PoolSizeNear = 7 * 24 * time.Hour

// limitTrades reads the wallet's trades over rg with what the limits weigh:
// size in SOL, the share of the pool's money (from the pool's size as
// CoinGecko last gave it, already stored, when read near the trade), the
// price impact Tare checked, and the trading cost.
func (s *Server) limitTrades(ctx context.Context, wl Wallet, rg Range) ([]limits.Trade, error) {
	rows, err := s.swapRows(ctx, `where s.wallet_id = $1 and s.block_time between $2 and $3 order by s.block_time, s.id`, wl.ID, rg.From, rg.To)
	if err != nil {
		return nil, err
	}
	pools := []string{}
	seen := map[string]bool{}
	for _, x := range rows {
		if x.PoolAddress != nil && !seen[*x.PoolAddress] {
			seen[*x.PoolAddress] = true
			pools = append(pools, *x.PoolAddress)
		}
	}
	type poolSize struct {
		usd float64
		at  time.Time
	}
	reserve := map[string]poolSize{}
	if len(pools) > 0 {
		pr, err := s.mkt(wl).Query(ctx, `select address, reserve_usd, fetched_at from pools where reserve_usd > 0 and address = any($1)`, pools)
		if err != nil {
			return nil, err
		}
		for pr.Next() {
			var a string
			var v poolSize
			if err := pr.Scan(&a, &v.usd, &v.at); err != nil {
				pr.Close()
				return nil, err
			}
			reserve[a] = v
		}
		pr.Close()
	}
	out := make([]limits.Trade, 0, len(rows))
	for _, x := range rows {
		if x.LeftOutReason != nil && *x.LeftOutReason == "failed_tx" {
			continue
		}
		t := limits.Trade{Signature: x.Signature, At: x.At, Mint: x.Mint, SizeSOL: x.SizeSOL}
		if x.Symbol != nil {
			t.Symbol = *x.Symbol
		}
		if x.PoolAddress != nil {
			// a pool's size is known only as CoinGecko last gave it; it
			// stands for the pool at the trade only within PoolSizeNear
			if res := reserve[*x.PoolAddress]; res.usd > 0 && x.At.Sub(res.at).Abs() <= PoolSizeNear {
				usd := 0.0
				if x.SizeUSD != nil && *x.SizeUSD > 0 {
					usd = *x.SizeUSD
				} else if x.SizeSOL != nil && x.solPrice() > 0 {
					usd = *x.SizeSOL * x.solPrice()
				}
				if usd > 0 {
					p := 100 * usd / res.usd
					t.PoolPct = &p
				}
			}
		}
		if x.priced() {
			if !x.Joined && x.ImpactBps != nil {
				p := *x.ImpactBps / 100
				if p < 0 {
					p = 0
				}
				t.ImpactPct = &p
			}
			c := x.fullSOL()
			t.CostSOL = &c
		}
		out = append(out, t)
	}
	return out, nil
}

// limitCloses is every token sold in full over rg, at the sell that sold
// the last of it, with what it made or lost (the review's own matching).
func (s *Server) limitCloses(ctx context.Context, wl Wallet, rg Range, narrow bool) ([]limits.Close, error) {
	v, err := s.reviewOf(ctx, wl, rg, narrow, time.UTC)
	if err != nil {
		return nil, err
	}
	out := []limits.Close{}
	for _, tr := range v.b.Closed {
		if tr.Closed.Before(rg.From) || tr.Closed.After(rg.To) || len(tr.Signatures) == 0 {
			continue
		}
		out = append(out, limits.Close{Signature: tr.Signatures[len(tr.Signatures)-1], At: tr.Closed, Mint: tr.Mint, Symbol: tr.Symbol, ResultSOL: tr.ResultSOL})
	}
	return out, nil
}

// limitsGet is GET /api/wallets/{id}/limits (from, to, day as on costs).
func (s *Server) limitsGet(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	s.sendLimits(w, r, wl)
}

func (s *Server) sendLimits(w http.ResponseWriter, r *http.Request, wl Wallet) {
	ctx := r.Context()
	body := limitsBody{Set: limits.Example()}
	history := []limits.Version{}
	saved := false
	cur, err := limits.Current(ctx, s.DB, wl.ID, limitsOwner(r))
	if err != nil {
		s.dbFail(w, err)
		return
	}
	if cur != nil {
		at := cur.CreatedAt
		body, saved = limitsBody{Version: cur.Version, CreatedAt: &at, Set: cur.Set}, true
	}
	if history, err = limits.History(ctx, s.DB, wl.ID, limitsOwner(r)); err != nil {
		s.dbFail(w, err)
		return
	}
	rg := rangeOf(r, wl)
	q := r.URL.Query()
	trades, err := s.limitTrades(ctx, wl, rg)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	closes, err := s.limitCloses(ctx, wl, rg, q.Get("from") != "" || q.Get("day") != "")
	if err != nil {
		s.dbFail(w, err)
		return
	}
	// a day starts at midnight in the reader's time zone: tz is minutes east of UTC
	tz, _ := strconv.Atoi(q.Get("tz"))
	if tz < -14*60 || tz > 14*60 {
		tz = 0
	}
	loc := time.FixedZone("", tz*60)
	for i := range closes {
		closes[i].At = closes[i].At.In(loc)
	}
	// the limits on the page, saved or not (the starting values, or a draft
	// being changed), are what the trades are weighed against: one answer for
	// the bars, the panel and the table
	weighed := body.Set
	if d, given := draftOf(q); given {
		weighed = d
	}
	readings, breaks := limits.Read(weighed, trades, closes)
	can, why := s.limitsAccess(wl)
	ok(w, map[string]any{
		"range": s.shownRange(r.Context(), r, wl, rg), "limits": body, "saved": saved, "can_edit": can, "edit_words": why,
		"history": history, "readings": readings, "breaks": breaks, "weighed": weighed,
		"trades": len(trades), "sold_in_full": len(closes),
		"bounds": map[string]any{"max_sol": limits.MaxSOL, "max_pct": limits.MaxPct},
		"note": "Every trade over the dates read is weighed against the limits in force now. value is the most any trade reached: its size in SOL; " +
			"its size as a percent of its pool's money, from the pool's size as GeckoTerminal last gave it, only for trades within 7 days of when that size was read; its price impact in percent, from the trades Tare checked; " +
			"and the most lost in one day (midnight to midnight in the reader's time zone) on tokens sold in full, after slippage, fees and tips. A value at the limit is inside it. " +
			"A daily loss break is the sell that took the day past the limit, with the whole day's loss. Nothing is ever blocked.",
	})
}

// limitsPut is PUT /api/wallets/{id}/limits: put a new set in force. The
// set in force is kept as an earlier version. Only someone who added the
// wallet may.
func (s *Server) limitsPut(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	if can, why := s.limitsAccess(wl); !can {
		fail(w, http.StatusForbidden, "not_yours", why)
		return
	}
	var set limits.Set
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&set); err != nil {
		fail(w, http.StatusBadRequest, "bad_limits", "Tare could not read these limits. Send all four again.")
		return
	}
	if probs := limits.Problems(set); len(probs) > 0 {
		send(w, http.StatusUnprocessableEntity, map[string]any{"error": probs[0], "code": "limit_rules", "problems": probs})
		return
	}
	if _, err := limits.Save(r.Context(), s.DB, wl.ID, limitsOwner(r), set); err != nil {
		if errors.Is(err, limits.ErrSet) {
			fail(w, http.StatusUnprocessableEntity, "limit_rules", "These limits break the rules.")
			return
		}
		s.dbFail(w, err)
		return
	}
	s.sendLimits(w, r, wl)
}

// draftOf reads limits to weigh against from the query (max_trade_sol,
// max_pool_pct, daily_loss_sol, max_impact_pct, all four); given is false
// when any is missing or out of bounds.
func draftOf(q url.Values) (limits.Set, bool) {
	var d limits.Set
	for _, f := range []struct {
		key string
		to  *float64
	}{{"max_trade_sol", &d.MaxTradeSOL}, {"max_pool_pct", &d.MaxPoolPct}, {"daily_loss_sol", &d.DailyLossSOL}, {"max_impact_pct", &d.MaxImpactPct}} {
		v, err := strconv.ParseFloat(q.Get(f.key), 64)
		if err != nil {
			return d, false
		}
		*f.to = v
	}
	return d, len(limits.Problems(d)) == 0
}
