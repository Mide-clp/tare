-- A trade whose pool's prices CoinGecko refused (not a passing outage) is
-- left out with its own reason; the rest of the wallet is still priced.
alter table swaps drop constraint swaps_left_out_reason_check;
alter table swaps add constraint swaps_left_out_reason_check
    check (left_out_reason in ('token_to_token','pool_not_found','no_benchmark','failed_tx','call_budget','no_prices'));
