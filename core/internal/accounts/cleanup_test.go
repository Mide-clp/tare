package accounts

import (
	"context"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/testdb"
)

// Retention: a report nobody signed in saved goes after the retention time without being opened; a saved report,
// a public one and one opened recently stay.
func TestCleanupRemovesOnlyUnsavedReportsNotOpened(t *testing.T) {
	db := testdb.Open(t)
	ctx := context.Background()
	s := &Service{DB: db, Salt: "test"}
	old := time.Now().Add(-40 * 24 * time.Hour)
	add := func(addr string, public bool, viewed time.Time) int64 {
		var id int64
		if err := db.QueryRow(ctx, `insert into wallets (address, public, created_at, viewed_at) values ($1, $2, $3, $3) returning id`, addr, public, viewed).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	gone := add("RetainTestGone11111111111111111111111111111", false, old)
	add("RetainTestOpened111111111111111111111111111", false, time.Now())
	add("RetainTestPublic111111111111111111111111111", true, old)
	saved := add("RetainTestSaved1111111111111111111111111111", false, old)
	var uid int64
	if err := db.QueryRow(ctx, `insert into users (address) values ('RetainTestUser11111111111111111111111111111') returning id`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `insert into follows (wallet_id, user_id, saved) values ($1, $2, true)`, saved, uid); err != nil {
		t.Fatal(err)
	}
	// a wallet a signed-in user only looked at is not kept: it goes like a visitor's
	looked := add("RetainTestLooked111111111111111111111111111", false, old)
	if _, err := db.Exec(ctx, `insert into follows (wallet_id, user_id) values ($1, $2)`, looked, uid); err != nil {
		t.Fatal(err)
	}
	n, err := s.Cleanup(ctx, 30*24*time.Hour)
	if err != nil || n != 2 {
		t.Fatalf("removed %d, %v; want 2 (the unopened one and the one only looked at)", n, err)
	}
	var kept int
	_ = db.QueryRow(ctx, `select count(*) from wallets where id = $1`, saved).Scan(&kept)
	if kept != 1 {
		t.Fatal("the saved wallet was removed")
	}
	var left int
	_ = db.QueryRow(ctx, `select count(*) from wallets where id = $1`, gone).Scan(&left)
	if left != 0 {
		t.Fatal("the unsaved, unopened report is still there")
	}
}
