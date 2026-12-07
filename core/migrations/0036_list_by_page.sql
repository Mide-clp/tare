-- A wallet's older signatures are listed a page a read step, newest first:
-- list_before is the signature the next page starts before (null: nothing
-- older to list), list_stop the date the listing goes back to.
alter table wallets add column if not exists list_before text;
alter table wallets add column if not exists list_stop timestamptz;
