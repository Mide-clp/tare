-- A user's share links, listed on their account: how often each was opened.
-- An open is a visit: reads through the link less than 30 minutes apart
-- count once. The link's owner opening it does not count.
alter table shares add column opens int not null default 0;
alter table shares add column last_opened_at timestamptz;
