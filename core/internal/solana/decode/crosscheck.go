package decode

import (
	"math/big"
	"strconv"
)

// CrossCheck compares each trade with balances the decoder does not read: the
// user's token balance change for the mint, and for PumpSwap whether the
// event's pool reserves equal the pool vaults before or after the swap.
func CrossCheck(tx *Tx, res *Result) []map[string]any {
	type ok struct{ owner, mint string }
	delta := map[ok]*big.Int{}
	pre := map[ok]*big.Int{}
	post := map[ok]*big.Int{}
	add := func(m map[ok]*big.Int, list []TokenBalance) {
		for _, b := range list {
			v, good := new(big.Int).SetString(b.UITokenAmount.Amount, 10)
			if !good {
				continue
			}
			k := ok{b.Owner, b.Mint}
			if m[k] == nil {
				m[k] = new(big.Int)
			}
			m[k].Add(m[k], v)
		}
	}
	add(pre, tx.Meta.PreTokenBalances)
	add(post, tx.Meta.PostTokenBalances)
	for k, v := range post {
		d := new(big.Int).Set(v)
		if p := pre[k]; p != nil {
			d.Sub(d, p)
		}
		delta[k] = d
	}
	for k, v := range pre {
		if _, seen := post[k]; !seen {
			delta[k] = new(big.Int).Neg(v)
		}
	}
	count := map[ok]int{}
	for _, t := range res.Trades {
		count[ok{t.User, t.Mint}]++
	}
	var out []map[string]any
	for i, t := range res.Trades {
		c := map[string]any{"trade": i, "ix_name": t.IxName}
		k := ok{t.User, t.Mint}
		switch {
		case t.Mint == "":
			c["user_token_delta"] = "mint unknown in the event's instruction"
		case count[k] > 1:
			c["user_token_delta"] = "several trades by this user and mint; not comparable one by one"
		case delta[k] == nil:
			c["user_token_delta"] = "no token balance for the user (a router may hold the tokens)"
		default:
			want := new(big.Int).SetUint64(t.BaseAmount)
			if t.Side == Sell {
				want.Neg(want)
			}
			c["user_token_delta"] = delta[k].String()
			c["user_token_delta_agrees"] = delta[k].Cmp(want) == 0
			if delta[k].Cmp(want) != 0 {
				for o, d := range delta {
					if o.mint == t.Mint && o.owner != t.Pool && d.Cmp(want) == 0 {
						c["delta_matches_other_owner"] = o.owner
					}
				}
			}
		}
		if t.Program == PumpSwap && t.Pool != "" && t.QuoteMint != "" {
			pk := ok{t.Pool, t.QuoteMint}
			bk := ok{t.Pool, t.Mint}
			ev := new(big.Int).SetUint64(t.PoolQuoteReserves)
			evb := new(big.Int).SetUint64(t.PoolBaseReserves)
			if pre[pk] != nil && post[pk] != nil {
				c["pool_quote_vault_pre"], c["pool_quote_vault_post"] = pre[pk].String(), post[pk].String()
				c["event_pool_quote_reserves"] = ev.String()
				switch {
				case ev.Cmp(pre[pk]) == 0:
					c["amm_reserves_are"] = "before"
				case ev.Cmp(post[pk]) == 0:
					c["amm_reserves_are"] = "after"
				default:
					c["amm_reserves_are"] = "neither"
				}
			}
			if pre[bk] != nil && post[bk] != nil {
				c["pool_base_vault_pre"], c["pool_base_vault_post"] = pre[bk].String(), post[bk].String()
				c["event_pool_base_reserves"] = evb.String()
			}
		}
		if t.Program == Curve && t.BondingCurve != "" {
			bk := ok{t.BondingCurve, t.Mint}
			if post[bk] != nil {
				c["curve_token_account_post"] = post[bk].String()
				c["event_real_base_reserves"] = strconv.FormatUint(t.RealBaseReserves, 10)
			}
			for i, a := range tx.Accounts {
				if a == t.BondingCurve && i < len(tx.Meta.PostBalances) && i < len(tx.Meta.PreBalances) {
					c["curve_lamports_pre"], c["curve_lamports_post"] = tx.Meta.PreBalances[i], tx.Meta.PostBalances[i]
					c["event_real_quote_reserves"] = t.RealQuoteReserves
				}
			}
		}
		out = append(out, c)
	}
	return out
}
