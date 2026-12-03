package api

import (
	"context"
	"testing"
)

// The sample wallet is "Sample wallet" on every screen, whatever label the
// recording gave it ("Demo wallet" in the 3 December set).
func TestSampleWalletHasOneName(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	ctx := context.Background()
	id, err := e.engine.AddWallet(ctx, e.world.Wallet, "Demo wallet", true, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.api.DB.Exec(ctx, `update wallets set public = true where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	var list struct {
		Rows []Wallet `json:"rows"`
	}
	a.get("/api/wallets", &list)
	n := 0
	for _, w := range list.Rows {
		if w.Demo {
			n++
			if w.Label == nil || *w.Label != SampleWalletLabel {
				t.Fatalf("label %v", w.Label)
			}
		}
	}
	if n == 0 {
		t.Fatal("the sample wallet is not listed")
	}
}
