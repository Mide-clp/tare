-- A visitor who is not signed in checks one wallet: the address this browser
-- checked first. Forgetting the wallet does not free the place.
create table if not exists visitor_wallets (
  visitor_hash text primary key,
  address text not null,
  created_at timestamptz not null default now()
);
insert into visitor_wallets (visitor_hash, address)
select distinct on (f.visitor_hash) f.visitor_hash, w.address
from follows f join wallets w on w.id = f.wallet_id
where f.visitor_hash is not null
order by f.visitor_hash, f.created_at desc
on conflict do nothing;
