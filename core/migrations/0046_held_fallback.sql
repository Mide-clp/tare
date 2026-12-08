-- A held token with no reliable price now still counts in the result, at
-- the best price there is: what Jupiter quotes for selling the holding,
-- else its last pool trade, else zero when it has no pool. fallback_sol is
-- that price per token in SOL, fallback_by where it came from ('jupiter',
-- 'last_trade' or 'no_pool').
alter table positions add column fallback_sol double precision;
alter table positions add column fallback_by text;
alter table positions add column fallback_at timestamptz;

-- Trades left out for want of SOL's dollar price are looked at again at
-- most once a day: the day it last happened.
alter table wallets add column sol_retry_on date;

-- A trade sent back to pricing that way is marked, so the page says the
-- trades are priced again rather than read again.
alter table swaps add column repricing boolean not null default false;
