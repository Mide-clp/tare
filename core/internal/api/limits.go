package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/mide-clp/tare/internal/limits"
)

// H6 Your limits. Four numbers a person sets for a wallet: the largest
// trade, the largest share of a pool, the most lost in a day and the most
// price impact. The page weighs the wallet's own trades over the report's
// dates against them and lists the trades that went over; Plan a trade
// weighs each size against them. Everything here is read from what is
// stored (the swaps, their checked costs, the pools' sizes and the tokens
// sold in full), so this page makes no CoinGecko or Solana call. The sample
// wallet is read only: it shows example limits and refuses changes.

// limitsAccess says whether the caller may change this wallet's limits, and
// why not in plain words.
func (s *Server) limitsAccess(wl Wallet) (bool, string) {
	switch {
	case wl.Demo:
		return false, "This is the sample wallet, so these limits are an example and cannot be changed. Check your own wallet to set yours."
	case s.Info.PublicMode:
		return false, "This copy of Tare is read only, so limits cannot be saved here."
	case !wl.Yours:
		return false, "Only someone who added this wallet can set its limits."
	}
	return true, ""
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
	// the sample's pools were read when it was recorded, not when it was
	// loaded
	var recorded *time.Time
	if wl.Demo {
		if d, err := time.Parse("2006-01-02", s.Info.RecordedOn); err == nil {
			d = d.Add(24*time.Hour - time.Second)
			recorded = &d
		}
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
			if recorded != nil {
				v.at = *recorded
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
	if !wl.Demo {
		cur, err := limits.Current(ctx, s.DB, wl.ID)
		if err != nil {
			s.dbFail(w, err)
			return
		}
		if cur != nil {
			at := cur.CreatedAt
			body, saved = limitsBody{Version: cur.Version, CreatedAt: &at, Set: cur.Set}, true
		}
		if history, err = limits.History(ctx, s.DB, wl.ID); err != nil {
			s.dbFail(w, err)
			return
		}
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
	// a day starts at midnight in the reader's time zone (HANDOFF 5 Dec, E5): tz is minutes east of UTC
	tz, _ := strconv.Atoi(q.Get("tz"))
	if tz < -14*60 || tz > 14*60 {
		tz = 0
	}
	loc := time.FixedZone("", tz*60)
	for i := range closes {
		closes[i].At = closes[i].At.In(loc)
	}
	readings, breaks := limits.Read(body.Set, trades, closes)
	can, why := s.limitsAccess(wl)
	ok(w, map[string]any{
		"range": rg, "limits": body, "saved": saved, "example": wl.Demo, "can_edit": can, "edit_words": why,
		"history": history, "readings": readings, "breaks": breaks,
		"trades": len(trades), "sold_in_full": len(closes),
		"bounds": map[string]any{"max_sol": limits.MaxSOL, "max_pct": limits.MaxPct},
		"note": "Every trade over the dates read is weighed against the limits in force now. value is the most any trade reached: its size in SOL; " +
			"its size as a percent of its pool's money, from the pool's size as CoinGecko last gave it, only for trades within 7 days of when that size was read; its price impact in percent, from the trades Tare checked; " +
			"and the most lost in one day (midnight to midnight in the reader's time zone) on tokens sold in full, after slippage, fees and tips. A value at the limit is inside it. " +
			"A daily loss break is the sell that took the day past the limit, with the whole day's loss. Nothing is ever blocked.",
	})
}

// limitsPut is PUT /api/wallets/{id}/limits: put a new set in force. The
// set in force is kept as an earlier version. Only someone who added the
// wallet may; the sample wallet is read only.
func (s *Server) limitsPut(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	if can, why := s.limitsAccess(wl); !can {
		code := "not_yours"
		if wl.Demo {
			code = "sample"
		}
		fail(w, http.StatusForbidden, code, why)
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
	if _, err := limits.Save(r.Context(), s.DB, wl.ID, set); err != nil {
		if errors.Is(err, limits.ErrSet) {
			fail(w, http.StatusUnprocessableEntity, "limit_rules", "These limits break the rules.")
			return
		}
		s.dbFail(w, err)
		return
	}
	s.sendLimits(w, r, wl)
}
