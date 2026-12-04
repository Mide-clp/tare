-- The review pairs buys and sales over up to 180 days (coordinator, 5 Dec):
-- review_from is how far back the wallet's transactions were read for it.
-- Trades before the report's window_from are stored with status left_out
-- and reason 'early': paired in the review, never priced or counted in
-- the cost report.
alter table wallets add column review_from timestamptz;
