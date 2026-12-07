package pipeline

import (
	"context"
	"time"
)

// Steps of a read whose time is kept in read_steps.
const (
	StepSignatures = "signatures"  // listing the wallet's signatures, a page a call
	StepFetch      = "fetch"       // fetching the transactions from the node
	StepParse      = "parse"       // working out the trades and transfers of each
	StepWrite      = "write"       // storing them
	StepPriceCalls = "price calls" // CoinGecko calls made while pricing
	StepPricing    = "pricing"     // pricing the trades, calls included
)

// timeStep adds one timed piece of work to a wallet's read_steps. It never
// fails a read: a timing that cannot be stored is dropped.
func (e *Engine) timeStep(ctx context.Context, id int64, step string, calls, items int, took time.Duration) {
	if id == 0 || e.DB == nil {
		return
	}
	_, _ = e.DB.Exec(context.WithoutCancel(ctx), `insert into read_steps (wallet_id, step, calls, items, ms) values ($1, $2, $3, $4, $5)
		on conflict (wallet_id, step) do update set calls = read_steps.calls + excluded.calls, items = read_steps.items + excluded.items,
		ms = read_steps.ms + excluded.ms, last_at = now()`, id, step, calls, items, took.Milliseconds())
}

// TimePriceCall adds one CoinGecko call made for a wallet to its read_steps.
func (e *Engine) TimePriceCall(id int64, took time.Duration) {
	e.timeStep(context.Background(), id, StepPriceCalls, 1, 0, took)
}
