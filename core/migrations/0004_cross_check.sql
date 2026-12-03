-- F13 CoinGecko cross-check: CoinGecko's own list of a report's trades,
-- read once each time the report finishes, and how that went.
create table cg_wallet_trades (
    wallet_id  bigint not null references wallets(id) on delete cascade,
    tx_hash    text not null,
    pool       text not null default '',
    token      text not null default '',
    kind       text not null default '',
    block_time timestamptz,
    primary key (wallet_id, tx_hash, pool, token, kind)
);
alter table wallets add column cross_check text
    check (cross_check in ('done', 'not_in_recording', 'unavailable'));
alter table wallets add column cross_check_at timestamptz;
