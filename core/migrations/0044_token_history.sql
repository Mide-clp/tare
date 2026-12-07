-- A token's page shows the wallet's whole history with that token. When the
-- token's trades began before the wallet's stored history, its older
-- transactions are read for that token alone: token_history is when that
-- was asked and how far back it reaches, token_sigs the transactions it
-- added. Those count for the token only: they are not "early" for it, and
-- they do not move how far back the wallet as a whole is read.
create table token_history (
	wallet_id bigint not null references wallets(id) on delete cascade,
	mint text not null,
	asked_at timestamptz not null default now(),
	listed_at timestamptz,
	from_ts timestamptz,
	queued int not null default 0,
	primary key (wallet_id, mint)
);

create table token_sigs (
	wallet_id bigint not null references wallets(id) on delete cascade,
	signature text not null,
	mint text not null,
	primary key (wallet_id, signature)
);
