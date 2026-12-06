-- A report that stops at a day's call limit stays open with what it has and
-- continues by itself: resume_at is when its waiting trades are checked next.
alter table wallets add column if not exists resume_at timestamptz;
create index if not exists wallets_resume_at on wallets (resume_at) where resume_at is not null;
