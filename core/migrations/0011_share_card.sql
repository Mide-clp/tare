-- Share links for the share card (F19). A visitor may make one for a report
-- they follow (product review 4, C5): it is kept against the visitor's hash,
-- cannot be taken back, and ends after 30 days like every new link. The
-- owner chooses whether the card shows the wallet's short address.
alter table shares alter column user_id drop not null;
alter table shares add column visitor_hash text;
alter table shares add column expires_at timestamptz;
alter table shares add column show_address boolean not null default false;
alter table shares add constraint shares_maker check (user_id is not null or visitor_hash is not null);
