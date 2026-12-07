-- The pool a buy's price path was read in: its own, or for a buy made
-- across several pools (or whose pool was not found) the token's pool.
alter table exit_paths add column pool_address text;
