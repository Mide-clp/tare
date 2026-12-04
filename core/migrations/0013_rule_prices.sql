-- T5 against a simple rule: for each buy, the token's price 2 hours later
-- (the rule sells every buy then), in SOL, from the pool's minute candles.
-- status: ok, or no_price when the pool had no trade within 30 minutes
-- before that moment.
create table rule_prices (
    swap_id    bigint primary key references swaps(id) on delete cascade,
    at         timestamptz not null,
    price_sol  double precision,
    status     text not null check (status in ('ok', 'no_price')),
    fetched_at timestamptz not null default now()
);
