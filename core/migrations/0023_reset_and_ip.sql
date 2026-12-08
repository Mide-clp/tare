-- An admin reset of today's call ceiling.
-- The ceiling counts the day's calls after the last reset.
-- at_calls is the day's count at the reset.
create table if not exists ceiling_resets (
  day      date not null,
  source   text not null,
  at_calls integer not null,
  made_at  timestamptz not null default now()
);

-- The hashed network address that asked for a new report.
-- When the read fails, the app gives back that address's allowance too.
alter table wallets add column if not exists requested_ip text;
