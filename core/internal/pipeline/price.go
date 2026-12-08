package pipeline

import (
	"context"
	"errors"
	"fmt"
	"github.com/mide-clp/tare/internal/callctx"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/tare/internal/benchmark"
	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/solana/decode"
	"github.com/mide-clp/tare/internal/sources"
	"github.com/mide-clp/tare/internal/swaps"
)

// Windows of pool trades are fetched in whole UTC hours, so the same window
// is never fetched twice.
const tradeBlock = time.Hour

// Candles are fetched in blocks of 1,000 minutes aligned on the epoch.
const candleBlock = 1000 * time.Minute

// MinSizeSOL is the smallest trade Tare prices.
const MinSizeSOL = 0.01

// OtherPoolsMinSOL is the smallest trade whose other pools are read for it
// (a call or two each); a smaller one is compared only where those pools'
// trades are already stored.
const OtherPoolsMinSOL = 1.0

// Around a swap: trades from 30 minutes before to 5 minutes after.
const (
	// narrow is the first look around a swap, in blocks of narrowBlock;
	// busyTrades in it are enough to skip the hours (grade A needs 5 of
	// about the swap's size within 5 minutes and a trade within 10 s)
	narrow      = 90 * time.Second
	narrowBlock = 3 * time.Minute
	busyTrades  = 25
	lookBack    = 30 * time.Minute
	lookAhead   = 30 * time.Minute
)

// TokenPoolsTTL is how long a token's pool list is kept.
const TokenPoolsTTL = 24 * time.Hour

type pendingSwap struct {
	ID        int64
	Sig       string
	Mint      string
	Side      string
	TokenRaw  string
	TokenDec  int
	QuoteMint string
	QuoteRaw  string
	QuoteDec  int
	Slot      int64
	At        time.Time
	Fees      int64 // base + priority + tip + front end, lamports
	Multi     bool
	Raw       []byte
}

// PriceWallet prices at most PriceBatch pending swaps of a wallet and
// reports whether none is left (the wallet is ready). A report with a call
// cap goes newest first, so what the cap leaves out is the oldest trading;
// one without goes oldest first.
func (e *Engine) PriceWallet(ctx context.Context, id int64) (bool, error) {
	return e.priceWallet(ctx, id, e.Cfg.PriceBatch)
}

// readingBatch is how many trades are priced between two read batches: a
// few, so the report opens early and reading is not held up.
const readingBatch = 5

func (e *Engine) priceWallet(ctx context.Context, id int64, batch int) (bool, error) {
	ctx = callctx.WithWallet(ctx, id)
	start, priced := time.Now(), 0
	defer func() {
		if priced > 0 {
			e.timeStep(ctx, id, StepPricing, 0, priced, time.Since(start))
		}
	}()
	rows, err := e.DB.Query(ctx, `select s.id, s.signature, s.mint, s.side, s.token_raw::text, s.token_decimals, s.quote_mint,
		s.quote_raw::text, s.quote_decimals, s.slot, s.block_time, s.fee_base + s.fee_priority + s.tip + s.front_end_fee, s.multi_pool, t.raw
		from swaps s join txs t on t.wallet_id = s.wallet_id and t.signature = s.signature
		join wallets w on w.id = s.wallet_id
		where s.wallet_id = $1 and s.status = 'pending'
		order by case when w.max_cg_calls > 0 then -extract(epoch from s.block_time) else extract(epoch from s.block_time) end,
			case when w.max_cg_calls > 0 then -s.id else s.id end limit $2`, id, batch)
	if err != nil {
		return false, err
	}
	var ps []pendingSwap
	for rows.Next() {
		var p pendingSwap
		if err := rows.Scan(&p.ID, &p.Sig, &p.Mint, &p.Side, &p.TokenRaw, &p.TokenDec, &p.QuoteMint, &p.QuoteRaw, &p.QuoteDec,
			&p.Slot, &p.At, &p.Fees, &p.Multi, &p.Raw); err != nil {
			rows.Close()
			return false, err
		}
		ps = append(ps, p)
	}
	rows.Close()
	// One trade CoinGecko will not price is left out with its reason and the
	// rest go on; three failures in a row mean CoinGecko itself is not
	// answering, and pricing stops with the trades still waiting.
	failed := 0
	for _, p := range ps {
		if over, err := e.overBudget(ctx, id); err != nil {
			return false, err
		} else if over {
			if err := e.leaveOutRest(ctx, id); err != nil {
				return false, err
			}
			break
		}
		if err := e.priceOne(ctx, id, p); err != nil {
			switch {
			case errors.Is(err, cg.ErrNoAnalyst):
				// fall through to candles: price what can be priced
				e.Logf("no Analyst access: pricing from candles")
			case ctx.Err() != nil:
				return false, ctx.Err()
			case sources.Stopped(err):
				// a day's limit, not a fault: the trade stays waiting and the report goes on tomorrow
				return false, err
			default:
				failed++
				e.Logf("wallet %d: price %s: %v", id, short(p.Sig), err)
				if failed >= 3 {
					return false, fmt.Errorf("price %s: %w", short(p.Sig), err)
				}
				if err := e.leaveOut(ctx, id, p, "no_prices", 0, 0, "Could not be checked: prices for its pool were not available."); err != nil {
					return false, err
				}
			}
			continue
		}
		failed = 0
		priced++
	}
	// Left-out swaps (token-to-token) still get their size and their cost-basis row.
	if err := e.sizeLeftOut(ctx, id); err != nil {
		return false, err
	}
	var status string
	// while the wallet is still being read it stays 'reading': the trades
	// priced so far open as a report marked still reading
	err = e.DB.QueryRow(ctx, `update wallets set status = case when status in ('queued', 'reading') then status
		when exists (select 1 from swaps where wallet_id = $1 and status = 'pending') then 'pricing' else 'ready' end,
		extending = extending and (status in ('queued', 'reading') or exists (select 1 from swaps where wallet_id = $1 and status = 'pending')), swaps_found = (select count(*) from swaps where wallet_id = $1 and `+NotEarly+`), updated_at = now() where id = $1
		returning status`, id).Scan(&status)
	return status == "ready", err
}

