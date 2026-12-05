package pipeline

import (
	"context"
	"errors"

	"github.com/mide-clp/tare/internal/callctx"
	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/solana/decode"
	"github.com/mide-clp/tare/internal/swaps"
)

// EarlyPools matches the review-only buys (read before the report's window,
// never priced) to the pool they traded in, so the simple rule and the
// token age reach them too (coordinator, 5 Dec: the 180-day review). It
// costs one CoinGecko call per token, cached, and reads no pool trades.
// Live, it stops at the first error and tries the rest next time; replay
// skips a token its recording does not hold.
func (e *Engine) EarlyPools(ctx context.Context, id int64) error {
	ctx = callctx.WithWallet(ctx, id)
	rows, err := e.DB.Query(ctx, `select s.id, s.mint, s.quote_mint, t.raw from swaps s
		join txs t on t.wallet_id = s.wallet_id and t.signature = s.signature
		where s.wallet_id = $1 and s.left_out_reason = $2 and s.side = 'buy' and s.quote_mint = $3 and s.pool_address is null
		order by s.block_time`, id, Early, swaps.WSOL)
	if err != nil {
		return err
	}
	type buy struct {
		id          int64
		mint, quote string
		raw         []byte
	}
	var bs []buy
	for rows.Next() {
		var b buy
		if err := rows.Scan(&b.id, &b.mint, &b.quote, &b.raw); err != nil {
			rows.Close()
			return err
		}
		bs = append(bs, b)
	}
	rows.Close()
	for _, b := range bs {
		refs, err := e.TokenPools(ctx, b.mint)
		if err != nil && !errors.Is(err, cg.ErrNotFound) {
			if e.Cfg.Source == "replay" {
				continue
			}
			return err
		}
		tx, err := decode.ParseNotification(b.raw)
		if err != nil {
			continue
		}
		m := swaps.MatchPool(tx.Accounts, refs, b.quote)
		if m.Pool == nil {
			continue
		}
		if _, err := e.DB.Exec(ctx, `update swaps set pool_address = $2 where id = $1`, b.id, m.Pool.Address); err != nil {
			return err
		}
	}
	return nil
}

// earlyBuys is whether the review-only buys get a pool and a rule price:
// always live; in replay only when the recording holds them.
func (e *Engine) earlyBuys() bool { return e.Cfg.Source != "replay" || e.Cfg.EarlyBuys }
