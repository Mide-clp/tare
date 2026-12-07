-- Exit paths priced pool by pool from hourly candles first, then, where the
-- pool's minute candles still reach, the first hour after the buy in
-- 5-minute steps for the short exits.
--   head_start, head_cl  the last price in SOL of each 5 minutes from
--                        head_start (null: the path is known to the hour)
--   head_at              when the first hour was asked for (null: not yet)
--   status failed        the pool's candles could not be read; tried again
--                        after an hour
alter table exit_paths add column head_start timestamptz;
alter table exit_paths add column head_cl double precision[];
alter table exit_paths add column head_at timestamptz;
alter table exit_paths drop constraint exit_paths_status_check;
alter table exit_paths add constraint exit_paths_status_check check (status in ('ok', 'no_price', 'failed'));

-- Why a report stopped for the day: 'wallet' (its own share of calls) or
-- 'day' (the day's calls for every report), and how many calls it had made
-- that day when it stopped.
alter table wallets add column paused_why text;
alter table wallets add column paused_calls int;
