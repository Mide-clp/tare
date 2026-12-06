-- A report whose older history is being read for a longer period says so
-- until every trade gained is priced.
alter table wallets add column if not exists extending boolean not null default false;
