-- What exit would have suited you: for each buy, the token's price in SOL
-- over the 24 hours after it, in 5-minute steps (or hourly steps for a buy
-- older than the pool's minute candles reach), from the candles of the pool
-- the buy went through.
--   ref_sol  the price in SOL in the minute of the buy
--   hi, lo, cl  each step's highest, lowest and last price in SOL; null for
--               a step with no trade in the pool
--   status   ok, or no_price when the pool had no candle at all in those
--            24 hours
create table exit_paths (
    swap_id    bigint primary key references swaps(id) on delete cascade,
    start_at   timestamptz not null,
    step_s     int not null,
    ref_sol    double precision,
    hi         double precision[],
    lo         double precision[],
    cl         double precision[],
    status     text not null check (status in ('ok', 'no_price')),
    fetched_at timestamptz not null default now()
);