func short(s string) string {
	if len(s) < 10 {
		return s
	}
	return s[:4] + "…" + s[len(s)-4:]
}

// older reports if a trade is before the first window of a report.
// An older trade uses its pool's hourly prices, else daily prices.
// One read serves all trades in the pool over about six weeks.
// Thus a year's history fits in a wallet's daily share of calls.
// Newer trades use the trades around them.
func (e *Engine) older(t time.Time) bool {
	return e.Cfg.Window > 0 && e.Cfg.Now().Sub(t) > e.Cfg.Window
}

func (e *Engine) priceOne(ctx context.Context, walletID int64, p pendingSwap) error {
	older := e.older(p.At)
	sol := e.SOLUSD
	if older {
		sol = e.SOLUSDHour
	}
	solUSD, err := sol(ctx, p.At)
	if err != nil {
		// a day's limit stops the read with the trade still waiting; any
		// other failure leaves the trade without dollar figures
		if sources.Stopped(err) {
			return err
		}
		e.Logf("wallet %d: SOL price for %s: %v", walletID, short(p.Sig), err)
	}
	// Without SOL's dollar price a trade's cost cannot be said in SOL or in
	// dollars: it is left out with its reason, never counted at zero.
	if solUSD <= 0 {
		return e.leaveOut(ctx, walletID, p, "no_sol_price", 0, 0, "Could not be checked: SOL's dollar price at the time of this trade was not available.")
	}
	quoteUSD := 0.0
	switch p.QuoteMint {
	case swaps.WSOL, decode.Token2022NativeMint:
		quoteUSD = solUSD
	case swaps.USDC, swaps.USDT:
		quoteUSD = 1
	}
	leg := swaps.Leg{TokenRaw: p.TokenRaw, TokenDecimals: p.TokenDec, QuoteRaw: p.QuoteRaw, QuoteDecimals: p.QuoteDec, QuoteMint: p.QuoteMint}
	sizeUSD := leg.QuoteAmount() * quoteUSD

	// A trade under MinSizeSOL is too small to measure: listed, not priced,
	// and it spends no CoinGecko call.
	sizeSOL := 0.0
	switch {
	case leg.QuoteIsSOL():
		sizeSOL = leg.QuoteAmount()
	case solUSD > 0:
		sizeSOL = sizeUSD / solUSD
	}
	if (leg.QuoteIsSOL() || solUSD > 0) && sizeSOL < MinSizeSOL {
		return e.leaveOut(ctx, walletID, p, "too_small", sizeUSD, solUSD, "Too small to measure: under 0.01 SOL, the token's smallest unit and the pool's rounding outweigh the price.")
	}

	// Pool match
	refs, err := e.TokenPools(ctx, p.Mint)
	if err != nil && !errors.Is(err, cg.ErrNotFound) {
		return err
	}
	tx, derr := decode.ParseNotification(p.Raw)
	if derr != nil {
		return derr
	}
	m := swaps.MatchPool(tx.Accounts, refs, p.QuoteMint)
	if m.Pool == nil {
		return e.leaveOut(ctx, walletID, p, "pool_not_found", sizeUSD, solUSD, "Could not be checked: GeckoTerminal does not list the pool this trade used.")
	}
	pool := m.Pool.Address
	multi := p.Multi || m.Multi
	if older {
		return e.priceOlder(ctx, walletID, p, pool, m, multi, leg, sizeUSD, solUSD, quoteUSD)
	}

	// The pool's trades around the swap. A busy pool trades thousands
	// of times an hour, and its whole hours cost CoinGecko 20 or more pages a
	// trade (about 8 s a trade). So the 3 minutes
	// around the swap come first; when they hold enough trades to be very
	// sure, the hours are not read.
	from, to := p.At.Add(-lookBack), p.At.Add(lookAhead)
	var cgts []storedTrade
	nf, nt := p.At.Add(-narrow), p.At.Add(narrow)
	if err := e.ensureTrades(ctx, pool, nf, nt, narrowBlock); err != nil && !errors.Is(err, cg.ErrNoAnalyst) {
		return err
	}
	if near, err := e.loadTrades(ctx, pool, nf, nt); err != nil {
		return err
	} else if len(near) >= busyTrades {
		cgts = near
	}
	if cgts == nil {
		if err := e.EnsureTrades(ctx, pool, from, to); err != nil && !errors.Is(err, cg.ErrNoAnalyst) {
			return err
		}
		var err error
		cgts, err = e.loadTrades(ctx, pool, from, to)
		if err != nil {
			return err
		}
	}
	bts := toBench(cgts, p.Mint, p.QuoteMint)

	// the candle the swap fell in, only when no trade is close enough
	var candle *benchmark.Candle
	needCandle := true
	var prev *benchmark.Trade
	for i := range bts {
		if bts[i].Block < p.Slot && bts[i].TxHash != p.Sig {
			prev = &bts[i]
		}
	}
	if prev != nil && p.At.Sub(prev.At) <= 60*time.Second {
		needCandle = false
	}
	if needCandle {
		native := m.Pool.BaseMint == p.QuoteMint || m.Pool.QuoteMint == p.QuoteMint
		candle, err = e.Candle(ctx, pool, p.Mint, p.At, native)
		if err != nil && !errors.Is(err, cg.ErrNoAnalyst) {
			e.Logf("candle %s: %v", short(pool), err)
		}
	}

	sw := benchmark.Swap{Signature: p.Sig, Slot: p.Slot, At: p.At, Side: benchmark.Side(p.Side), TokenAmt: leg.TokenAmount(),
		QuoteAmt: leg.QuoteAmount(), QuoteIsSOL: leg.QuoteIsSOL(), SizeUSD: sizeUSD, FeesLamports: p.Fees, SolUSD: solUSD,
		QuoteUSD: quoteUSD, MultiPool: multi}
	res := benchmark.Price(sw, bts, candle, benchmark.DefaultParams)

	// Other pools
	var others []otherPool
	if res.Grade != benchmark.GradeNone && res.ArrivalPx > 0 {
		others = e.otherPools(ctx, p, refs, pool, res, sw, sizeSOL >= OtherPoolsMinSOL)
	}
	return e.saveBenchmark(ctx, walletID, p, pool, m.Source, multi, sizeUSD, solUSD, res, cgts, others)
}

