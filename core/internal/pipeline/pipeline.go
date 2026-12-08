// Package pipeline does the work for a wallet.
// It reads the wallet's transactions from Solana and matches each swap to its pool.
// It reads the pool's CoinGecko trades and prices each swap (fair price and cost split).
// It keeps the cost-basis log.
package pipeline

import (
	"context"
	"errors"
	"fmt"
	"github.com/mide-clp/tare/internal/callctx"
	"log"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/ledger"
	"github.com/mide-clp/tare/internal/sources"
	"github.com/mide-clp/tare/internal/store"
	"github.com/mide-clp/tare/internal/swaps"
)

// Config of the pipeline.
type Config struct {
	// SOLUSDPool is the SOL/USDC pool whose candles give SOL's dollar price.
	SOLUSDPool string
	// Window is how far back a new wallet's report reaches (its costs).
	Window time.Duration
	// ReviewWindow is how far back its transactions are read so buys can be
	// paired with their sales (the review; never priced). Within MaxTxs.
	ReviewWindow time.Duration
	// MaxTxs caps the transactions read for one wallet (0: no cap).
	MaxTxs int
	// Now is the clock (tests fix it).
	Now func() time.Time
	// InFlight bounds concurrent transaction reads.
	InFlight int
	// ReadBatch and PriceBatch bound one step's work on one wallet, so the
	// pipeline goes round the wallets and none waits on a long one.
	ReadBatch, PriceBatch int
}

// Engine holds the clients and the database.
type Engine struct {
	DB     *pgxpool.Pool
	CG     *cg.Client
	Chain  *chain.Reader
	Hash   store.Hasher
	Labels ledger.Labels
	Cfg    Config
	Logf   func(string, ...any)

	mu   sync.Mutex
	busy map[int64]bool
	// exitBusy holds the wallets whose exit paths are being read
	exitBusy sync.Map

	plans planCache
}

// ReviewReach is how far back a wallet's own transactions are read for the
// review: pairing a buy with its sale needs no pool
// comparison, so it works for any age.
const ReviewReach = 180 * 24 * time.Hour

// New makes an engine.
func New(db *pgxpool.Pool, c *cg.Client, r *chain.Reader, h store.Hasher, cfg Config) *Engine {
	if cfg.Window == 0 {
		cfg.Window = 30 * 24 * time.Hour
	}
	if cfg.ReviewWindow < cfg.Window {
		cfg.ReviewWindow = ReviewReach
		if cfg.ReviewWindow < cfg.Window {
			cfg.ReviewWindow = cfg.Window
		}
	}
	if cfg.Now == nil {
		cfg.Now = func() time.Time { return time.Now().UTC() }
	}
	if cfg.InFlight <= 0 {
		cfg.InFlight = 8
	}
	if cfg.ReadBatch <= 0 {
		cfg.ReadBatch = 100
	}
	if cfg.PriceBatch <= 0 {
		cfg.PriceBatch = 25
	}
	return &Engine{DB: db, CG: c, Chain: r, Hash: h, Labels: swaps.DefaultLabels(), Cfg: cfg, Logf: log.Printf, busy: map[int64]bool{}}
}

// claim marks a wallet busy; false when it already is.
func (e *Engine) claim(id int64) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.busy[id] {
		return false
	}
	e.busy[id] = true
	return true
}

func (e *Engine) release(id int64) {
	e.mu.Lock()
	delete(e.busy, id)
	e.mu.Unlock()
}

