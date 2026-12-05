-- Live only (operator, 5 Dec): Tare reads real wallets with live data and
-- nothing else. Every stored sample goes: the sample wallet and everything
-- under it, the sample's own copies of the market data, the log of
-- recordings, and the columns that told a sample from a live report.
delete from wallets where demo or source <> 'live';
drop schema if exists tare_sample cascade;
drop table if exists recordings;
alter table wallets drop constraint if exists wallets_address_source_key;
alter table wallets drop column if exists source;
alter table wallets drop column if exists demo;
alter table wallets add constraint wallets_address_key unique (address);
