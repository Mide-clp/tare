package pipeline

import (
	"context"
	"math"
	"math/big"
	"sort"
	"strconv"
	"time"

	"github.com/mide-clp/tare/internal/swaps"
)

// A transaction can trade several tokens against one SOL or dollar amount.
// The app stores one swap row for each token, and each row holds the whole amount.
// A total of the rows then counts the amount once for each token.
// SplitShared gives each row its share, in proportion to each token's worth.
// It keeps the whole amount in tx_quote_raw.
//
// A token's worth is its quantity at its price.
// The price comes from the wallet's nearest trade of the token, in the same quote, within a week.
// Else the price is the current price.
// When each token has a price, the split is in proportion.
// When one token has no price, the others take their worth and it takes the rest.
// The others' worth is scaled down to fit the amount.
// When two or more tokens have no price, the split is not known.
// Then each row holds 0, and the app counts the tokens separately, as a trade for another token.

// ShareWindow is how far from the transaction the wallet's own trade of a
// token may be for its price to weigh the split.
const ShareWindow = 7 * 24 * time.Hour

// shareLeg is one row of a shared transaction.
type shareLeg struct {
	id     int64
	mint   string
	qty    float64 // whole tokens
	raw    *big.Int
	weight float64 // in the quote's whole units; < 0 when not known
}

// Shares splits total (raw units of the quote) over weights: proportionally
// when every weight is known; with one unknown, the known ones take their
// weight (scaled down to fit) and it takes the rest; with two or more
// unknown, nothing is split (all 0, ok false). The shares add up to total.
func Shares(total *big.Int, weights []float64, quoteDec int) ([]*big.Int, bool) {
	n := len(weights)
	out := make([]*big.Int, n)
	for i := range out {
		out[i] = new(big.Int)
	}
	unknown := -1
	known := 0.0
	for i, w := range weights {
		if w < 0 || math.IsNaN(w) {
			if unknown >= 0 {
				return out, false
			}
			unknown = i
			continue
		}
		known += w
	}
	if known <= 0 {
		if unknown >= 0 {
			out[unknown].Set(total) // the others are worth nothing: it takes it all
			return out, true
		}
		return out, false
	}
	// each known weight in raw units of the quote
	raw := make([]*big.Int, n)
	sumRaw := new(big.Int)
	sumW := new(big.Rat)
	for i, w := range weights {
		raw[i] = new(big.Int)
		if i == unknown {
			continue
		}
		raw[i].SetString(strconv.FormatFloat(math.Round(w*math.Pow10(quoteDec)), 'f', 0, 64), 10)
		sumRaw.Add(sumRaw, raw[i])
		sumW.Add(sumW, new(big.Rat).SetFloat64(w))
	}
	if unknown >= 0 && sumRaw.Cmp(total) <= 0 {
		// the known ones take their worth; the unknown one the rest
		given := new(big.Int)
		for i := range weights {
			if i != unknown {
				out[i].Set(raw[i])
				given.Add(given, raw[i])
			}
		}
		out[unknown] = new(big.Int).Sub(total, given)
		return out, true
	}
	// in proportion (largest remainders take the lamports left by rounding down)
	type rem struct {
		i int
		r *big.Rat
	}
	var rems []rem
	given := new(big.Int)
	for i, w := range weights {
		if i == unknown {
			continue
		}
		q := new(big.Rat).Mul(new(big.Rat).SetInt(total), new(big.Rat).Quo(new(big.Rat).SetFloat64(w), sumW))
		fl := new(big.Int).Quo(q.Num(), q.Denom())
		out[i] = fl
		given.Add(given, fl)
		rems = append(rems, rem{i, new(big.Rat).Sub(q, new(big.Rat).SetInt(fl))})
	}
	sort.SliceStable(rems, func(a, b int) bool { return rems[a].r.Cmp(rems[b].r) > 0 })
	left := new(big.Int).Sub(total, given).Int64()
	for k := 0; left > 0 && len(rems) > 0; k, left = k+1, left-1 {
		out[rems[k%len(rems)].i].Add(out[rems[k%len(rems)].i], big.NewInt(1))
	}
	return out, true
}

