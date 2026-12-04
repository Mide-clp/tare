-- A wallet's live report and the replay sample may be the same address (the
-- operator's demo wallet is both the recorded sample and the live report
-- read every 6 hours), so an address is unique per source, not overall.
alter table wallets drop constraint wallets_address_key;
alter table wallets add constraint wallets_address_source_key unique (address, source);
