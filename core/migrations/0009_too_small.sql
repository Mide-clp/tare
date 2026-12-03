-- A trade under 0.01 SOL is listed but not priced: at that size the token's
-- smallest unit and the pool's rounding swamp its price (a 0.002 USDC buy of
-- 1 raw unit read as costing 3,400% on the preview, 4 Dec 2026).
alter table swaps drop constraint swaps_left_out_reason_check;
alter table swaps add constraint swaps_left_out_reason_check
    check (left_out_reason in ('token_to_token','pool_not_found','no_benchmark','failed_tx','call_budget','no_prices','too_small'));
