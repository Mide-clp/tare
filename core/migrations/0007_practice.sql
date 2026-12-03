-- Practice mode replaces the user's own stop switch. With it on, Plan a trade
-- builds and checks an order but never opens the wallet. Tare never holds a
-- key: a trade the user chooses to place is approved in their own wallet. On
-- by default; turning it off needs a confirmation.
alter table users add column practice boolean not null default true;
alter table users drop column stopped;