// priceOlder compares an older trade with its pool's hourly price (or the
// day's), with no trade-by-trade read and no other pools.
func (e *Engine) priceOlder(ctx context.Context, walletID int64, p pendingSwap, pool string, m swaps.Match, multi bool, leg swaps.Leg,
	sizeUSD, solUSD, quoteUSD float64) error {
	native := m.Pool.BaseMint == p.QuoteMint || m.Pool.QuoteMint == p.QuoteMint
	candle, err := e.candleIn(ctx, pool, p.Mint, p.At, native, []string{"hour", "day"})
	if err != nil {
		if sources.Stopped(err) || errors.Is(err, cg.ErrNoAnalyst) {
			return err
		}
		e.Logf("candle %s: %v", short(pool), err)
	}
	sw := benchmark.Swap{Signature: p.Sig, Slot: p.Slot, At: p.At, Side: benchmark.Side(p.Side), TokenAmt: leg.TokenAmount(),
		QuoteAmt: leg.QuoteAmount(), QuoteIsSOL: leg.QuoteIsSOL(), SizeUSD: sizeUSD, FeesLamports: p.Fees, SolUSD: solUSD,
		QuoteUSD: quoteUSD, MultiPool: multi}
	res := benchmark.Price(sw, nil, candle, benchmark.DefaultParams)
	if res.Grade == benchmark.GradeNone && res.LeftOut == benchmark.LeftNoBenchmark {
		res.GradeReason = "Could not be checked: no trade in this pool in that hour or on that day."
	}
	return e.saveBenchmark(ctx, walletID, p, pool, m.Source, multi, sizeUSD, solUSD, res, nil, nil)
}

// SOLUSDHour is SOL's dollar price in the hour of t, from the SOL/USDC
// pool's hourly candles (one call covers about six weeks), else the day's.
func (e *Engine) SOLUSDHour(ctx context.Context, t time.Time) (float64, error) {
	if e.Cfg.SOLUSDPool == "" {
		return 0, fmt.Errorf("no SOL/USDC pool set")
	}
	for _, f := range []string{"hour", "day"} {
		at := t.UTC().Truncate(frameUnit(f))
		if err := e.ensureFrame(ctx, e.Cfg.SOLUSDPool, f, "usd", "", frameBlockEnd(at, f)); err != nil {
			return 0, err
		}
		var v float64
		if err := e.DB.QueryRow(ctx, `select close from cg_candles where pool_address = $1 and timeframe = $2 and currency = 'usd'
			and ts <= $3 and ts > $3 - $4::interval and close > 0 order by ts desc limit 1`,
			e.Cfg.SOLUSDPool, f, at, fmt.Sprintf("%d seconds", int(3*frameUnit(f)/time.Second))).Scan(&v); err == nil {
			return v, nil
		}
	}
	// else a SOL price already stored near t: the minute prices, then
	// CoinGecko's hourly SOL coin price (the ones RetrySOLPrice counts)
	var v float64
	if err := e.DB.QueryRow(ctx, `select price from (
			(select price, abs(extract(epoch from minute - $1)) d from sol_usd
				where minute between $1 - interval '30 minutes' and $1 + interval '30 minutes' and price > 0 order by d limit 1)
			union all
			(select close, 3600 + abs(extract(epoch from ts - $1)) from cg_candles where pool_address = $2 and timeframe = 'hour' and currency = 'usd'
				and close > 0 and ts between $1 - interval '90 minutes' and $1 + interval '90 minutes' order by 2 limit 1)) x
		order by d limit 1`, t.UTC(), SOLCoin).Scan(&v); err == nil && v > 0 {
		return v, nil
	}
	return 0, fmt.Errorf("no SOL price near %s", t.Format(time.RFC3339))
}

type otherPool struct {
	Address string
	CostBps float64
	N       int
}

// otherPools prices the same size in the token's other pools at the same minute.
// It uses the median price of same-side trades in each pool.
// It compares that price with this swap's fair price, and adds this swap's fees.
// It does not list a pool with no such trade in that minute.
//
// Only a trade of OtherPoolsMinSOL or more reads the other pools.
// A smaller trade uses only stored data.
// Thus a wallet with many small trades spends its calls on its own prices.
func (e *Engine) otherPools(ctx context.Context, p pendingSwap, refs []swaps.PoolRef, used string, res benchmark.Result, sw benchmark.Swap, read bool) []otherPool {
	var out []otherPool
	minute := p.At.Truncate(time.Minute)
	// The app lists up to 3 pools and reads at most 2.
	// Some tokens have dozens of pools, and each read costs one call.
	n, tried, maxTried := 0, 0, 2
	for _, r := range refs {
		if r.Address == used || n >= 3 || tried >= maxTried {
			continue
		}
		tried++
		// one minute is needed, so reads take that minute, not the hour
		// (other pools cost most of a light wallet's CoinGecko calls)
		if !read {
			var have bool
			if err := e.DB.QueryRow(ctx, `select exists (select 1 from cg_windows where pool_address = $1 and from_ts <= $2 and to_ts >= $3 and complete)`,
				r.Address, minute, minute.Add(time.Minute)).Scan(&have); err != nil || !have {
				continue
			}
		} else if err := e.ensureTrades(ctx, r.Address, minute, minute.Add(time.Minute), time.Minute); err != nil {
			continue
		}
		cgts, err := e.loadTrades(ctx, r.Address, minute, minute.Add(time.Minute))
		if err != nil {
			continue
		}
		var px []float64
		for _, t := range toBench(cgts, p.Mint, p.QuoteMint) {
			if string(t.Side) != p.Side {
				continue
			}
			v := t.PriceQ
			if res.InUSD || v <= 0 {
				v = t.PriceUSD
				if !res.InUSD && sw.QuoteUSD > 0 {
					v = t.PriceUSD / sw.QuoteUSD
				}
			}
			if v > 0 {
				px = append(px, v)
			}
		}
		if len(px) == 0 {
			continue
		}
		c := benchmark.CostBps(sw.Side, res.ArrivalPx, benchmark.Median(px)) + res.FeesBps
		out = append(out, otherPool{Address: r.Address, CostBps: c, N: len(px)})
		n++
	}
	return out
}

