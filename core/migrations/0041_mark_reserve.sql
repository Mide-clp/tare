-- The money in a held token's pools behind its price now (CoinGecko's
-- total_reserve_in_usd), so a price from an empty or dead pool is not used
-- to value a holding. Every price now is read again to fill it in.
alter table positions add column reserve_usd double precision;
update positions set marked_at = null where qty_raw > 0;
