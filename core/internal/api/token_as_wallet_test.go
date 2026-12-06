package api

import (
	"testing"

	"github.com/mide-clp/tare/internal/testdb/synth"
)

// A token's own address pasted as a wallet is refused with its reason,
// for a classic token and a Token-2022 one; a wallet is still read.
func TestTokenAddressIsNotAWallet(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	var classic string
	for m, s := range e.world.Mints {
		if !s.Token2022 {
			classic = m
			break
		}
	}
	for _, mint := range []string{classic, synth.GripMint} {
		var out map[string]any
		if c := p.do("POST", "/api/wallets", map[string]string{"address": mint}, &out); c != 400 {
			t.Fatalf("token %s as a wallet: %d", mint[:4], c)
		}
	}
	var n int
	_ = e.api.DB.QueryRow(t.Context(), `select count(*) from wallets`).Scan(&n)
	if n != 0 {
		t.Fatalf("a refused token left %d reports", n)
	}
	if wl := p.add(e.world.Wallet); wl.Address != e.world.Wallet {
		t.Fatal("the wallet was not read")
	}
}