func toBench(ts []storedTrade, mint, quote string) []benchmark.Trade {
	var out []benchmark.Trade
	for _, t := range ts {
		var b benchmark.Trade
		b.ID, b.TxHash, b.Block, b.At, b.VolumeUSD, b.Anomalous = t.ID, t.TxHash, t.Block, t.At, t.VolumeUSD, t.Anomalous
		var counter string
		var counterAmt float64
		switch mint {
		case t.To:
			b.Side, b.TokenAmt, counter, counterAmt = benchmark.Buy, t.ToAmt, t.From, t.FromAmt
			b.PriceUSD = t.PriceToUSD
		case t.From:
			b.Side, b.TokenAmt, counter, counterAmt = benchmark.Sell, t.FromAmt, t.To, t.ToAmt
			b.PriceUSD = t.PriceFromUSD
		default:
			continue
		}
		if b.TokenAmt <= 0 {
			continue
		}
		if counter == quote || (isSOL(counter) && isSOL(quote)) {
			b.PriceQ = counterAmt / b.TokenAmt
		}
		out = append(out, b)
	}
	return out
}

func isSOL(m string) bool { return m == swaps.WSOL || m == decode.Token2022NativeMint }

type storedTrade struct {
	ID, TxHash, From, To                string
	Block                               int64
	At                                  time.Time
	FromAmt, ToAmt                      float64
	PriceFromUSD, PriceToUSD, VolumeUSD float64
	Anomalous                           bool
	Snapshot                            string
}

