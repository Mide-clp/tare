package exits

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Plan is one version of a wallet's plan for a token.
type Plan struct {
	ID         int64      `json:"-"`
	Mint       string     `json:"mint"`
	Version    int        `json:"version"`
	CreatedAt  time.Time  `json:"created_at"`
	ReplacedAt *time.Time `json:"replaced_at"` // nil while in force
	Steps      []Step     `json:"steps"`
	Sentence   string     `json:"sentence"`
}

// ErrSteps is returned by Save when the steps break the rules; Problems
// says how.
var ErrSteps = errors.New("exits: the steps break the plan rules")

// Save puts steps in force for the wallet's token: the plan in force (if
// any) is marked replaced, and kept, and the new one is the next version.
// No steps takes the plan off, as a version of its own.
func Save(ctx context.Context, db *pgxpool.Pool, walletID int64, owner, mint string, steps []Step) (Plan, error) {
	if owner == "" {
		return Plan{}, errors.New("exits: no owner")
	}
	if len(Problems(steps)) > 0 {
		return Plan{}, ErrSteps
	}
	var p Plan
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		// one writer at a time per wallet and token
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended($1, 0))`, fmt.Sprintf("exit_plans:%d:%s:%s", walletID, owner, mint)); err != nil {
			return err
		}
		var next int
		if err := tx.QueryRow(ctx, `select coalesce(max(version), 0) + 1 from exit_plans where wallet_id = $1 and mint = $2 and owner = $3`, walletID, mint, owner).Scan(&next); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update exit_plans set replaced_at = now() where wallet_id = $1 and mint = $2 and owner = $3 and replaced_at is null`, walletID, mint, owner); err != nil {
			return err
		}
		p = Plan{Mint: mint, Version: next, Steps: append([]Step{}, steps...)}
		if err := tx.QueryRow(ctx, `insert into exit_plans (wallet_id, mint, version, owner) values ($1, $2, $3, $4) returning id, created_at`,
			walletID, mint, next, owner).Scan(&p.ID, &p.CreatedAt); err != nil {
			return err
		}
		for i, s := range steps {
			var share *float64
			if s.Sell == SellShare {
				share = s.SharePct
			}
			if _, err := tx.Exec(ctx, `insert into exit_plan_steps (plan_id, idx, at_multiple, sell, share_pct) values ($1, $2, $3, $4, $5)`,
				p.ID, i+1, s.AtMultiple, s.Sell, share); err != nil {
				return err
			}
		}
		return nil
	})
	p.Sentence = Describe(p.Steps)
	return p, err
}

// Current is every plan the owner has in force for the wallet, by token (a plan taken off
// is left out).
func Current(ctx context.Context, db *pgxpool.Pool, walletID int64, owner string) (map[string]Plan, error) {
	ps, err := plans(ctx, db, `where p.wallet_id = $1 and p.owner = $2 and p.owner <> '' and p.replaced_at is null`, walletID, owner)
	if err != nil {
		return nil, err
	}
	out := map[string]Plan{}
	for _, p := range ps {
		if len(p.Steps) > 0 {
			out[p.Mint] = p
		}
	}
	return out, nil
}

// History is every version of the wallet's plan for the token, newest first.
func History(ctx context.Context, db *pgxpool.Pool, walletID int64, owner, mint string) ([]Plan, error) {
	return plans(ctx, db, `where p.wallet_id = $1 and p.mint = $2 and p.owner = $3 and p.owner <> ''`, walletID, mint, owner)
}

func plans(ctx context.Context, db *pgxpool.Pool, where string, args ...any) ([]Plan, error) {
	rows, err := db.Query(ctx, `select p.id, p.mint, p.version, p.created_at, p.replaced_at, s.at_multiple, s.sell, s.share_pct
		from exit_plans p left join exit_plan_steps s on s.plan_id = p.id `+where+` order by p.mint, p.version desc, s.idx`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Plan
	for rows.Next() {
		var p Plan
		var at *float64
		var sell *string
		var share *float64
		if err := rows.Scan(&p.ID, &p.Mint, &p.Version, &p.CreatedAt, &p.ReplacedAt, &at, &sell, &share); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ID != p.ID {
			p.Steps = []Step{}
			out = append(out, p)
		}
		if at != nil && sell != nil {
			last := &out[len(out)-1]
			last.Steps = append(last.Steps, Step{AtMultiple: *at, Sell: *sell, SharePct: share})
		}
	}
	for i := range out {
		out[i].Sentence = Describe(out[i].Steps)
	}
	return out, rows.Err()
}
