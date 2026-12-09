-- A period counts a token held when it began at its value then, not at what
-- it first cost. That value is read once per token and day and kept:
-- price_sol is the price per token in SOL at the day's close, pool the pool
-- it came from, candle_day the day of the close used (the day itself, or the
-- last day before it with a trade when the pool traded again after it), and
-- source 'day', 'before' or 'none' (no market then: zero).
create table opening_prices (
	mint        text not null,
	day         date not null,
	price_sol   double precision not null,
	source      text not null,
	pool        text,
	candle_day  date,
	price_usd   double precision,
	sol_usd     double precision,
	read_at     timestamptz not null default now(),
	primary key (mint, day)
);
