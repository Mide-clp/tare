-- T3: the trading app a payment went to, when its account is a known app's
-- fee account (internal/apps). Filled when the payment is stored, and for
-- stored payments at start (the account is kept hashed, so this is matched
-- by the hash).
alter table payments add column app text;
