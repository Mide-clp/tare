-- Looking at a wallet does not keep it: a follow is a wallet someone checked,
-- and saved marks the ones a signed-in user chose to keep in their account.
-- The wallets accounts hold today stay kept.
alter table follows add column if not exists saved boolean not null default false;
update follows set saved = true where user_id is not null;
