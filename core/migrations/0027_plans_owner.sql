-- Exit plans and the moves marked as known belong to the person who made
-- them, like limits: two people who check the same wallet each keep their
-- own. owner is "user:<id>" or "visitor:<hash>". Rows saved before this go to
-- whoever first asked for the wallet; where that is not known they stay
-- stored with no owner.
alter table exit_plans add column if not exists owner text not null default '';
update exit_plans p set owner = w.requested_by from wallets w
where w.id = p.wallet_id and p.owner = '' and w.requested_by is not null and w.requested_by <> '';
alter table exit_plans drop constraint if exists exit_plans_wallet_id_mint_version_key;
drop index if exists exit_plans_current;
create unique index if not exists exit_plans_owner_version on exit_plans (wallet_id, owner, mint, version);
create unique index if not exists exit_plans_current on exit_plans (wallet_id, owner, mint) where replaced_at is null;

alter table known_moves add column if not exists owner text not null default '';
update known_moves k set owner = w.requested_by from wallets w
where w.id = k.wallet_id and k.owner = '' and w.requested_by is not null and w.requested_by <> '';
alter table known_moves drop constraint if exists known_moves_pkey;
create unique index if not exists known_moves_owner on known_moves (wallet_id, owner, signature);
