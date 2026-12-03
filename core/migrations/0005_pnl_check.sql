-- F17 P&L cross-check: CoinGecko's realised P&L for the tokens a report
-- traded (its figures cover the wallet's whole history). Live reports only:
-- replay sets never hold this reply (it is the wallet's lifetime P&L).
create table cg_wallet_pnl (
    wallet_id    bigint not null references wallets(id) on delete cascade,
    mint         text not null,
    symbol       text,
    realised_usd double precision,
    buys         int not null,
    sells        int not null,
    primary key (wallet_id, mint)
);
alter table wallets add column pnl_check text
    check (pnl_check in ('done', 'not_in_recording', 'unavailable'));
alter table wallets add column pnl_check_at timestamptz;
