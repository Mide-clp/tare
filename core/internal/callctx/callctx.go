// Package callctx tags a context with the report a call is made for, so
// CoinGecko and node calls are counted per report (and so per user).
package callctx

import "context"

type key struct{}

// WithWallet tags ctx with a report's id.
func WithWallet(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, key{}, id)
}

// Wallet is the tagged report's id, 0 when untagged.
func Wallet(ctx context.Context) int64 {
	id, _ := ctx.Value(key{}).(int64)
	return id
}

type bgKey struct{}

// WithBackground marks ctx as Tare's own background work, not a read for a person.
// Examples: usage checks, cross-checks against CoinGecko's lists, start-up jobs.
// Background work stops at the smaller background share of a daily ceiling.
// Thus visitors always have room to add a wallet.
func WithBackground(ctx context.Context) context.Context {
	return context.WithValue(ctx, bgKey{}, true)
}

// Background reports whether ctx is background work.
func Background(ctx context.Context) bool {
	b, _ := ctx.Value(bgKey{}).(bool)
	return b
}
