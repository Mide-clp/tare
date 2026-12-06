-- A report that stops at a day's call limit stays open with what it has and
-- continues by itself: resume_at is when its waiting trades are checked next.
alter table wallets add column if not exists resume_at timestamptz;
create index if not exists wallets_resume_at on wallets (resume_at) where resume_at is not null;

-- Reports that stopped with trades checked and trades waiting were marked as
-- failed; they are reports, and go on by themselves.
update wallets w set status = 'ready', status_note = null, resume_at = now()
where w.status = 'error'
  and exists (select 1 from swaps s where s.wallet_id = w.id and s.status = 'priced')
  and exists (select 1 from swaps s where s.wallet_id = w.id and s.status = 'pending');
