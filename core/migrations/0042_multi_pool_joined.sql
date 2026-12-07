-- A trade routed through more than one pool keeps its slippage as one figure,
-- price impact or delay (engine fp-bench-6). Its reason already said the two
-- can't be split, but the stored split still put them apart: an 8.73 SOL RWA
-- sale on 13 Nov, priced 0 s after the trade before it, read as all delay
-- because the pool's other trades of its size, minutes around it, got more.
-- The parts join as the engine now joins them (all of it under price impact,
-- shown as "not sure which"), and the reason says why where it did not yet.
update benchmarks b set
	joined = true,
	impact_bps = case when b.impact_bps is null and b.timing_bps is null then null else coalesce(b.impact_bps, 0) + coalesce(b.timing_bps, 0) end,
	timing_bps = case when b.timing_bps is null then null else 0 end,
	impact_usd = case when b.impact_usd is null and b.timing_usd is null then null else coalesce(b.impact_usd, 0) + coalesce(b.timing_usd, 0) end,
	timing_usd = case when b.timing_usd is null then null else 0 end,
	grade_reason = case when b.grade_reason like '%more than one pool%' then b.grade_reason
		else b.grade_reason || ' The trade went through more than one pool, so price impact and delay can''t be split.' end
from swaps s
where s.id = b.swap_id and s.multi_pool and b.method = 'trades' and not b.joined;
