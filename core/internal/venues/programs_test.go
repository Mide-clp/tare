package venues

import (
	"testing"

	"github.com/mide-clp/tare/internal/solana/decode"
)

func TestRoutes(t *testing.T) {
	unknown := "UnknownApp1111111111111111111111111111111111" // a made-up program id
	cb := "ComputeBudget111111111111111111111111111111"
	cases := []struct {
		name         string
		outer, inner []string
		label        string
	}{
		{"direct pump.fun", []string{cb, decode.CurveProgramID}, nil, "pump.fun"},
		{"an unnamed app calling pump.fun", []string{cb, unknown}, []string{decode.CurveProgramID}, "another app → pump.fun"},
		{"Jupiter into Raydium", []string{cb, JupiterV6}, []string{"675kPX9MHTjS2zt1qfr1NYHuzeLXfQM9H24wFSUt1Mp8"}, "Jupiter → Raydium"},
		{"an unnamed program alone", []string{cb, unknown}, nil, "unlabelled venue"},
	}
	for _, c := range cases {
		if got := RouteOf(c.outer, c.inner).Label(); got != c.label {
			t.Errorf("%s: %q, want %q", c.name, got, c.label)
		}
	}
}
