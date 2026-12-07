-- A trade with no SOL dollar price at its time is left out with that reason.
alter table swaps drop constraint swaps_left_out_reason_check;
alter table swaps add constraint swaps_left_out_reason_check
    check (left_out_reason in ('token_to_token','pool_not_found','no_benchmark','failed_tx','call_budget','no_prices','too_small','early','no_sol_price'));

-- Trades stored as checked without SOL's dollar price at their time: their
-- dollars were saved as zero, so a total either dropped them or counted them
-- at zero. They wait to be checked again (SOL's price now reaches back past
-- the SOL/USDC pool's candles), and their reports go on with them.
with redo as (
	update swaps s set status = 'pending', left_out_reason = null
	from benchmarks b
	where b.swap_id = s.id and s.status = 'priced'
		and (coalesce(b.sol_usd, 0) <= 0 or coalesce(b.notional_usd, 0) <= 0)
	returning s.wallet_id
)
update wallets w set status = 'pricing', cg_calls_this_read = 0, updated_at = now()
where w.status = 'ready' and w.resume_at is null and w.id in (select wallet_id from redo);
