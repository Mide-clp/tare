-- Exit plans (H7 Plan your exits): a person's own steps for selling a token
-- they bought, kept per wallet report and token. Tare never sells; it only
-- matches the wallet's sells to the steps. Plans are versioned: saving a new
-- plan sets replaced_at on the one in force and adds the next version, so
-- every earlier plan is kept with the dates it was in force. A version with
-- no steps means the plan was taken off.
create table exit_plans (
    id          bigserial primary key,
    wallet_id   bigint not null references wallets(id) on delete cascade,
    mint        text not null,
    version     int not null check (version > 0),
    created_at  timestamptz not null default now(),
    replaced_at timestamptz,
    unique (wallet_id, mint, version)
);
-- one plan in force per wallet and token
create unique index exit_plans_current on exit_plans (wallet_id, mint) where replaced_at is null;

-- A plan's steps, in order of their price: sell share_pct percent of what
-- was bought (sell 'share'), or just enough to take the SOL put in back
-- (sell 'stake', no share_pct), once the price reaches at_multiple times the
-- average buy price.
create table exit_plan_steps (
    plan_id     bigint not null references exit_plans(id) on delete cascade,
    idx         int not null check (idx between 1 and 8),
    at_multiple double precision not null check (at_multiple > 1 and at_multiple <= 1000),
    sell        text not null check (sell in ('share', 'stake')),
    share_pct   double precision check (share_pct is null or (share_pct > 0 and share_pct <= 100)),
    primary key (plan_id, idx),
    check ((sell = 'share') = (share_pct is not null))
);
