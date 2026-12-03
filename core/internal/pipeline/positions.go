package pipeline

import (
	"context"
	"math/big"
	"sort"
	"time"

	"github.com/mide-clp/tare/internal/basis"
)

// Rebuild replays the wallet's cost-basis log into positions and marks
// what is still held at CoinGecko's price now (H1 Your wallet, H14 Cost basis).
func (e *Engine) Rebuild(ctx context.Context, id int64) error {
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
	sort.Strings(held) // a fixed order: the call's URL is the replay file's name
	marks := map[string]float64{}
	var markedAt *time.Time
	if len(held) > 0 {
		for i := 0; i < len(held); i += 30 {
			j := i + 30
			if j > len(held) {
				j = len(held)
			}
			got, err := e.CG.TokenPrices(ctx, held[i:j])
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
		var mark *float64
		var at *time.Time
		if v, ok := marks[m]; ok && p.Qty > basis.Epsilon {
			mark, at = &v, markedAt
		}
		// A complex position (a buy Tare could not price, booked at no cost) or
		// a free one (some units arrived by transfer) has a diluted average
		// cost: no cost and no profit figure is claimed for it (H14 check 2).
		var cost, realised *float64
		if p.State != basis.Complex && p.State != basis.Free {
			cost, realised = &p.CostUSD, &p.RealisedUSD
		}
		if _, err := tx.Exec(ctx, `insert into positions (wallet_id, mint, state, qty_raw, decimals, cost_usd, realised_usd, mark_usd, marked_at)
			values ($1, $2, $3, $4::numeric, $5, $6, $7, $8, $9)`, id, m, string(p.State), q.String(), dec[m], cost, realised, mark, at); err != nil {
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
