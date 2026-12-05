package limits

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Version is one saved set of a wallet's limits.
type Version struct {
	Version    int        `json:"version"`
	CreatedAt  time.Time  `json:"created_at"`
	ReplacedAt *time.Time `json:"replaced_at"` // nil while in force
	Set
}

// ErrSet is returned by Save when the set breaks the rules; Problems says
// how.
var ErrSet = errors.New("limits: the set breaks the rules")

// Save puts a set in force for the wallet: the version in force (if any) is
// marked replaced, and kept, and the new one is the next version.
func Save(ctx context.Context, db *pgxpool.Pool, walletID int64, s Set) (Version, error) {
	if len(Problems(s)) > 0 {
		return Version{}, ErrSet
	}
	v := Version{Set: s}
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		// one writer at a time per wallet
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended($1, 0))`, fmt.Sprintf("wallet_limits:%d", walletID)); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `select coalesce(max(version), 0) + 1 from wallet_limits where wallet_id = $1`, walletID).Scan(&v.Version); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update wallet_limits set replaced_at = now() where wallet_id = $1 and replaced_at is null`, walletID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `insert into wallet_limits (wallet_id, version, max_trade_sol, max_pool_pct, daily_loss_sol, max_impact_pct)
			values ($1, $2, $3, $4, $5, $6) returning created_at`,
			walletID, v.Version, s.MaxTradeSOL, s.MaxPoolPct, s.DailyLossSOL, s.MaxImpactPct).Scan(&v.CreatedAt)
	})
	return v, err
}

// Current is the version in force for the wallet, nil when none was saved.
func Current(ctx context.Context, db *pgxpool.Pool, walletID int64) (*Version, error) {
	vs, err := versions(ctx, db, `where wallet_id = $1 and replaced_at is null`, walletID)
	if err != nil || len(vs) == 0 {
		return nil, err
	}
	return &vs[0], nil
}

// History is every version of the wallet's limits, newest first.
func History(ctx context.Context, db *pgxpool.Pool, walletID int64) ([]Version, error) {
	return versions(ctx, db, `where wallet_id = $1`, walletID)
}

func versions(ctx context.Context, db *pgxpool.Pool, where string, args ...any) ([]Version, error) {
	rows, err := db.Query(ctx, `select version, created_at, replaced_at, max_trade_sol, max_pool_pct, daily_loss_sol, max_impact_pct
		from wallet_limits `+where+` order by version desc`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Version{}
	for rows.Next() {
		var v Version
		if err := rows.Scan(&v.Version, &v.CreatedAt, &v.ReplacedAt, &v.MaxTradeSOL, &v.MaxPoolPct, &v.DailyLossSOL, &v.MaxImpactPct); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
