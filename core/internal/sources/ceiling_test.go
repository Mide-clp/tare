package sources

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/callctx"
	"github.com/mide-clp/tare/internal/testdb"
)

func TestCeilingStopsAtTheDailyCountAndResetsAtMidnightUTC(t *testing.T) {
	now := time.Date(2026, 12, 5, 23, 59, 0, 0, time.UTC)
	c := &Ceiling{Source: CoinGecko, Daily: 3, Now: func() time.Time { return now }}
	for i := 0; i < 3; i++ {
		if err := c.Allow(context.Background()); err != nil {
			t.Fatalf("call %d refused: %v", i+1, err)
		}
	}
	if err := c.Allow(context.Background()); !errors.Is(err, ErrCeiling) {
		t.Fatalf("call 4: got %v, want ErrCeiling", err)
	}
	now = now.Add(2 * time.Minute) // 00:01 UTC the next day
	if err := c.Allow(context.Background()); err != nil {
		t.Fatalf("after 00:00 UTC: %v", err)
	}
	if got := UntilReset(time.Date(2026, 12, 5, 22, 30, 0, 0, time.UTC)); got != 90*time.Minute {
		t.Fatalf("UntilReset = %v, want 1h30m", got)
	}
	if err := (&Ceiling{Daily: 0}).Allow(context.Background()); err != nil {
		t.Fatalf("no ceiling refused a call: %v", err)
	}
}

// Background work (cross-checks, the key usage poll) stops at its share of
// the day, so a visitor's new wallet still finds room after it.
func TestCeilingKeepsRoomForVisitorsAfterBackgroundWork(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	c := &Ceiling{Source: CoinGecko, Daily: 4, Now: func() time.Time { return now }}
	bg := callctx.WithBackground(context.Background())
	for i := 0; i < 2; i++ {
		if err := c.Allow(bg); err != nil {
			t.Fatalf("background call %d refused: %v", i+1, err)
		}
	}
	if err := c.Allow(bg); !errors.Is(err, ErrCeiling) {
		t.Fatalf("background call 3: got %v, want ErrCeiling at half", err)
	}
	for i := 0; i < 2; i++ {
		if err := c.Allow(context.Background()); err != nil {
			t.Fatalf("visitor call %d refused after background stopped: %v", i+1, err)
		}
	}
}

// An operator's reset: today's calls stay recorded, and the ceiling counts again from zero.
func TestResetTodayStartsTheCountAgain(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	day := time.Now().UTC().Format("2006-01-02")
	if _, err := db.Exec(ctx, `insert into source_calls (day, source, endpoint, calls) values ($1::date, $2, 'test', 3)`, day, CoinGecko); err != nil {
		t.Fatal(err)
	}
	c := &Ceiling{DB: db, Source: CoinGecko, Daily: 3}
	if err := c.Allow(context.Background()); !errors.Is(err, ErrCeiling) {
		t.Fatalf("before the reset: %v, want ErrCeiling", err)
	}
	if err := ResetToday(ctx, db, CoinGecko); err != nil {
		t.Fatal(err)
	}
	// the same running ceiling sees the reset within a minute, through Reached as well as Allow
	at := time.Now().Add(2 * time.Minute)
	c.Now = func() time.Time { return at }
	if c.Reached() {
		t.Fatal("Reached after the reset")
	}
	if err := c.Allow(context.Background()); err != nil {
		t.Fatalf("after the reset: %v", err)
	}
	var kept int
	_ = db.QueryRow(ctx, `select sum(calls) from source_calls where source = $1`, CoinGecko).Scan(&kept)
	if kept != 3 {
		t.Fatalf("recorded calls %d, want 3 kept", kept)
	}
}

// Wallet reads stop at their share of the day, and what is left is kept for
// what a person asks for directly (a plan, a token check).
func TestCeilingKeepsAReserveForPlansAndTokenChecks(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	c := &Ceiling{Source: CoinGecko, Daily: 20, Now: func() time.Time { return now }}
	read := callctx.WithWallet(context.Background(), 7)
	for i := 0; i < 17; i++ {
		if err := c.Allow(read); err != nil {
			t.Fatalf("wallet read call %d refused: %v", i+1, err)
		}
	}
	if err := c.Allow(read); !errors.Is(err, ErrCeiling) {
		t.Fatalf("wallet read call 18: got %v, want ErrCeiling at the read share", err)
	}
	if !c.ReadsReached() || c.Reached() {
		t.Fatalf("ReadsReached %v, Reached %v; want reads full and the day not", c.ReadsReached(), c.Reached())
	}
	for i := 0; i < 3; i++ {
		if err := c.Allow(context.Background()); err != nil {
			t.Fatalf("plan call %d refused after reads stopped: %v", i+1, err)
		}
	}
	if err := c.Allow(context.Background()); !errors.Is(err, ErrCeiling) {
		t.Fatalf("call past the day: got %v, want ErrCeiling", err)
	}
}

// One wallet cannot take the day: it stops at its own cap, another wallet
// still reads, and the first goes on the next day.
func TestCeilingCapsOneWalletADay(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	c := &Ceiling{Source: CoinGecko, Daily: 100, PerWallet: 5, Now: func() time.Time { return now }}
	busy, other := callctx.WithWallet(context.Background(), 1), callctx.WithWallet(context.Background(), 2)
	for i := 0; i < 5; i++ {
		if err := c.Allow(busy); err != nil {
			t.Fatalf("call %d refused: %v", i+1, err)
		}
	}
	err := c.Allow(busy)
	if !errors.Is(err, ErrWalletDay) || !Stopped(err) {
		t.Fatalf("call 6 for the busy wallet: got %v, want ErrWalletDay", err)
	}
	if err := c.Allow(other); err != nil {
		t.Fatalf("another wallet refused: %v", err)
	}
	if c.ReadsReached() {
		t.Fatal("one capped wallet filled the day for everyone")
	}
	now = now.Add(24 * time.Hour)
	if err := c.Allow(busy); err != nil {
		t.Fatalf("the busy wallet the next day: %v", err)
	}
}
