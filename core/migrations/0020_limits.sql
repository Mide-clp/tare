-- Your limits (H6): a person's own four limits for a wallet report. Plan a
-- trade weighs each size against them and Your limits lists the trades that
-- went over. Tare never blocks anything with them. Limits are versioned as
-- exit plans are: saving sets replaced_at on the version in force and adds
-- the next, so every earlier version is kept with the dates it was in force.
create table wallet_limits (
    id             bigserial primary key,
    wallet_id      bigint not null references wallets(id) on delete cascade,
    version        int not null check (version > 0),
    -- the largest single trade, in SOL
    max_trade_sol  double precision not null check (max_trade_sol > 0 and max_trade_sol <= 100000),
    -- the largest share of a pool one trade may be, in percent
    max_pool_pct   double precision not null check (max_pool_pct > 0 and max_pool_pct <= 100),
    -- the most lost in one UTC day on tokens sold in full, in SOL
    daily_loss_sol double precision not null check (daily_loss_sol > 0 and daily_loss_sol <= 100000),
    -- the most price impact one trade may have, in percent
    max_impact_pct double precision not null check (max_impact_pct > 0 and max_impact_pct <= 100),
    created_at     timestamptz not null default now(),
    replaced_at    timestamptz,
    unique (wallet_id, version)
);
-- one version in force per wallet
create unique index wallet_limits_current on wallet_limits (wallet_id) where replaced_at is null;
