-- A market price taken from another trade in the pool just before is exact
-- to the second; only a price from the minute's candle is exact to the minute.
update benchmarks set price_exact = 'second' where price_exact = 'minute' and method = 'trades';
