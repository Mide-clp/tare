-- A report can reach back as far as the period its reader chose (up to a
-- year): want_from is the start asked for, and the reader extends the stored
-- history back to it. Each priced trade says how exact its market price is.
-- A signed-in person's chosen period is kept with their account.
alter table wallets add column if not exists want_from timestamptz;
alter table benchmarks add column if not exists price_exact text;
update benchmarks set price_exact = 'minute' where price_exact is null and grade in ('A', 'B', 'C');
alter table users add column if not exists period text;