// SplitShared splits the wallet's shared transactions not split yet.
func (e *Engine) SplitShared(ctx context.Context, id int64) error {
	rows, err := e.DB.Query(ctx, `select s.id, s.signature, s.mint, s.token_raw::text, s.token_decimals, s.quote_mint, s.quote_raw::text, s.quote_decimals, s.block_time
		from swaps s where s.wallet_id = $1 and s.left_out_reason = 'token_to_token' and s.tx_quote_raw is null and s.quote_raw > 0
		and s.quote_mint in ($2, $3, $4)
		and (select count(*) from swaps o where o.wallet_id = s.wallet_id and o.signature = s.signature) > 1
		order by s.signature, s.id`, id, swaps.WSOL, swaps.USDC, swaps.USDT)
	if err != nil {
		return err
	}
	type txn struct {
		sig, quote string
		dec        int
		total      *big.Int
		at         time.Time
		legs       []shareLeg
	}
	bySig := map[string]*txn{}
	var order []string
	for rows.Next() {
		var l shareLeg
		var sig, traw, quote, qraw string
		var tdec, qdec int
		var at time.Time
		if err := rows.Scan(&l.id, &sig, &l.mint, &traw, &tdec, &quote, &qraw, &qdec, &at); err != nil {
			rows.Close()
			return err
		}
		l.raw, _ = new(big.Int).SetString(traw, 10)
		if l.raw == nil {
			l.raw = new(big.Int)
		}
		tf, _ := new(big.Float).SetInt(l.raw).Float64()
		l.qty = tf / math.Pow10(tdec)
		t := bySig[sig]
		if t == nil {
			total, _ := new(big.Int).SetString(qraw, 10)
			t = &txn{sig: sig, quote: quote, dec: qdec, total: total, at: at}
			bySig[sig] = t
			order = append(order, sig)
		}
		t.legs = append(t.legs, l)
	}
	rows.Close()
	if len(order) == 0 {
		return nil
	}
	var solNow float64
	_ = e.DB.QueryRow(ctx, `select price from sol_usd where price > 0 order by minute desc limit 1`).Scan(&solNow)
	sort.Strings(order)
	for _, sig := range order {
		t := bySig[sig]
		if t.total == nil || len(t.legs) < 2 {
			continue
		}
		weights := make([]float64, len(t.legs))
		for i, l := range t.legs {
			weights[i] = -1
			// the wallet's own nearest trade of the token, for the same quote
			var p *float64
			_ = e.DB.QueryRow(ctx, `select swap_price from swaps where wallet_id = $1 and mint = $2 and quote_mint = $3
				and coalesce(left_out_reason, '') <> 'token_to_token' and swap_price > 0
				and block_time between $4::timestamptz - make_interval(secs => $5) and $4::timestamptz + make_interval(secs => $5)
				order by abs(extract(epoch from block_time - $4::timestamptz)) limit 1`,
				id, l.mint, t.quote, t.at, ShareWindow.Seconds()).Scan(&p)
			if p != nil && *p > 0 {
				weights[i] = l.qty * *p
				continue
			}
			// else its price now, in the quote
			var usd *float64
			_ = e.DB.QueryRow(ctx, `select mark_usd from positions where wallet_id = $1 and mint = $2 and mark_usd > 0`, id, l.mint).Scan(&usd)
			if usd == nil {
				continue
			}
			switch {
			case t.quote == swaps.WSOL && solNow > 0:
				weights[i] = l.qty * *usd / solNow
			case t.quote == swaps.USDC || t.quote == swaps.USDT:
				weights[i] = l.qty * *usd
			}
		}
		shares, _ := Shares(t.total, weights, t.dec)
		tx, err := e.DB.Begin(ctx)
		if err != nil {
			return err
		}
		for i, l := range t.legs {
			price := 0.0
			if l.qty > 0 {
				sf, _ := new(big.Float).SetInt(shares[i]).Float64()
				price = sf / math.Pow10(t.dec) / l.qty
			}
			if _, err := tx.Exec(ctx, `update swaps set tx_quote_raw = quote_raw, quote_raw = $2::numeric, swap_price = $3,
				size_usd = case when size_usd is null or quote_raw = 0 then size_usd else size_usd * ($2::numeric / quote_raw)::float8 end
				where id = $1`, l.id, shares[i].String(), nullF(price)); err != nil {
				tx.Rollback(ctx)
				return err
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	e.Logf("wallet %d: %d transactions' amount split over their tokens", id, len(order))
	return nil
}

// SplitAll splits the shared transactions of every report (stored before
// splitting, or derived again).
func (e *Engine) SplitAll(ctx context.Context) error {
	rows, err := e.DB.Query(ctx, `select distinct wallet_id from swaps where left_out_reason = 'token_to_token' and tx_quote_raw is null and quote_raw > 0`)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		if err := e.SplitShared(ctx, id); err != nil {
			return err
		}
	}
	return nil
}
