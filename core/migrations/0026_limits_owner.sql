-- Limits belong to the person who set them, not to the wallet: two people who
-- check the same wallet each keep their own. owner is "user:<id>" or
-- "visitor:<hash>". Limits saved before this go to whoever first asked for
-- the wallet; where that is not known they stay stored with no owner.
alter table wallet_limits add column if not exists owner text not null default '';
update wallet_limits l set owner = w.requested_by from wallets w
where w.id = l.wallet_id and l.owner = '' and w.requested_by is not null and w.requested_by <> '';
alter table wallet_limits drop constraint if exists wallet_limits_wallet_id_version_key;
drop index if exists wallet_limits_current;
create unique index if not exists wallet_limits_owner_version on wallet_limits (wallet_id, owner, version);
-- one version in force per wallet and person
create unique index if not exists wallet_limits_current on wallet_limits (wallet_id, owner) where replaced_at is null;
