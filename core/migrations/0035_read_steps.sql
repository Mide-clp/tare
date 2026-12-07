-- How long each step of a wallet's read took: listing its signatures,
-- fetching its transactions, parsing them, writing them, and the price calls
-- and pricing after. Summed per wallet and step, for the admin's timing view.
create table if not exists read_steps (
  wallet_id bigint not null references wallets(id) on delete cascade,
  step text not null,
  calls int not null default 0,
  items int not null default 0,
  ms bigint not null default 0,
  first_at timestamptz not null default now(),
  last_at timestamptz not null default now(),
  primary key (wallet_id, step)
);
