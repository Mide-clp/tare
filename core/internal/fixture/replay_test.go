package fixture

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/store"
	"github.com/mide-clp/tare/internal/testdb"
)

// The committed synthetic set replays offline to a ready wallet, with no
// call missing a file.
func TestSyntheticSetReplays(t *testing.T) {
	dir, err := Pick(filepath.Join("..", "..", "..", "fixtures"))
	if err != nil {
		t.Skip(err)
	}
	m, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	db := testdb.Open(t)
	ctx := context.Background()
	c, r := cg.NewReplay(dir), chain.NewReplay(dir)
	var misses []string
	c.OnCall = func(call cg.Call) {
		if call.Err != nil {
			misses = append(misses, call.Endpoint+": "+call.Err.Error())
		}
	}
	r.OnCall = func(call chain.Call) {
		if call.Err != nil {
			misses = append(misses, call.Method+": "+call.Err.Error())
		}
	}
	now := m.Now
	e := pipeline.New(db, c, r, store.Hasher{Salt: "t"}, pipeline.Config{SOLUSDPool: m.SOLUSDPool, Now: func() time.Time { return now }, Source: "replay"})
	e.Logf = t.Logf
	id, err := Prepare(ctx, db, e, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	var status string
	var priced int
	_ = db.QueryRow(ctx, `select status, (select count(*) from swaps where wallet_id = $1 and status = 'priced') from wallets where id = $1`, id).Scan(&status, &priced)
	if status != "ready" || priced == 0 {
		t.Fatalf("status %s, priced %d", status, priced)
	}
	if len(misses) > 0 {
		t.Fatalf("%d calls had no fixture, first: %s", len(misses), misses[0])
	}
	t.Logf("%s: %d priced", m.Label, priced)
}
