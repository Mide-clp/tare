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
