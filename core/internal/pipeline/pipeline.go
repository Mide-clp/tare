// Package pipeline runs the work behind a wallet: read its transactions
// from Solana (F2 Swap reader), match each swap to its pool (F3 Pool
// match), fetch the pool's CoinGecko trades (F1 CoinGecko data layer), price
// each swap (F4 Fair price, F5 Cost split), and keep the cost-basis log (H14
// Cost basis).
package pipeline

import (
	"context"
	"github.com/mide-clp/tare/internal/callctx"
	"log"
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
	// Window is how far back a new wallet is read.
	Window time.Duration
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

// New makes an engine.
func New(db *pgxpool.Pool, c *cg.Client, r *chain.Reader, h store.Hasher, cfg Config) *Engine {
	if cfg.Window == 0 {
		cfg.Window = 30 * 24 * time.Hour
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
			case "pricing":
				ready, err := e.PriceWallet(ctx, x.id)
				if err != nil {
					e.fail(ctx, x.id, "Pricing stopped: CoinGecko did not answer. Swaps read so far are kept.", err)
					return
				}
				if ready {
					if err := e.Rebuild(callctx.WithWallet(ctx, x.id), x.id); err != nil {
						e.Logf("rebuild positions: %v", err)
					}
					if err := e.CrossCheck(ctx, x.id); err != nil {
						e.Logf("cross-check: %v", err)
					}
					if err := e.PnLCheck(ctx, x.id); err != nil {
						e.Logf("P&L check: %v", err)
					}
				}
			}
			did = true
		}()
	}
	return did, nil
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
