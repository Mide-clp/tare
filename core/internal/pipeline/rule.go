package pipeline

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/tare/internal/callctx"
	"github.com/mide-clp/tare/internal/swaps"
)

// RuleHold is the simple rule's one fixed exit (T5): sell everything 2
// hours after the buy.
const RuleHold = 2 * time.Hour

// RulePrices finds, for each of the wallet's SOL-quoted buys whose 2-hour
// mark has passed, the token's price at that minute in SOL: the pool's
// minute candle in dollars over SOL's dollar price, or the latest candle in
// the 30 minutes before when the pool had no trade that minute. A buy with
// no candle in those 30 minutes is kept as no_price. It stops at the first
// error (a recording without the reply, or the call budget) and tries the
// rest next time; the review counts buys without a rule price apart.
func (e *Engine) RulePrices(ctx context.Context, id int64) error {
	ctx = callctx.WithWallet(ctx, id)
	rows, err := e.DB.Query(ctx, `select s.id, s.mint, s.block_time, s.pool_address from swaps s
		where s.wallet_id = $1 and s.side = 'buy' and s.quote_mint = $2 and s.pool_address is not null
		and s.block_time + interval '2 hours' < $3
		and not exists (select 1 from rule_prices r where r.swap_id = s.id)
		and ($4 or coalesce(s.left_out_reason, '') <> $5) order by s.block_time`, id, swaps.WSOL, e.Cfg.Now(), e.earlyBuys(), Early)
	if err != nil {
		return err
	}
	type buy struct {
		id         int64
		mint, pool string
		at         time.Time
	}
	var bs []buy
	for rows.Next() {
		var b buy
		if err := rows.Scan(&b.id, &b.mint, &b.at, &b.pool); err != nil {
			rows.Close()
			return err
		}
		bs = append(bs, b)
	}
	rows.Close()
	for _, b := range bs {
		at := b.at.Add(RuleHold).Truncate(time.Minute)
		// replay asks its recording for the same candle; one the recording
		// does not hold leaves this buy without a rule price
		if _, err := e.Candle(ctx, b.pool, b.mint, at, false); err != nil && e.Cfg.Source != "replay" {
			return err
		}
		var usd float64
		status := "ok"
		err := e.DB.QueryRow(ctx, `select close from cg_candles where pool_address = $1 and timeframe = 'minute' and currency = 'usd'
			and ts <= $2 and ts > $2 - interval '30 minutes' and close is not null order by ts desc limit 1`, b.pool, at).Scan(&usd)
		var price *float64
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			status = "no_price"
		case err != nil:
			return err
		default:
			sol, err := e.SOLUSD(ctx, at)
			if err != nil {
				if e.Cfg.Source == "replay" {
					status = "no_price"
					sol = 0
				} else {
					return err
				}
			}
			if sol > 0 {
				v := usd / sol
				price = &v
			} else {
				status = "no_price"
			}
		}
		if _, err := e.DB.Exec(ctx, `insert into rule_prices (swap_id, at, price_sol, status) values ($1, $2, $3, $4)
			on conflict (swap_id) do nothing`, b.id, at, price, status); err != nil {
			return err
		}
	}
	return nil
}
