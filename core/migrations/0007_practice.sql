-- Practice mode replaces the user's stop switch.
-- With practice mode on, Plan a trade builds and checks an order but never opens the wallet.
-- Tare never holds a key. The user approves each trade in their own wallet.
-- Practice mode is on by default. To turn it off, the user must confirm.
alter table users add column practice boolean not null default true;
alter table users drop column stopped;
