// Package sources counts every call to CoinGecko and the Solana node per UTC
// day and endpoint (H16 Words and data sources), and keeps the last /key
// reading.
package sources

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/chain"
)

// Names of the two sources in source_calls.
const (
	CoinGecko = "coingecko"
	Solana    = "rpc"
)

// Counter writes source_calls rows. A write error is dropped: counting must
// never stop a read.
type Counter struct {
	DB *pgxpool.Pool
}

// Hook wires the counter into both clients.
func (c Counter) Hook(g *cg.Client, r *chain.Reader) {
	if g != nil {
		g.OnCall = func(call cg.Call) {
			c.Add(CoinGecko, call.Endpoint, call.At, call.Err)
			c.ForWallet(call.Wallet, CoinGecko, call.At)
		}
	}
	if r != nil {
		r.OnCall = func(call chain.Call) {
			c.Add(Solana, call.Method, call.At, call.Err)
			c.ForWallet(call.Wallet, Solana, call.At)
		}
	}
}

// Add counts one call.
func (c Counter) Add(source, endpoint string, at time.Time, err error) {
	if c.DB == nil {
		return
	}
	if at.IsZero() {
		at = time.Now()
	}
	at = at.UTC()
	nerr := 0
	var msg *string
	if err != nil {
		nerr = 1
		m := Words(source, err)
		msg = &m
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = c.DB.Exec(ctx, `insert into source_calls (day, source, endpoint, calls, errors, last_at, last_error)
		values ($1, $2, $3, 1, $4, $5, $6)
		on conflict (day, source, endpoint) do update set calls = source_calls.calls + 1, errors = source_calls.errors + excluded.errors,
		last_at = excluded.last_at, last_error = coalesce(excluded.last_error, source_calls.last_error)`,
		at.Format("2006-01-02"), source, endpoint, nerr, at, msg)
}

// Words is a plain sentence for a failed call; it never carries a URL or key.
func Words(source string, err error) string {
	switch {
	case err == cg.ErrNoAnalyst:
		return "CoinGecko refused the key: it needs the Analyst plan."
	case err == cg.ErrNotFound:
		return "CoinGecko has no data for this."
	case source == CoinGecko:
		return "CoinGecko did not answer."
	default:
		return "The Solana node did not answer."
	}
}

// SaveUsage stores one /key reading.
func SaveUsage(ctx context.Context, db *pgxpool.Pool, u *cg.Usage, at time.Time) error {
	if u == nil {
		return nil
	}
	_, err := db.Exec(ctx, `insert into cg_usage (read_at, plan, monthly_limit, used, remaining) values ($1, $2, $3, $4, $5)
		on conflict (read_at) do nothing`, at.UTC(), u.Plan, u.MonthlyLimit, u.Used, u.Remaining)
	return err
}

// ForWallet counts one call against the report it was made for.
func (c Counter) ForWallet(id int64, source string, at time.Time) {
	if c.DB == nil || id == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = c.DB.Exec(ctx, `insert into wallet_calls (wallet_id, day, source, calls) values ($1, $2, $3, 1)
		on conflict (wallet_id, day, source) do update set calls = wallet_calls.calls + 1`, id, at.UTC().Format("2006-01-02"), source)
	if source == "coingecko" {
		_, _ = c.DB.Exec(ctx, `update wallets set cg_calls_this_read = cg_calls_this_read + 1 where id = $1`, id)
	}
}
