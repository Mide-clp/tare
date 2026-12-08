package pipeline

import "context"

// RetrySOLPrice sends back to pricing the wallet's trades left out for want
// of SOL's dollar price, once that price is stored for their time (SOL's
// minute price within 30 minutes, or its hourly price within 90: the same
// reach the pricing uses). They are priced again from the start: their cost
// basis rows and grades go too. It returns how many went back.
func (e *Engine) RetrySOLPrice(ctx context.Context, id int64) (int, error) {
	tx, err := e.DB.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `select s.id, s.signature from swaps s where s.wallet_id = $1 and s.left_out_reason = 'no_sol_price' and (
			exists (select 1 from sol_usd u where u.minute between s.block_time - interval '30 minutes' and s.block_time + interval '30 minutes' and u.price > 0)
			or exists (select 1 from cg_candles c where c.pool_address in ($2, $3) and c.timeframe = 'hour' and c.currency = 'usd' and c.close > 0
				and c.ts between s.block_time - interval '90 minutes' and s.block_time + interval '90 minutes'))`,
		id, e.Cfg.SOLUSDPool, SOLCoin)
	if err != nil {
		return 0, err
	}
	var ids []int64
	var sigs []string
	for rows.Next() {
		var i int64
		var sg string
		if err := rows.Scan(&i, &sg); err != nil {
			rows.Close()
			return 0, err
		}
		ids, sigs = append(ids, i), append(sigs, sg)
	}
	rows.Close()
	if len(ids) == 0 {
		return 0, nil
	}
	for _, q := range []struct {
		sql string
		arg any
	}{
		{`delete from position_log where wallet_id = $1 and signature = any($2)`, sigs},
		{`delete from benchmarks b using swaps s where s.id = b.swap_id and s.wallet_id = $1 and b.swap_id = any($2)`, ids},
		{`update swaps set status = 'pending', left_out_reason = null where wallet_id = $1 and id = any($2)`, ids},
	} {
		if _, err := tx.Exec(ctx, q.sql, id, q.arg); err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(ctx, `update wallets set status = 'pricing', updated_at = now() where id = $1 and status = 'ready'`, id); err != nil {
		return 0, err
	}
	return len(ids), tx.Commit(ctx)
}
