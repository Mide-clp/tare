package tokencheck

import (
	"testing"

	"github.com/mide-clp/tare/internal/cg"
)

func TestPoolNameNeverRepeatsTheToken(t *testing.T) {
	const amd, sol = "AMDmint1111111111111111111111111111111111111", "So11111111111111111111111111111111111111112"
	for _, c := range []struct {
		p    cg.Pool
		want string
	}{
		{cg.Pool{Name: "AMD / AMD", BaseMint: amd, QuoteMint: sol}, "AMD / SOL"},
		{cg.Pool{Name: "AMD / AMD", BaseMint: sol, QuoteMint: amd}, "AMD / SOL"},
		{cg.Pool{Name: "BONK / SOL", BaseMint: amd, QuoteMint: sol}, "BONK / SOL"},
		{cg.Pool{Name: "X / X", BaseMint: amd, QuoteMint: "QuoteMint99999999999999999999999999999999zz"}, "X / Quot…99zz"},
	} {
		if got := poolName(c.p, amd); got != c.want {
			t.Errorf("poolName(%q) = %q, want %q", c.p.Name, got, c.want)
		}
	}
}
