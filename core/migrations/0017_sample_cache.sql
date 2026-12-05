-- One source for the sample (coordinator, 5 Dec): the sample wallet is priced
-- from its recording alone. Market data the live engine stores (pool trades,
-- candles, SOL prices, pools) must not reach the sample's pricing, or the
-- same recording gives different numbers on the preview and on a clean
-- clone. The sample engine connects with search_path tare_sample, tare, so
-- it reads and writes these copies; everything else (wallets, swaps,
-- benchmarks) stays in tare. A later migration that alters one of these
-- tables must alter its tare_sample copy too.
create schema if not exists tare_sample;
create table tare_sample.pools            (like pools including all);
create table tare_sample.token_pools      (like token_pools including all);
create table tare_sample.token_pools_read (like token_pools_read including all);
create table tare_sample.cg_trades        (like cg_trades including all);
create table tare_sample.cg_windows       (like cg_windows including all);
create table tare_sample.cg_candles       (like cg_candles including all);
create table tare_sample.candle_windows   (like candle_windows including all);
create table tare_sample.snapshots        (like snapshots including all);
create table tare_sample.sol_usd          (like sol_usd including all);
