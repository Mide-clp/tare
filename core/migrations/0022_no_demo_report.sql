-- No sample or demo report survives: the old sample report's ids, and the
-- demo wallet's live report (matched by the SHA-256 of its address, so the
-- address itself is not written here). Every table holding a report's data
-- (transactions, trades, ledger, follows, shares, plans, limits and the rest)
-- deletes with it (on delete cascade).
delete from wallets
where token in ('demo', 'sample')
   or encode(sha256(convert_to(address, 'UTF8')), 'hex') = 'fa4f72eab8b35d066b52ed8d1a31a92406610f34498a75fefce9c063c339c9fa';
