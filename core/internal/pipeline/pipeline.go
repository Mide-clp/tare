// Package pipeline runs the work behind a wallet: read its transactions
// from Solana (F2 Swap reader), match each swap to its pool (F3 Pool
// match), fetch the pool's CoinGecko trades (F1 CoinGecko data layer), price
// each swap (F4 Fair price, F5 Cost split), and keep the cost-basis log (H14
// Cost basis).
package pipeline

import (
	"context"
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
	// EarlyBuys has replay match the review-only buys to pools and price
	// their simple rule; live reads always do (a recording made before
	// that step does not hold those replies).
	EarlyBuys bool
	// MaxTxs caps the transactions read for one wallet (0: no cap).
	MaxTxs int
	// Now is the clock; the replay set fixes it at the recording time.
	Now func() time.Time
	// InFlight bounds concurrent transaction reads.
	InFlight int
	// ReadBatch and PriceBatch bound one step's work on one wallet, so the
	// pipeline goes round the wallets and none waits on a long one.
	ReadBatch, PriceBatch int
	// Source is the kind of wallet this engine works: "live" (users'
	// reports) or "replay" (the demo, answered from a replay set).
	Source string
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

	plans planCache
}

// ReviewReach is how far back a wallet's own transactions are read for the
// review (coordinator, 5 Dec): pairing a buy with its sale needs no pool
// comparison, so it works for any age.
const ReviewReach = 180 * 24 * time.Hour

// New makes an engine.
func New(db *pgxpool.Pool, c *cg.Client, r *chain.Reader, h store.Hasher, cfg Config) *Engine {
	if cfg.Window == 0 {
		cfg.Window = 30 * 24 * time.Hour
	}
	switch {
	case cfg.Source == "replay":
		// A recording holds only the pages it was made with: replay reads as
		// far back as the recording did (its manifest's review_from, passed
		// in as ReviewWindow), else the report's window and no further.
		if cfg.ReviewWindow < cfg.Window {
			cfg.ReviewWindow = cfg.Window
		}
	case cfg.ReviewWindow < cfg.Window:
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
	if cfg.Source == "" {
		cfg.Source = "live"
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
	rows, err := e.DB.Query(ctx, `select id, status from wallets where status in ('queued','reading','pricing') and source = $1 order by updated_at, id`, e.Cfg.Source)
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
					e.fail(ctx, x.id, "The Solana node did not answer. Reading stopped; try again.", err)
					return
				}
				// price the trades found so far between reads, so the report
				// opens at the first priced trade; a failure here is tried
				// again once reading is done
				// (not in replay: a recording was priced after its whole read,
				// and the order decides which candles it holds)
				if e.CG.Replaying() {
					break
				}
				// a read that left nothing to price ends here: finish it the
				// same way as the pricing branch
				if ready, err := e.priceWallet(ctx, x.id, readingBatch); err != nil && ctx.Err() == nil {
					e.Logf("wallet %d: pricing while reading: %v", x.id, err)
				} else if ready {
					e.finish(ctx, x.id)
				}
			case "pricing":
				ready, err := e.PriceWallet(ctx, x.id)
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
	if err := e.CrossCheck(ctx, id); err != nil {
		e.Logf("cross-check: %v", err)
	}
	if err := e.PnLCheck(ctx, id); err != nil {
		e.Logf("P&L check: %v", err)
	}
	if e.earlyBuys() {
		if err := e.EarlyPools(ctx, id); err != nil {
			e.Logf("pools of the early buys: %v", err)
		}
	}
	if err := e.RulePrices(ctx, id); err != nil {
		e.Logf("simple rule prices: %v", err)
	}
}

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
		e.fail(ctx, id, fmt.Sprintf("Tare read this wallet's %s and checked %s, then CoinGecko stopped giving prices. The report shows the ones it checked. Try again for the rest.",
			countWords(found, "trade"), countWords(priced, "")), err)
		return
	}
	words := fmt.Sprintf("Tare read this wallet's %s but could not get prices for them just now.", countWords(found, "trade"))
	if by != nil && *by != "" {
		// give back the report check this read took
		_, _ = e.DB.Exec(ctx, `update allowances set n = greatest(n - 1, 0) where owner = $1 and
			((kind = 'report_hour' and window_start = date_trunc('hour', $2::timestamptz)) or (kind = 'report_day' and window_start = $3))`,
			*by, at, at.UTC().Truncate(24*time.Hour))
		words += " Nothing was counted against your daily limit."
	}
	e.fail(ctx, id, words, err)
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

// RunUntilIdle steps until nothing is left to do (replay start, tests).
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
