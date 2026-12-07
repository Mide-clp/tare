-- Trades left with no market price before hourly and daily candles were
-- used are tried again: a trade is "could not be checked" only when no
-- candle of any length exists for it.
delete from position_log p using swaps s
  where s.left_out_reason = 'no_benchmark' and p.wallet_id = s.wallet_id and p.signature = s.signature and p.mint = s.mint;
delete from benchmarks b using swaps s where s.left_out_reason = 'no_benchmark' and b.swap_id = s.id;
update wallets w set status = 'pricing', updated_at = now()
  where w.status = 'ready' and exists (select 1 from swaps s where s.wallet_id = w.id and s.left_out_reason = 'no_benchmark');
update swaps set status = 'pending', left_out_reason = null where left_out_reason = 'no_benchmark';
