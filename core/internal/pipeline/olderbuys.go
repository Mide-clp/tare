package pipeline

import (
	"context"

	"github.com/mide-clp/tare/internal/callctx"
	"github.com/mide-clp/tare/internal/sources"
)

// unseenSQL lists the tokens the wallet sold beyond what arrived in its
// stored history, with no older history asked for yet. A token's running
// balance (buys and transfers in, less sales and transfers out) going below
// zero means some of it came before that history, or reached its token
// account in a transaction the wallet's own list lacks. A history listed
// before TokenHistorySince is asked once more.
const unseenSQL = `with ev as (
	select mint, block_time as at, (case when side = 'buy' then 1 else -1 end) * token_raw::float8 / power(10, token_decimals) as q
		from swaps where wallet_id = $1 and block_time is not null
	union all
	select mint, at, (case when kind = 'transfer_in' then 1 else -1 end) * abs(amount_raw)::float8 / power(10, decimals)
		from ledger where wallet_id = $1 and mint <> '' and at is not null and kind in ('transfer_in', 'transfer_out')
), run as (
	select mint, sum(q) over (partition by mint order by at rows unbounded preceding) as bal, max(abs(q)) over (partition by mint) as big from ev
)
select r.mint from run r
where not exists (select 1 from token_history h where h.wallet_id = $1 and h.mint = r.mint and (h.listed_at is null or h.listed_at >= $2))
group by r.mint having min(r.bal) < -greatest(1e-9, max(r.big) * 1e-6)
order by r.mint`

// UnseenMints is the tokens OlderBuys would read: sold beyond what arrived
// in the stored history, not read back yet.
func (e *Engine) UnseenMints(ctx context.Context, id int64) ([]string, error) {
	rows, err := e.DB.Query(ctx, unseenSQL, id, TokenHistorySince)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// OlderBuys reads, for each token the wallet sold beyond what arrived in
// its stored history, that token's older history (ReadTokenHistory), so
// the sale gets the cost of its real buy. All tokens are listed in one
// pass, so the wallet reads them once. It stops at the day's limit of node
// calls and pauses the report; the rest is asked on a later pass. It
// returns how many tokens it asked for.
func (e *Engine) OlderBuys(ctx context.Context, id int64) (int, error) {
	mints, err := e.UnseenMints(ctx, id)
	if err != nil || len(mints) == 0 {
		return 0, err
	}
	ctx = callctx.WithWallet(ctx, id)
	asked := 0
	for _, m := range mints {
		n, err := e.ReadTokenHistory(ctx, id, m)
		if err != nil {
			if sources.Stopped(err) {
				e.pause(ctx, id, err)
				return asked, nil
			}
			e.Logf("older buys for wallet %d, %s: %v", id, Short(m), err)
			continue
		}
		asked++
		if n > 0 {
			e.Logf("older buys for wallet %d, %s: %d older transactions to read", id, Short(m), n)
		}
	}
	return asked, nil
}
