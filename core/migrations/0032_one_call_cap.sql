-- Every report reads to the same depth: reports made with a smaller cap of
-- price calls per read get today's, and the trades that cap left unchecked
-- wait again, so each such report finishes by itself.
update wallets set max_cg_calls = 3000 where max_cg_calls between 1 and 2999;
delete from position_log p using swaps s
  where s.left_out_reason = 'call_budget' and p.wallet_id = s.wallet_id and p.signature = s.signature and p.mint = s.mint;
delete from benchmarks b using swaps s where s.left_out_reason = 'call_budget' and b.swap_id = s.id;
update wallets w set status = 'pricing', cg_calls_this_read = 0, updated_at = now()
  where w.status = 'ready' and exists (select 1 from swaps s where s.wallet_id = w.id and s.left_out_reason = 'call_budget');
update swaps set status = 'pending', left_out_reason = null where left_out_reason = 'call_budget';
