package sources

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/tare/internal/callctx"
)

// ErrCeiling is returned instead of a call once a source's daily ceiling is
// reached. It resets at 00:00 UTC. Visitors only ever read a neutral line.
var ErrCeiling = errors.New("daily call ceiling reached")

// ErrWalletDay is returned instead of a call once one wallet's report has
// used its own share of the day. Its waiting trades are checked the next day.
var ErrWalletDay = errors.New("this wallet's calls for today are used")

// Stopped reports whether err is a day's limit (the whole ceiling, or one
// wallet's share of it) and not a fault: the work waits for the next day.
func Stopped(err error) bool {
	return errors.Is(err, ErrCeiling) || errors.Is(err, ErrWalletDay)
}

// Ceiling caps one source's calls per UTC day, across every visitor and job.
// The day's count starts from what source_calls already holds, so a restart
// does not reset it. Daily <= 0 means no ceiling. The day is shared three
// ways: background work (callctx WithBackground) stops at BackgroundShare of
// Daily; reading wallets (calls tagged with a report) stops at ReadShare; the
// rest is kept for what a person asks for directly (a plan, a token check),
// so those never stop because of wallet reads. One wallet's report may use at
// most PerWallet calls a day, so no wallet takes the day from the others.
type Ceiling struct {
	DB     *pgxpool.Pool
	Source string
	Daily  int
	// BackgroundShare is the part of Daily background work may use (0: half).
	BackgroundShare float64
	// ReadShare is the part of Daily wallet reads may use (0: 0.85).
	ReadShare float64
	// PerWallet caps one wallet's calls a day (0: no cap).
	PerWallet int
	Now       func() time.Time // tests

	mu     sync.Mutex
	day    string
	n      int
	wallet map[int64]int
	synced time.Time
}

func (c *Ceiling) readLimit() int {
	share := c.ReadShare
	if share <= 0 || share > 1 {
		share = 0.85
	}
	return int(float64(c.Daily) * share)
}

// Allow counts one call, or returns ErrCeiling when the day's ceiling is
// reached (for background work, its share of it).
func (c *Ceiling) Allow(ctx context.Context) error {
	if c == nil || c.Daily <= 0 {
		return nil
	}
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sync(now())
	limit := c.Daily
	id := callctx.Wallet(ctx)
	switch {
	case callctx.Background(ctx):
		share := c.BackgroundShare
		if share <= 0 || share > 1 {
			share = 0.5
		}
		limit = int(float64(c.Daily) * share)
	case id != 0:
		limit = c.readLimit()
	}
	if c.n >= limit {
		return ErrCeiling
	}
	if id != 0 && c.PerWallet > 0 {
		used, seen := c.wallet[id]
		if !seen {
			used = c.storedWallet(c.day, id)
		}
		if used >= c.PerWallet {
			c.wallet[id] = used
			return ErrWalletDay
		}
		c.wallet[id] = used + 1
	}
	c.n++
	return nil
}

// ReadsReached reports whether wallet reads have used their share of today
// (a new wallet could not be read; plans and token checks still can).
func (c *Ceiling) ReadsReached() bool {
	if c == nil || c.Daily <= 0 {
		return false
	}
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sync(now())
	return c.n >= c.readLimit()
}

// Reached reports whether today's ceiling is used up (without counting a call).
func (c *Ceiling) Reached() bool {
	if c == nil || c.Daily <= 0 {
		return false
	}
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sync(now())
	return c.n >= c.Daily
}

// sync starts a new day's count, and follows the database once a minute, so
// an operator's reset (ResetToday, from another process) takes effect without
// a restart. Call with mu held.
func (c *Ceiling) sync(now time.Time) {
	day := now.UTC().Format("2006-01-02")
	if day != c.day || now.Sub(c.synced) > time.Minute {
		c.day, c.n, c.synced = day, c.stored(day), now
		c.wallet = map[int64]int{}
	}
}

// storedWallet is what one wallet's report has called today.
func (c *Ceiling) storedWallet(day string, id int64) int {
	if c.DB == nil {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var n int
	_ = c.DB.QueryRow(ctx, `select coalesce((select calls from wallet_calls where wallet_id = $1 and day = $2::date and source = $3), 0)`, id, day, c.Source).Scan(&n)
	return n
}

func (c *Ceiling) stored(day string) int {
	if c.DB == nil {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var n int
	_ = c.DB.QueryRow(ctx, `select greatest(coalesce((select sum(calls) from source_calls where day = $1::date and source = $2), 0)
		- coalesce((select max(at_calls) from ceiling_resets where day = $1::date and source = $2), 0), 0)`, day, c.Source).Scan(&n)
	return n
}

// ResetToday starts today's count for each source again from zero (the calls
// already made stay in source_calls). For an operator who needs room today.
func ResetToday(ctx context.Context, db *pgxpool.Pool, srcs ...string) error {
	for _, src := range srcs {
		if _, err := db.Exec(ctx, `insert into ceiling_resets (day, source, at_calls)
			select (now() at time zone 'utc')::date, $1, coalesce(sum(calls), 0) from source_calls where day = (now() at time zone 'utc')::date and source = $1`, src); err != nil {
			return err
		}
	}
	return nil
}

// UntilReset is the time left until 00:00 UTC, when every ceiling resets.
func UntilReset(now time.Time) time.Duration {
	n := now.UTC()
	return time.Date(n.Year(), n.Month(), n.Day()+1, 0, 0, 0, 0, time.UTC).Sub(n)
}
