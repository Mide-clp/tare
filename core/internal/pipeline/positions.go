package pipeline

import (
	"context"
	"math/big"
	"sort"
	"time"

	"github.com/mide-clp/tare/internal/basis"
	"github.com/mide-clp/tare/internal/cg"
)

// Rebuild replays the wallet's cost-basis log into positions and marks
// what is still held at CoinGecko's price now.
func (e *Engine) Rebuild(ctx context.Context, id int64) error {
	// one amount shared by several tokens is booked once, split over them
	if err := e.SplitShared(ctx, id); err != nil {
		e.Logf("split shared trades: %v", err)
	}
	rows, err := e.DB.Query(ctx, `select id, mint, side, qty_raw::text, decimals, usd, at from position_log where wallet_id = $1 order by at, id`, id)
	if err != nil {
		return err
	}
	byMint := map[string][]basis.Entry{}
	dec := map[string]int{}
	raws := map[string]*big.Int{}
	for rows.Next() {
		var en basis.Entry
		var mint, raw string
		var d int
		if err := rows.Scan(&en.ID, &mint, &en.Side, &raw, &d, &en.USD, &en.At); err != nil {
			rows.Close()
			return err
		}
		n, _ := new(big.Float).SetString(raw)
		q, _ := new(big.Float).Quo(n, big.NewFloat(pow10(d))).Float64()
		en.Qty = q
		byMint[mint] = append(byMint[mint], en)
		dec[mint] = d
		if raws[mint] == nil {
			raws[mint] = new(big.Int)
		}
		ri, _ := new(big.Int).SetString(raw, 10)
		if ri != nil {
			if en.Side == "buy" || en.Side == "in" {
				raws[mint].Add(raws[mint], ri)
			} else {
				raws[mint].Sub(raws[mint], ri)
			}
		}
	}
	rows.Close()
	ps := map[string]basis.Position{}
	var held []string
	for m, es := range byMint {
		p := basis.Replay(es)
		ps[m] = p
		if p.Qty > basis.Epsilon {
			held = append(held, m)
		}
	}
	sort.Strings(held) // a fixed order, so the same call has the same URL
	marks := map[string]cg.Mark{}
	var markedAt *time.Time
	if len(held) > 0 {
		for i := 0; i < len(held); i += 30 {
			j := i + 30
			if j > len(held) {
				j = len(held)
			}
			got, err := e.CG.TokenMarks(ctx, held[i:j])
			if err != nil {
				e.Logf("marks: %v", err)
				break
			}
			for k, v := range got {
				marks[k] = v
			}
		}
		if len(marks) > 0 {
			t := e.Cfg.Now()
			markedAt = &t
		}
	}
	tx, err := e.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `delete from positions where wallet_id = $1`, id); err != nil {
		return err
	}
	for m, p := range ps {
		q := raws[m]
		if q == nil || q.Sign() < 0 {
			q = new(big.Int)
		}
		var mark, reserve *float64
		var at *time.Time
		if v, ok := marks[m]; ok && p.Qty > basis.Epsilon {
			mark, reserve, at = &v.USD, &v.ReserveUSD, markedAt
		}
		// A complex position (a buy Tare could not price, booked at no cost) or
		// a free one (some units arrived by transfer) has a diluted average
		// cost: no cost and no profit figure is claimed for it.
		var cost, realised *float64
		if p.State != basis.Complex && p.State != basis.Free {
			cost, realised = &p.CostUSD, &p.RealisedUSD
		}
		if _, err := tx.Exec(ctx, `insert into positions (wallet_id, mint, state, qty_raw, decimals, cost_usd, realised_usd, mark_usd, reserve_usd, marked_at)
			values ($1, $2, $3, $4::numeric, $5, $6, $7, $8, $9, $10)`, id, m, string(p.State), q.String(), dec[m], cost, realised, mark, reserve, at); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func pow10(n int) float64 {
	f := 1.0
	for i := 0; i < n; i++ {
		f *= 10
	}
	return f
}

// HeldStale reports whether a held token of the wallet has no price now
// newer than maxAge.
func (e *Engine) HeldStale(ctx context.Context, id int64, maxAge time.Duration) (bool, error) {
	var stale bool
	err := e.DB.QueryRow(ctx, `select exists (select 1 from positions where wallet_id = $1 and qty_raw > 0
		and (marked_at is null or marked_at < $2))`, id, e.Cfg.Now().Add(-maxAge)).Scan(&stale)
	return stale, err
}

// MarkHeld refreshes the price now of the tokens a report still holds, when
// the last price is older than maxAge or missing, without replaying the
// log. It spends one CoinGecko call per 30 tokens, counted as a page view
// (like a plan or a token check), never to the report's own daily share.
func (e *Engine) MarkHeld(ctx context.Context, id int64, maxAge time.Duration) error {
	rows, err := e.DB.Query(ctx, `select mint from positions where wallet_id = $1 and qty_raw > 0
		and (marked_at is null or marked_at < $2) order by mint`, id, e.Cfg.Now().Add(-maxAge))
	if err != nil {
		return err
	}
	var held []string
	for rows.Next() {
		var m string
		if rows.Scan(&m) == nil {
			held = append(held, m)
		}
	}
	rows.Close()
	now := e.Cfg.Now()
	for i := 0; i < len(held); i += 30 {
		j := min(i+30, len(held))
		got, err := e.CG.TokenMarks(ctx, held[i:j])
		if err != nil {
			return err
		}
		for _, m := range held[i:j] {
			// a token CoinGecko has no price for now is marked as asked (so it is
			// not asked again within maxAge) and loses its old price: a price
			// from before is not a price now
			var v, r *float64
			if p, ok := got[m]; ok {
				v, r = &p.USD, &p.ReserveUSD
			}
			if _, err := e.DB.Exec(ctx, `update positions set mark_usd = $3, reserve_usd = $4, marked_at = $5 where wallet_id = $1 and mint = $2`, id, m, v, r, now); err != nil {
				return err
			}
		}
	}
	return nil
}
