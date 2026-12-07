-- Older trades priced before SOL's own hourly and daily price was read have
-- no dollar or SOL cost: they are priced again.
delete from position_log p using swaps s, benchmarks b
  where b.swap_id = s.id and s.status = 'priced' and b.price_exact in ('hour', 'day') and coalesce(b.sol_usd, 0) = 0
  and p.wallet_id = s.wallet_id and p.signature = s.signature and p.mint = s.mint;
update wallets w set status = 'pricing', updated_at = now()
  where w.status = 'ready' and w.resume_at is null and exists (select 1 from swaps s join benchmarks b on b.swap_id = s.id
    where s.wallet_id = w.id and s.status = 'priced' and b.price_exact in ('hour', 'day') and coalesce(b.sol_usd, 0) = 0);
update swaps s set status = 'pending' from benchmarks b
  where b.swap_id = s.id and s.status = 'priced' and b.price_exact in ('hour', 'day') and coalesce(b.sol_usd, 0) = 0;
delete from benchmarks b using swaps s where b.swap_id = s.id and s.status = 'pending';
