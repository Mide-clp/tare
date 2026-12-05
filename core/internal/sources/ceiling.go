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

// Ceiling caps one source's calls per UTC day, across every visitor and job.
// The day's count starts from what source_calls already holds, so a restart
// does not reset it. Daily <= 0 means no ceiling. Background work (callctx
// WithBackground) stops at BackgroundShare of Daily, so visitors always keep
// the rest for the wallets they add.
type Ceiling struct {
	DB     *pgxpool.Pool
	Source string
	Daily  int
	// BackgroundShare is the part of Daily background work may use (0: half).
	BackgroundShare float64
	Now             func() time.Time // tests

	mu  sync.Mutex
	day string
	n   int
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
	day := now().UTC().Format("2006-01-02")
	c.mu.Lock()
	defer c.mu.Unlock()
	if day != c.day {
		c.day, c.n = day, c.stored(day)
	}
	limit := c.Daily
	if callctx.Background(ctx) {
		share := c.BackgroundShare
		if share <= 0 || share > 1 {
			share = 0.5
		}
		limit = int(float64(c.Daily) * share)
	}
	if c.n >= limit {
		return ErrCeiling
	}
	c.n++
	return nil
}

// Reached reports whether today's ceiling is used up (without counting a call).
func (c *Ceiling) Reached() bool {
	if c == nil || c.Daily <= 0 {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.day == time.Now().UTC().Format("2006-01-02") && c.n >= c.Daily
}

func (c *Ceiling) stored(day string) int {
	if c.DB == nil {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var n int
	_ = c.DB.QueryRow(ctx, `select coalesce(sum(calls), 0) from source_calls where day = $1::date and source = $2`, day, c.Source).Scan(&n)
	return n
}

// UntilReset is the time left until 00:00 UTC, when every ceiling resets.
func UntilReset(now time.Time) time.Duration {
	n := now.UTC()
	return time.Date(n.Year(), n.Month(), n.Day()+1, 0, 0, 0, 0, time.UTC).Sub(n)
}
