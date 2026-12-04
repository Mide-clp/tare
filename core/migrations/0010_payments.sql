-- F18 The full cost: SOL a wallet sent, inside a trade, to an account
-- outside the trade (a trading app's fee account, or a sending service's
-- tip account). The account is a third party: kept hashed, with its short
-- form (first and last four characters) for the breakdown's "sent to".
create table payments (
    wallet_id     bigint not null references wallets(id) on delete cascade,
    signature     text not null,
    account_hash  text not null,
    account_short text not null,
    lamports      bigint not null check (lamports > 0),
    block_time    timestamptz not null,
    primary key (wallet_id, signature, account_hash)
);
create index payments_wallet_time on payments (wallet_id, block_time);
