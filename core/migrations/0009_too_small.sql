-- A trade under 0.01 SOL is listed but not priced.
-- At that size, the token's smallest unit and the pool's rounding hide its price.
-- Example: a 0.002 USDC buy of 1 raw unit shows a cost of 3,400%.
alter table swaps drop constraint swaps_left_out_reason_check;
alter table swaps add constraint swaps_left_out_reason_check
    check (left_out_reason in ('token_to_token','pool_not_found','no_benchmark','failed_tx','call_budget','no_prices','too_small'));
