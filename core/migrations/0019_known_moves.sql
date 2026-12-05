-- Unexpected moves (H10): the moves someone who follows a report marked as
-- known. One row per report and transaction; a marked move stays listed but
-- no longer counts as open. The moves themselves are worked out from txs.raw
-- on each read, so nothing else is stored.
create table known_moves (
    wallet_id  bigint not null references wallets(id) on delete cascade,
    signature  text not null,
    marked_at  timestamptz not null default now(),
    primary key (wallet_id, signature)
);