func (e *Engine) loadTrades(ctx context.Context, pool string, from, to time.Time) ([]storedTrade, error) {
	rows, err := e.DB.Query(ctx, `select trade_id, tx_hash, from_token, to_token, block_number, block_time, from_amount, to_amount,
		coalesce(price_from_usd, 0), coalesce(price_to_usd, 0), coalesce(volume_usd, 0), anomalous, coalesce(snapshot_hash, '')
		from cg_trades where pool_address = $1 and block_time >= $2 and block_time < $3 order by block_number, block_time, trade_id`, pool, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []storedTrade
	for rows.Next() {
		var t storedTrade
		if err := rows.Scan(&t.ID, &t.TxHash, &t.From, &t.To, &t.Block, &t.At, &t.FromAmt, &t.ToAmt, &t.PriceFromUSD, &t.PriceToUSD,
			&t.VolumeUSD, &t.Anomalous, &t.Snapshot); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// EnsureTrades fetches every whole hour of the pool's trades that covers
// [from, to) and is not stored yet.
func (e *Engine) EnsureTrades(ctx context.Context, pool string, from, to time.Time) error {
	return e.ensureTrades(ctx, pool, from, to, tradeBlock)
}

func (e *Engine) ensureTrades(ctx context.Context, pool string, from, to time.Time, block time.Duration) error {
	// CoinGecko refuses a range that ends in the future
	// (400 "to/from cannot be in the future").
	// Read the current hour up to now and mark it as not complete.
	// A later trade then reads it again.
	now := e.Cfg.Now().Add(-5 * time.Second)
	for h := from.Truncate(block); h.Before(to) && h.Before(now); h = h.Add(block) {
		end := h.Add(block)
		upTo, whole := end, true
		if end.After(now) {
			upTo, whole = now, false
		}
		var done bool
		// Any complete window that covers this block is sufficient.
		// An hour covers its smaller blocks.
		// A read of the current block is sufficient if it is newer than the part needed.
		// Thus trades a few minutes apart share one read.
		need := end
		if to.Before(need) {
			need = to
		}
		err := e.DB.QueryRow(ctx, `select exists (select 1 from cg_windows where pool_address = $1 and from_ts <= $2 and to_ts >= $3
			and (complete or fetched_at - interval '5 seconds' >= $4))`, pool, h, end, need).Scan(&done)
		if err != nil {
			return err
		}
		if done {
			continue
		}
		ts, pages, err := e.CG.TradesWindow(ctx, pool, h, upTo)
		if err != nil {
			return err
		}
		if err := e.saveTrades(ctx, pool, h, end, ts, pages, whole); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) saveTrades(ctx context.Context, pool string, from, to time.Time, ts []cg.Trade, pages int, whole bool) error {
	tx, err := e.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	b := &pgx.Batch{}
	seen := map[string]bool{}
	for _, t := range ts {
		b.Queue(`insert into cg_trades (trade_id, pool_address, tx_hash, block_number, block_time, kind, from_token, to_token,
			from_amount, to_amount, price_from_usd, price_to_usd, volume_usd, sender_hash, anomalous, snapshot_hash)
			values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16) on conflict (trade_id) do nothing`,
			t.ID, pool, t.TxHash, t.BlockNumber, t.BlockTime, t.Kind, t.FromToken, t.ToToken, t.FromAmount, t.ToAmount,
			t.PriceFromUSD, t.PriceToUSD, t.VolumeUSD, e.Hash.Hash(t.TxFromAddress), t.Anomalous, t.SnapshotHash)
		if t.SnapshotHash != "" && !seen[t.SnapshotHash] {
			seen[t.SnapshotHash] = true
			b.Queue(`insert into snapshots (hash, url, endpoint, fetched_at, source) values ($1, $2, $3, $4, $5)
				on conflict (hash) do nothing`, t.SnapshotHash, poolTradesURL(pool), cg.EpTradesRange, t.FetchedAt, e.source())
		}
	}
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into cg_windows (pool_address, from_ts, to_ts, complete, pages, trades) values ($1, $2, $3, $6, $4, $5)
		on conflict (pool_address, from_ts, to_ts) do update set complete = excluded.complete, pages = excluded.pages, trades = excluded.trades, fetched_at = now()`,
		pool, from, to, pages, len(ts), whole); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func poolTradesURL(pool string) string {
	return "/onchain/networks/solana/pools/" + pool + "/trades/range"
}

func (e *Engine) source() string { return "live" }

// TokenPools is the token's CoinGecko pools, read again after 24 hours.
func (e *Engine) TokenPools(ctx context.Context, mint string) ([]swaps.PoolRef, error) {
	var at time.Time
	err := e.DB.QueryRow(ctx, `select fetched_at from token_pools_read where mint = $1`, mint).Scan(&at)
	fresh := err == nil && e.Cfg.Now().Sub(at) < TokenPoolsTTL
	if !fresh {
		ps, err := e.CG.TokenPools(ctx, mint)
		if err != nil && !errors.Is(err, cg.ErrNotFound) {
			return nil, err
		}
		if err := e.savePools(ctx, mint, ps); err != nil {
			return nil, err
		}
	}
	rows, err := e.DB.Query(ctx, `select p.address, coalesce(p.base_mint, ''), coalesce(p.quote_mint, ''), tp.rank
		from token_pools tp join pools p on p.address = tp.pool_address where tp.mint = $1 order by tp.rank`, mint)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []swaps.PoolRef
	for rows.Next() {
		var r swaps.PoolRef
		if err := rows.Scan(&r.Address, &r.BaseMint, &r.QuoteMint, &r.Rank); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (e *Engine) savePools(ctx context.Context, mint string, ps []cg.Pool) error {
	tx, err := e.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `delete from token_pools where mint = $1`, mint); err != nil {
		return err
	}
	for i, p := range ps {
		if err := upsertPool(ctx, tx, p); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into token_pools (mint, pool_address, rank, fetched_at) values ($1, $2, $3, $4)
			on conflict do nothing`, mint, p.Address, i, p.FetchedAt); err != nil {
			return err
		}
		// a symbol from the pool's name, "MOSS / SOL" -> MOSS
		if p.BaseMint == mint {
			sym := strings.TrimSpace(strings.SplitN(CleanSymbol(p.Name), "/", 2)[0])
			if f := strings.Fields(sym); len(f) > 0 {
				sym = f[0]
			}
			sym = CleanSymbol(sym)
			if _, err := tx.Exec(ctx, `insert into tokens (mint, symbol, name, fetched_at) values ($1, nullif($2, ''), nullif($2, ''), now())
				on conflict (mint) do update set symbol = coalesce(nullif(tokens.symbol, ''), excluded.symbol)`, mint, sym); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec(ctx, `insert into token_pools_read (mint, fetched_at, pools) values ($1, $2, $3)
		on conflict (mint) do update set fetched_at = excluded.fetched_at, pools = excluded.pools`, mint, e.Cfg.Now(), len(ps)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func upsertPool(ctx context.Context, tx pgx.Tx, p cg.Pool) error {
	_, err := tx.Exec(ctx, `insert into pools (address, dex, name, base_mint, quote_mint, reserve_usd, volume_24h_usd, created_at, fetched_at, snapshot_hash)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) on conflict (address) do update set dex = excluded.dex, name = excluded.name,
		base_mint = excluded.base_mint, quote_mint = excluded.quote_mint, reserve_usd = excluded.reserve_usd,
		volume_24h_usd = excluded.volume_24h_usd, created_at = excluded.created_at, fetched_at = excluded.fetched_at, snapshot_hash = excluded.snapshot_hash`,
		p.Address, p.Dex, CleanSymbol(p.Name), p.BaseMint, p.QuoteMint, p.ReserveUSD, p.Volume24USD, nullTime(p.CreatedAt), p.FetchedAt, p.Hash)
	return err
}

func nullTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func blockEnd(t time.Time) time.Time { return frameBlockEnd(t, "minute") }

// frameUnit is one candle's length.
func frameUnit(frame string) time.Duration {
	switch frame {
	case "hour":
		return time.Hour
	case "day":
		return 24 * time.Hour
	}
	return time.Minute
}

// frameBlockEnd is the end of the block of 1,000 candles t falls in.
func frameBlockEnd(t time.Time, frame string) time.Time {
	b := int64(1000 * frameUnit(frame) / time.Second)
	u := t.Unix()
	return time.Unix((u/b+1)*b, 0).UTC()
}

// MinuteReach is how far back a pool's minute candles are asked for; an
// older trade goes straight to its hour.
const MinuteReach = 175 * 24 * time.Hour

// SOLUSD is SOL's dollar price at the minute of t, from the SOL/USDC pool's
// candles (the close of the minute before, or the nearest within 30 min).
func (e *Engine) SOLUSD(ctx context.Context, t time.Time) (float64, error) {
	if e.Cfg.SOLUSDPool == "" {
		return 0, fmt.Errorf("no SOL/USDC pool set")
	}
	m := t.Truncate(time.Minute)
	if v, ok := e.nearestSOL(ctx, m); ok {
		return v, nil
	}
	// minute candles reach back about MinuteReach; an older time goes
	// straight to the hour, and a minute read that fails for a reason other
	// than a day's limit leaves the hour and the day to try
	if e.Cfg.Now().Sub(t) <= MinuteReach {
		err := e.ensureCandles(ctx, e.Cfg.SOLUSDPool, "usd", "", blockEnd(m))
		if err != nil && (sources.Stopped(err) || ctx.Err() != nil) {
			return 0, err
		}
		if err == nil {
			// copy into sol_usd
			if _, err := e.DB.Exec(ctx, `insert into sol_usd (minute, price) select ts, close from cg_candles
				where pool_address = $1 and timeframe = 'minute' and currency = 'usd' and close > 0 on conflict do nothing`, e.Cfg.SOLUSDPool); err != nil {
				return 0, err
			}
			if v, ok := e.nearestSOL(ctx, m); ok {
				return v, nil
			}
		}
	}
	// older than the minute candles reach: that hour's price, else that day's
	for _, f := range []string{"hour", "day"} {
		at := t.UTC().Truncate(frameUnit(f))
		if err := e.ensureFrame(ctx, e.Cfg.SOLUSDPool, f, "usd", "", frameBlockEnd(at, f)); err != nil {
			if sources.Stopped(err) || ctx.Err() != nil {
				return 0, err
			}
			continue
		}
		var v float64
		if err := e.DB.QueryRow(ctx, `select close from cg_candles where pool_address = $1 and timeframe = $2 and currency = 'usd' and ts = $3 and close > 0`,
			e.Cfg.SOLUSDPool, f, at).Scan(&v); err == nil {
			return v, nil
		}
	}
	// older than the pool's candles go (about 180 days for the SOL/USDC
	// pool): SOL's own hourly price from CoinGecko, which reaches back years
	if v, err := e.coinSOL(ctx, t); err != nil {
		return 0, err
	} else if v > 0 {
		return v, nil
	}
	return 0, fmt.Errorf("no SOL price near %s", m.Format(time.RFC3339))
}

// SOLCoin is where coinSOL keeps SOL's coin prices among the candles: a name
// no pool address can have.
const SOLCoin = "coin:solana"

// coinBlock is the length of one read of SOL's coin prices: under 90 days,
// so CoinGecko answers with a price every hour.
const coinBlock = 80 * 24 * time.Hour

// coinSOL is SOL's dollar price nearest t (within 90 minutes) from
// CoinGecko's SOL prices, read once per 80-day block; 0 when there is none.
func (e *Engine) coinSOL(ctx context.Context, t time.Time) (float64, error) {
	b := int64(coinBlock / time.Second)
	end := time.Unix((t.Unix()/b+1)*b, 0).UTC()
	var n int
	if err := e.DB.QueryRow(ctx, `select bars from candle_windows where pool_address = $1 and timeframe = 'hour' and currency = 'usd' and before_ts = $2`,
		SOLCoin, end).Scan(&n); err != nil {
		to := end
		if now := e.Cfg.Now(); to.After(now) {
			to = now
		}
		ps, hash, err := e.CG.CoinChart(ctx, "solana", end.Add(-coinBlock), to)
		if err != nil {
			if sources.Stopped(err) || ctx.Err() != nil {
				return 0, err
			}
			e.Logf("SOL coin prices to %s: %v", end.Format(time.DateOnly), err)
			return 0, nil
		}
		tx, err := e.DB.Begin(ctx)
		if err != nil {
			return 0, err
		}
		defer tx.Rollback(ctx)
		bt := &pgx.Batch{}
		for _, p := range ps {
			bt.Queue(`insert into cg_candles (pool_address, timeframe, currency, ts, open, high, low, close, volume, snapshot_hash)
				values ($1, 'hour', 'usd', $2, $3, $3, $3, $3, 0, $4) on conflict do nothing`, SOLCoin, p.At, p.Price, hash)
		}
		if err := tx.SendBatch(ctx, bt).Close(); err != nil {
			return 0, err
		}
		// a block that is not over yet is read again next time
		if !end.After(e.Cfg.Now()) {
			if _, err := tx.Exec(ctx, `insert into candle_windows (pool_address, timeframe, currency, before_ts, bars) values ($1, 'hour', 'usd', $2, $3)
				on conflict do nothing`, SOLCoin, end, len(ps)); err != nil {
				return 0, err
			}
		}
		if hash != "" {
			if _, err := tx.Exec(ctx, `insert into snapshots (hash, url, endpoint, fetched_at, source) values ($1, $2, $3, now(), $4) on conflict do nothing`,
				hash, "/coins/solana/market_chart/range", cg.EpCoinChart, e.source()); err != nil {
				return 0, err
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return 0, err
		}
	}
	var v float64
	err := e.DB.QueryRow(ctx, `select close from cg_candles where pool_address = $1 and timeframe = 'hour' and currency = 'usd'
		and ts between $2 and $3 and close > 0 order by abs(extract(epoch from ts - $4)) limit 1`,
		SOLCoin, t.Add(-90*time.Minute), t.Add(90*time.Minute), t).Scan(&v)
	if err != nil {
		return 0, nil
	}
	return v, nil
}

func (e *Engine) nearestSOL(ctx context.Context, m time.Time) (float64, bool) {
	var v float64
	err := e.DB.QueryRow(ctx, `select price from sol_usd where minute between $1 and $2
		order by abs(extract(epoch from minute - $3)) limit 1`, m.Add(-30*time.Minute), m.Add(30*time.Minute), m).Scan(&v)
	return v, err == nil && v > 0
}

func (e *Engine) ensureCandles(ctx context.Context, pool, currency, token string, before time.Time) error {
	return e.ensureFrame(ctx, pool, "minute", currency, token, before)
}

// ensureFrame fetches one block of a pool's candles of that length, once.
func (e *Engine) ensureFrame(ctx context.Context, pool, frame, currency, token string, before time.Time) error {
	_, err := e.fetchFrame(ctx, pool, frame, currency, token, before)
	return err
}

// fetchFrame is ensureFrame, reporting whether a call was made.
func (e *Engine) fetchFrame(ctx context.Context, pool, frame, currency, token string, before time.Time) (bool, error) {
	var n int
	err := e.DB.QueryRow(ctx, `select bars from candle_windows where pool_address = $1 and timeframe = $4 and currency = $2 and before_ts = $3`,
		pool, currency, before, frame).Scan(&n)
	if err == nil {
		return false, nil
	}
	o, err := e.CG.Candles(ctx, pool, frame, before, 1000, currency, token)
	if err != nil {
		return !sources.Stopped(err), err
	}
	return true, e.storeFrame(ctx, pool, frame, currency, before, o)
}

func (e *Engine) storeFrame(ctx context.Context, pool, frame, currency string, before time.Time, o cg.OHLCV) error {
	tx, err := e.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	b := &pgx.Batch{}
	for _, c := range o.Candles {
		b.Queue(`insert into cg_candles (pool_address, timeframe, currency, ts, open, high, low, close, volume, snapshot_hash)
			values ($1, $10, $2, $3, $4, $5, $6, $7, $8, $9) on conflict do nothing`, pool, currency, c.At, c.Open, c.High, c.Low, c.Close, c.Volume, o.Hash, frame)
	}
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into candle_windows (pool_address, timeframe, currency, before_ts, bars) values ($1, $5, $2, $3, $4)
		on conflict do nothing`, pool, currency, before, len(o.Candles), frame); err != nil {
		return err
	}
	if o.Hash != "" {
		if _, err := tx.Exec(ctx, `insert into snapshots (hash, url, endpoint, fetched_at, source) values ($1, $2, $3, now(), $4) on conflict do nothing`,
			o.Hash, "/onchain/networks/solana/pools/"+pool+"/ohlcv/"+frame, cg.EpOHLCV, e.source()); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// Candle gives the candle that holds the moment t.
// It is in the swap's quote (native) or in dollars.
// It uses the minute candle, else the hour candle, else the day candle.
// Minute candles go back about 180 days. Older trades get a less exact price.
// It returns nil when the pool had no trade that day.
func (e *Engine) Candle(ctx context.Context, pool, mint string, t time.Time, native bool) (*benchmark.Candle, error) {
	frames := []string{"minute", "hour", "day"}
	if e.Cfg.Now().Sub(t) > MinuteReach {
		frames = frames[1:]
	}
	return e.candleIn(ctx, pool, mint, t, native, frames)
}

// candleIn is Candle over the given lengths, in order.
func (e *Engine) candleIn(ctx context.Context, pool, mint string, t time.Time, native bool, frames []string) (*benchmark.Candle, error) {
	var firstErr error
	for _, f := range frames {
		c, err := e.frameCandle(ctx, pool, mint, t, native, f)
		if err != nil {
			// a ceiling or a missing plan stops the read; any other failure
			// of one length leaves the next to try
			if sources.Stopped(err) || errors.Is(err, cg.ErrNoAnalyst) {
				return nil, err
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if c != nil {
			return c, nil
		}
	}
	return nil, firstErr
}

func (e *Engine) frameCandle(ctx context.Context, pool, mint string, t time.Time, native bool, frame string) (*benchmark.Candle, error) {
	cur := "usd"
	if native {
		cur = "token"
	}
	m := t.UTC().Truncate(frameUnit(frame))
	if err := e.ensureFrame(ctx, pool, frame, cur, mint, frameBlockEnd(m, frame)); err != nil {
		return nil, err
	}
	var c benchmark.Candle
	err := e.DB.QueryRow(ctx, `select ts, open, high, low, close from cg_candles where pool_address = $1 and timeframe = $4
		and currency = $2 and ts = $3`, pool, cur, m, frame).Scan(&c.At, &c.Open, &c.High, &c.Low, &c.Close)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c.InUSD = !native
	c.Frame = frame
	return &c, nil
}

func (e *Engine) leaveOut(ctx context.Context, walletID int64, p pendingSwap, reason string, sizeUSD, solUSD float64, words string) error {
	tx, err := e.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `update swaps set status = 'left_out', left_out_reason = $2, size_usd = $3 where id = $1`, p.ID, reason, nullF(sizeUSD)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into benchmarks (swap_id, engine_version, grade, grade_reason, sol_usd) values ($1, $2, 'none', $3, $4)
		on conflict (swap_id) do update set grade = 'none', grade_reason = excluded.grade_reason, computed_at = now()`,
		p.ID, benchmark.EngineVersion, words, nullF(solUSD)); err != nil {
		return err
	}
	if err := appendLog(ctx, tx, walletID, p, sizeUSD); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func appendLog(ctx context.Context, tx pgx.Tx, walletID int64, p pendingSwap, usd float64) error {
	var u *float64
	if usd > 0 {
		u = &usd
	}
	_, err := tx.Exec(ctx, `insert into position_log (wallet_id, mint, signature, side, qty_raw, decimals, usd, at)
		values ($1, $2, $3, $4, $5::numeric, $6, $7, $8) on conflict do nothing`, walletID, p.Mint, p.Sig, p.Side, p.TokenRaw, p.TokenDec, u, p.At)
	return err
}

func (e *Engine) saveBenchmark(ctx context.Context, walletID int64, p pendingSwap, pool, source string, multi bool, sizeUSD, solUSD float64,
	r benchmark.Result, ts []storedTrade, others []otherPool) error {
	tx, err := e.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	status := "priced"
	var reason *string
	if r.Grade == benchmark.GradeNone {
		status = "left_out"
		s := r.LeftOut
		reason = &s
	}
	if _, err := tx.Exec(ctx, `update swaps set status = $2, left_out_reason = $3, size_usd = $4, pool_address = $5, pool_source = $6, multi_pool = $7
		where id = $1`, p.ID, status, reason, nullF(sizeUSD), pool, source, multi); err != nil {
		return err
	}
	hashes := map[string]bool{}
	for _, t := range ts {
		if t.Snapshot != "" {
			hashes[t.Snapshot] = true
		}
	}
	hs := []string{}
	for h := range hashes {
		hs = append(hs, h)
	}
	sort.Strings(hs)
	var arrID *string
	if r.Arrival != nil {
		a := r.Arrival.ID
		arrID = &a
	}
	nz := func(f float64) *float64 {
		if r.Grade == benchmark.GradeNone || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil
		}
		return &f
	}
	var med, mad *float64
	if len(r.Comparables) > 0 {
		med, mad = &r.MedianBps, &r.MADBps
	}
	var gap *float64
	if r.Arrival != nil {
		gap = &r.GapS
	}
	if _, err := tx.Exec(ctx, `insert into benchmarks (swap_id, engine_version, method, grade, grade_reason, in_usd, arrival_trade_id, arrival_price,
		arrival_gap_s, shortfall_bps, shortfall_bps_lo, shortfall_bps_hi, comparable_n, comparable_median_bps, comparable_mad_bps,
		impact_bps, timing_bps, fees_bps, total_bps, total_bps_lo, total_bps_hi, joined, impact_usd, timing_usd, explicit_usd, total_usd,
		notional_usd, sol_usd, same_slot_flag, snapshot_hashes, price_exact, computed_at)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,$31, now())
		on conflict (swap_id) do update set engine_version = excluded.engine_version, method = excluded.method, grade = excluded.grade,
		grade_reason = excluded.grade_reason, in_usd = excluded.in_usd, arrival_trade_id = excluded.arrival_trade_id,
		arrival_price = excluded.arrival_price, arrival_gap_s = excluded.arrival_gap_s, shortfall_bps = excluded.shortfall_bps,
		shortfall_bps_lo = excluded.shortfall_bps_lo, shortfall_bps_hi = excluded.shortfall_bps_hi, comparable_n = excluded.comparable_n,
		comparable_median_bps = excluded.comparable_median_bps, comparable_mad_bps = excluded.comparable_mad_bps,
		impact_bps = excluded.impact_bps, timing_bps = excluded.timing_bps, fees_bps = excluded.fees_bps, total_bps = excluded.total_bps,
		total_bps_lo = excluded.total_bps_lo, total_bps_hi = excluded.total_bps_hi, joined = excluded.joined,
		impact_usd = excluded.impact_usd, timing_usd = excluded.timing_usd, explicit_usd = excluded.explicit_usd, total_usd = excluded.total_usd,
		notional_usd = excluded.notional_usd, sol_usd = excluded.sol_usd, same_slot_flag = excluded.same_slot_flag,
		snapshot_hashes = excluded.snapshot_hashes, price_exact = excluded.price_exact, computed_at = now()`,
		p.ID, benchmark.EngineVersion, nullStr(r.Method), string(r.Grade), r.GradeReason, r.InUSD, arrID, nz(r.ArrivalPx), gap,
		nz(r.ShortfallBps), nz(r.ShortfallLo), nz(r.ShortfallHi), len(r.Comparables), med, mad,
		nz(r.ImpactBps), nz(r.TimingBps), nz(r.FeesBps), nz(r.TotalBps), nz(r.TotalLo), nz(r.TotalHi), r.Joined,
		nz(r.ImpactUSD), nz(r.TimingUSD), nz(r.FeesUSD), nz(r.TotalUSD), nz(r.NotionalUSD), nullF(solUSD), len(r.Ties) > 0, hs, nullStr(r.Exact)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `delete from benchmark_trades where swap_id = $1`, p.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `delete from other_pools where swap_id = $1`, p.ID); err != nil {
		return err
	}
	if r.Arrival != nil {
		if _, err := tx.Exec(ctx, `insert into benchmark_trades (swap_id, trade_id, role) values ($1, $2, 'arrival')`, p.ID, r.Arrival.ID); err != nil {
			return err
		}
	}
	for _, c := range r.Comparables {
		if _, err := tx.Exec(ctx, `insert into benchmark_trades (swap_id, trade_id, role, shortfall_bps) values ($1, $2, 'comparable', $3)
			on conflict do nothing`, p.ID, c.Trade.ID, c.CostBps); err != nil {
			return err
		}
	}
	for _, t := range r.Ties {
		if _, err := tx.Exec(ctx, `insert into benchmark_trades (swap_id, trade_id, role) values ($1, $2, 'tie') on conflict do nothing`, p.ID, t.ID); err != nil {
			return err
		}
	}
	for _, o := range others {
		if _, err := tx.Exec(ctx, `insert into other_pools (swap_id, pool_address, cost_bps, trades_in_minute) values ($1, $2, $3, $4)`,
			p.ID, o.Address, o.CostBps, o.N); err != nil {
			return err
		}
	}
	if err := appendLog(ctx, tx, walletID, p, sizeUSD); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// sizeLeftOut gives token-to-token swaps their cost-basis row (no size in
// dollars: they are not audited).
func (e *Engine) sizeLeftOut(ctx context.Context, id int64) error {
	_, err := e.DB.Exec(ctx, `insert into position_log (wallet_id, mint, signature, side, qty_raw, decimals, usd, at)
		select wallet_id, mint, signature, side, token_raw, token_decimals, null, block_time from swaps
		where wallet_id = $1 and status = 'left_out' and left_out_reason in ('token_to_token', 'call_budget') on conflict do nothing`, id)
	return err
}

// overBudget reports whether this read of the wallet has spent its cap of
// CoinGecko calls (the shared key's fair use; 0 means no cap).
func (e *Engine) overBudget(ctx context.Context, id int64) (bool, error) {
	var over bool
	err := e.DB.QueryRow(ctx, `select max_cg_calls > 0 and cg_calls_this_read >= max_cg_calls from wallets where id = $1`, id).Scan(&over)
	return over, err
}

// CallBudgetWords is the plain reason shown for swaps left out at the cap.
const CallBudgetWords = "still to check"

// leaveOutRest leaves out every swap still waiting, once the cap is spent.
func (e *Engine) leaveOutRest(ctx context.Context, id int64) error {
	tx, err := e.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `insert into benchmarks (swap_id, engine_version, grade, grade_reason)
		select id, $2, 'none', $3 from swaps where wallet_id = $1 and status = 'pending'
		on conflict (swap_id) do update set grade = 'none', grade_reason = excluded.grade_reason, computed_at = now()`,
		id, benchmark.EngineVersion, CallBudgetWords); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update swaps set status = 'left_out', left_out_reason = 'call_budget' where wallet_id = $1 and status = 'pending'`, id); err != nil {
		return err
	}
	e.Logf("wallet %d: CoinGecko call cap reached, the rest left out", id)
	return tx.Commit(ctx)
}
