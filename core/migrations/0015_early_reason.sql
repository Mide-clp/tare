-- 'early': a trade before the report's window, read for the review only
-- (0014). Allowed as a left-out reason.
alter table swaps drop constraint swaps_left_out_reason_check;
alter table swaps add constraint swaps_left_out_reason_check
    check (left_out_reason in ('token_to_token','pool_not_found','no_benchmark','failed_tx','call_budget','no_prices','too_small','early'));
