-- A token's logo (GeckoTerminal's token image) and CoinGecko's coin id when
-- CoinGecko lists it as a coin; info_at is when they were read ('' and null
-- when a token has none).
alter table tokens add column image_url text;
alter table tokens add column coin_id text;
alter table tokens add column info_at timestamptz;
