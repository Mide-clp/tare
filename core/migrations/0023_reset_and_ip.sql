-- An operator's reset of today's call ceiling: the ceiling counts a day's
-- calls from after the last reset (at_calls is the day's count at the reset).
create table if not exists ceiling_resets (
  day      date not null,
  source   text not null,
  at_calls integer not null,
  made_at  timestamptz not null default now()
);

-- The scrambled network address a new report was asked from, so a read that
-- fails gives that address's allowance back too.
alter table wallets add column if not exists requested_ip text;