// Step does one round: one bounded step for each wallet with work, oldest
// request first, so every wallet moves forward each round. It returns
// whether anything was done.
func (e *Engine) Step(ctx context.Context) (bool, error) {
	did := false
	// A report that stopped at a day's limit continues at its resume time.
	// Its count of price calls starts again. A long history can take several days.
	// One that stopped while reading has transactions waiting, and reads them first.
	if _, err := e.DB.Exec(ctx, `update wallets set status = case when list_before is not null
			or exists (select 1 from sig_queue q where q.wallet_id = wallets.id) then 'reading' else 'pricing' end,
			resume_at = null, cg_calls_this_read = 0, updated_at = now()
		where resume_at <= $1 and status = 'ready'`, e.Cfg.Now()); err != nil {
		return false, err
	}
	rows, err := e.DB.Query(ctx, `select id, status from wallets where status in ('queued','reading','pricing') order by updated_at, id`)
	if err != nil {
		return false, err
	}
	type w struct {
		id     int64
		status string
	}
	var ws []w
	for rows.Next() {
		var x w
		if err := rows.Scan(&x.id, &x.status); err != nil {
			rows.Close()
			return false, err
		}
		ws = append(ws, x)
	}
	rows.Close()
	for _, x := range ws {
		if ctx.Err() != nil {
			return did, ctx.Err()
		}
		if !e.claim(x.id) {
			continue
		}
		func() {
			defer e.release(x.id)
			switch x.status {
			case "queued", "reading":
				if err := e.Read(ctx, x.id); err != nil {
					if ctx.Err() != nil {
						// Tare is stopping: the read goes on from its queue at the next start
						return
					}
					if sources.Stopped(err) {
						e.pause(ctx, x.id, err)
						did = true
						return
					}
					if e.hasReport(ctx, x.id) {
						// a report with trades checked is never a failure: it stays open and the read is tried again soon
						e.Logf("wallet %d: reading: %v", x.id, err)
						if _, err := e.DB.Exec(ctx, `update wallets set paused_why = 'retry', paused_calls = null where id = $1`, x.id); err != nil {
							e.Logf("wallet %d: pause: %v", x.id, err)
						}
						e.pauseUntil(ctx, x.id, e.Cfg.Now().Add(RetryAfter))
						did = true
						return
					}
					words := "Tare could not finish reading this wallet. Try again later."
					if e.giveBack(ctx, x.id) {
						words += " Nothing was counted against your daily limit."
					}
					e.fail(ctx, x.id, words, err)
					return
				}
				// price the trades found so far between reads, so the report
				// opens at the first priced trade; a failure here is tried
				// again once reading is done. A read that left nothing to
				// price ends here, the same way as the pricing branch.
				if ready, err := e.priceWallet(ctx, x.id, readingBatch); err != nil && ctx.Err() == nil {
					e.Logf("wallet %d: pricing while reading: %v", x.id, err)
				} else if ready {
					e.finish(ctx, x.id)
				}
			case "pricing":
				// Exit paths come before minute prices for trades.
				// They use stored prices, then one hourly call for each pool block.
				// They stay within the report's call cap.
				if left := e.capLeft(ctx, x.id); left < 0 {
					// the cap is spent: the trade prices leave the rest out
				} else if _, err := e.exitPaths(ctx, x.id, left); err != nil {
					if sources.Stopped(err) {
						e.pause(ctx, x.id, err)
						did = true
						return
					}
					e.Logf("wallet %d: exit paths: %v", x.id, err)
				}
				ready, err := e.PriceWallet(ctx, x.id)
				if sources.Stopped(err) {
					e.pause(ctx, x.id, err)
					did = true
					return
				}
				if err != nil {
					e.failPricing(ctx, x.id, err)
					return
				}
				if ready {
					e.finish(ctx, x.id)
				}
			}
			did = true
		}()
	}
	return did, nil
}

