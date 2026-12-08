-- A wallet's live report and the replay sample can have the same address.
-- Thus an address is unique for each source, not overall.
alter table wallets drop constraint wallets_address_key;
alter table wallets add constraint wallets_address_source_key unique (address, source);
