-- A cap on the CoinGecko calls one read of a report may spend (0: no cap),
-- and the calls spent since the read began. Swaps not priced when the cap is
-- reached are left out with reason 'call_budget'.
alter table wallets add column max_cg_calls int not null default 0;
alter table wallets add column cg_calls_this_read int not null default 0;
alter table swaps drop constraint swaps_left_out_reason_check;
alter table swaps add constraint swaps_left_out_reason_check
    check (left_out_reason in ('token_to_token','pool_not_found','no_benchmark','failed_tx','call_budget'));