// finish runs the steps after a wallet's last trade is priced: positions,
// and the checks against CoinGecko's own lists.
func (e *Engine) finish(ctx context.Context, id int64) {
	if err := e.Rebuild(callctx.WithWallet(ctx, id), id); err != nil {
		e.Logf("rebuild positions: %v", err)
	}
	// the checks against CoinGecko's own lists are background work: they stop first at a ceiling
	bg := callctx.WithBackground(ctx)
	if err := e.CrossCheck(bg, id); err != nil {
		e.Logf("cross-check: %v", err)
	}
	if err := e.PnLCheck(bg, id); err != nil {
		e.Logf("P&L check: %v", err)
	}
	if e.earlyBuys() {
		if err := e.EarlyPools(ctx, id); err != nil {
			e.Logf("pools of the early buys: %v", err)
		}
	}
	// the price after each buy: the 2-hour exit of the exit paths took the
	// place of the simple rule's own prices
	if left := e.capLeft(ctx, id); left >= 0 {
		if _, err := e.exitPaths(ctx, id, left); err != nil {
			e.Logf("exit paths: %v", err)
			if sources.Stopped(err) {
				e.pause(ctx, id, err)
			}
		}
	}
	// a token sold beyond what arrived was bought before the stored history: read its older buys
	if _, err := e.OlderBuys(ctx, id); err != nil {
		e.Logf("older buys: %v", err)
	}
}

// hasReport reports whether a wallet has a trade checked, so a page has a report to show.
func (e *Engine) hasReport(ctx context.Context, id int64) bool {
	var has bool
	if err := e.DB.QueryRow(ctx, `select exists (select 1 from swaps where wallet_id = $1 and status = 'priced')`, id).Scan(&has); err != nil {
		e.Logf("wallet %d: %v", id, err)
	}
	return has
}

// capLeft is the calls left under a report's own call cap: 0 with no cap,
// -1 once it is spent.
func (e *Engine) capLeft(ctx context.Context, id int64) int {
	left := 0
	if err := e.DB.QueryRow(ctx, `select case when max_cg_calls > 0 then case when max_cg_calls > cg_calls_this_read
		then max_cg_calls - cg_calls_this_read else -1 end else 0 end from wallets where id = $1`, id).Scan(&left); err != nil {
		e.Logf("wallet %d: call cap: %v", id, err)
	}
	return left
}

// pause stops a report at a day's limit.
// err is the day's limit for all calls, or this wallet's share.
// The trades checked so far open as a report. The other trades wait.
// Step continues the report after 00:00 UTC.
// The app keeps the limit and the wallet's calls that day, for the text on the page.
func (e *Engine) pause(ctx context.Context, id int64, err error) {
	now := e.Cfg.Now()
	why := "day"
	if errors.Is(err, sources.ErrWalletDay) {
		why = "wallet"
	}
	if _, err := e.DB.Exec(ctx, `update wallets set paused_why = $2, paused_calls = (select coalesce(sum(calls), 0) from wallet_calls
		where wallet_id = $1 and day = $3::date and source = $4) where id = $1`, id, why, now.UTC().Format("2006-01-02"), sources.CoinGecko); err != nil {
		e.Logf("wallet %d: pause: %v", id, err)
	}
	e.pauseUntil(ctx, id, now.Add(sources.UntilReset(now)).Add(time.Minute))
}

// pauseUntil leaves a report open with what it has and takes it up again at at.
func (e *Engine) pauseUntil(ctx context.Context, id int64, at time.Time) {
	if err := e.Rebuild(callctx.WithWallet(ctx, id), id); err != nil {
		e.Logf("rebuild positions: %v", err)
	}
	if _, err := e.DB.Exec(ctx, `update wallets set status = 'ready', status_note = null, resume_at = $2,
		swaps_found = (select count(*) from swaps where wallet_id = $1 and `+NotEarly+`), updated_at = now() where id = $1`, id, at); err != nil {
		e.Logf("wallet %d: pause: %v", id, err)
		return
	}
	e.Logf("wallet %d: stopped with what it has; it goes on at %s", id, at.Format(time.RFC3339))
}

// RetryAfter is how long a report with some trades checked waits before the
// rest are tried again, when prices did not come.
const RetryAfter = 15 * time.Minute

// failPricing stops a wallet whose prices did not come. With nothing
// priced the report check is given back to whoever asked for it, so the
// words can say nothing was counted; with some priced, the report opens on
// those.
func (e *Engine) failPricing(ctx context.Context, id int64, err error) {
	var found, priced int
	var by *string
	var at time.Time
	if qerr := e.DB.QueryRow(ctx, `select (select count(*) from swaps where wallet_id = $1 and `+NotEarly+`),
		(select count(*) from swaps where wallet_id = $1 and status = 'priced'), requested_by, created_at from wallets where id = $1`, id).
		Scan(&found, &priced, &by, &at); qerr != nil {
		e.fail(ctx, id, "Tare could not get prices for this wallet's trades just now. Try again.", err)
		return
	}
	if priced > 0 {
		// a report with trades checked is never a failure: it stays open and the rest are tried again soon
		e.Logf("wallet %d: %v", id, err)
		if _, err := e.DB.Exec(ctx, `update wallets set paused_why = 'retry', paused_calls = null where id = $1`, id); err != nil {
			e.Logf("wallet %d: pause: %v", id, err)
		}
		e.pauseUntil(ctx, id, e.Cfg.Now().Add(RetryAfter))
		return
	}
	words := fmt.Sprintf("Tare read this wallet's %s but could not get prices for them just now.", countWords(found, "trade"))
	if by != nil && *by != "" && e.giveBack(ctx, id) {
		words += " Nothing was counted against your daily limit."
	}
	e.fail(ctx, id, words, err)
}

// giveBack returns a report check to the person who asked for it.
// It applies when the read failed on Tare's side: no full read, or no prices.
// A failed attempt never uses a visitor's or user's limit.
// It returns true when it gave a check back. Only a wallet's first read takes a check.
func (e *Engine) giveBack(ctx context.Context, id int64) bool {
	var by, ip *string
	var at time.Time
	if err := e.DB.QueryRow(ctx, `select requested_by, requested_ip, created_at from wallets where id = $1 and status <> 'ready'
		and not exists (select 1 from swaps where wallet_id = $1 and status = 'priced')`, id).Scan(&by, &ip, &at); err != nil || by == nil || *by == "" {
		return false
	}
	day := at.UTC().Truncate(24 * time.Hour)
	ct, err := e.DB.Exec(ctx, `update allowances set n = greatest(n - 1, 0) where owner = $1 and n > 0 and
		((kind = 'report_hour' and window_start = date_trunc('hour', $2::timestamptz)) or (kind = 'report_day' and window_start = $3))`,
		*by, at, day)
	if err == nil && ct.RowsAffected() > 0 {
		if ip != nil && *ip != "" {
			_, _ = e.DB.Exec(ctx, `update allowances set n = n - 1 where owner = $1 and kind = 'report_day' and window_start = $2 and n > 0`, "ip:"+*ip, day)
		}
		_, _ = e.DB.Exec(ctx, `update wallets set requested_by = null, requested_ip = null where id = $1`, id)
		return true
	}
	return false
}

// countWords is "773 trades", or "1 trade"; with no noun, the number alone.
func countWords(n int, noun string) string {
	s := strconv.Itoa(n)
	if n >= 1000 {
		s = fmt.Sprintf("%d,%03d", n/1000, n%1000)
	}
	if noun == "" {
		return s
	}
	if n == 1 {
		return s + " " + noun
	}
	return s + " " + noun + "s"
}

func (e *Engine) fail(ctx context.Context, id int64, words string, err error) {
	e.Logf("wallet %d: %v", id, err)
	_, _ = e.DB.Exec(ctx, `update wallets set status = 'error', status_note = $2, updated_at = now() where id = $1`, id, words)
}

// RunUntilIdle steps until nothing is left to do (tests).
func (e *Engine) RunUntilIdle(ctx context.Context) error {
	for i := 0; i < 100000; i++ {
		did, err := e.Step(ctx)
		if err != nil {
			return err
		}
		if !did {
			return nil
		}
	}
	return nil
}
