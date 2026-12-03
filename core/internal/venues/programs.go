// Package venues names the program a swap ran on.
//
// Copied from the harness's meme/core/internal/mywallets/programs.go at
// commit 6053522e and changed: the NFT and staking rows and flags are
// dropped, and the router rule that lived inside mywallets.Parse
// (parse.go:296-316) is added as Route. See docs/COPIED.md.
package venues

import (
	"github.com/mide-clp/tare/internal/ledger"
	"github.com/mide-clp/tare/internal/solana/decode"
)

// Venue names a program family a swap ran on.
type Venue string

const (
	VenueJupiter    Venue = "jupiter"
	VenuePump       Venue = "pump"
	VenuePumpSwap   Venue = "pumpswap"
	VenueRaydium    Venue = "raydium"
	VenueMeteora    Venue = "meteora"
	VenueOrca       Venue = "orca"
	VenueSystem     Venue = "system"
	VenueToken      Venue = "token"
	VenueHousekeep  Venue = "housekeeping"
	VenueUnlabelled Venue = ""
)

// JupiterV6 is the Jupiter aggregator program (the harness reads it from
// platform/go/wallet.JupiterV6).
const JupiterV6 = "JUP6LkbZbjS1jKKwapdHNy74zcZ3tLUZoi5QNyVTaV4"

// Program is one program id the reader knows.
type Program struct {
	Name  string
	Venue Venue
	Swap  bool
}

// Programs are the public program ids the app names.
var Programs = map[string]Program{
	JupiterV6:                {Name: "Jupiter", Venue: VenueJupiter, Swap: true},
	decode.CurveProgramID:    {Name: "pump.fun", Venue: VenuePump, Swap: true},
	decode.PumpSwapProgramID: {Name: "PumpSwap", Venue: VenuePumpSwap, Swap: true},
	"675kPX9MHTjS2zt1qfr1NYHuzeLXfQM9H24wFSUt1Mp8": {Name: "Raydium", Venue: VenueRaydium, Swap: true},
	"CAMMCzo5YL8w4VFF8KVHrK22GGUsp5VTaW7grrKgrWqK": {Name: "Raydium CLMM", Venue: VenueRaydium, Swap: true},
	"CPMMoo8L3F4NbTegBCKVNunggL7H1ZpdTHKxQB5qKP1C": {Name: "Raydium CPMM", Venue: VenueRaydium, Swap: true},
	"LanMV9sAd7wArD4vJFi2qDdfnVhFxYSUg6eADduJ3uj":  {Name: "Raydium LaunchLab", Venue: VenueRaydium, Swap: true},
	"LBUZKhRxPF3XUpBCjp4YzTKgLccjZhTSDM9YuVaPwxo":  {Name: "Meteora", Venue: VenueMeteora, Swap: true},
	"Eo7WjKq67rjJQSZxS6z3YkapzY3eMj6Xy8X5EQVn5UaB": {Name: "Meteora pools", Venue: VenueMeteora, Swap: true},
	"whirLbMiicVdio4qvUfM5KAg6Ct8VwpYzGff3uctyCc":  {Name: "Orca", Venue: VenueOrca, Swap: true},
	ledger.SystemProgram:                           {Name: "System", Venue: VenueSystem},
	ledger.TokenProgram:                            {Name: "Token", Venue: VenueToken},
	ledger.Token2022Program:                        {Name: "Token-2022", Venue: VenueToken},
	ledger.AssocTokenProgram:                       {Name: "Associated Token", Venue: VenueToken},
	ledger.ComputeBudgetProgram:                    {Name: "Compute Budget", Venue: VenueHousekeep},
	ledger.MemoProgram:                             {Name: "Memo", Venue: VenueHousekeep},
}

// Neutral is a program that moves no value of its own: never a venue.
func Neutral(id string) bool {
	p, ok := Programs[id]
	return ok && (p.Venue == VenueSystem || p.Venue == VenueToken || p.Venue == VenueHousekeep)
}

// ProgramName is a program id's name, "" when unknown.
func ProgramName(id string) string { return Programs[id].Name }

// Route is the router and the venue of one transaction, read from the
// programs it called: the top-level programs first, then the ones called
// beneath them. When Jupiter is among them the router is Jupiter and the
// venue is the first swap program beneath it.
type Route struct {
	Router       string // "Jupiter" or ""
	Venue        string // display name; "unlabelled venue" when the program is not in the table
	VenueProgram string
	Hops         int // swap programs seen beneath the router
}

// Label is the route as a user reads it: "Raydium, through Jupiter", or the
// exchange alone when the app is not known ("pump.fun").
func (r Route) Label() string {
	if r.Router != "" && r.Venue != "" && r.Venue != r.Router {
		if r.Router == AnotherApp {
			return r.Venue
		}
		return r.Venue + ", through " + r.Router
	}
	if r.Venue != "" {
		return r.Venue
	}
	return r.Router
}

// RouteOf reads a route from the ordered top-level and inner programs.
// AnotherApp is the router name of an unnamed front-end program that sent
// the swap to a known venue.
const AnotherApp = "another app"

func RouteOf(outer []string, inner []string) Route {
	var r Route
	jup := false
	for _, p := range append(append([]string{}, outer...), inner...) {
		if p == JupiterV6 {
			jup = true
		}
	}
	if jup {
		r.Router = "Jupiter"
	}
	seen := map[string]bool{}
	pick := func(list []string) {
		for _, p := range list {
			if p == JupiterV6 || Neutral(p) || p == "" {
				continue
			}
			if !seen[p] {
				seen[p] = true
				if Programs[p].Swap {
					r.Hops++
				}
			}
			if r.VenueProgram == "" {
				r.VenueProgram = p
				if n := ProgramName(p); n != "" {
					r.Venue = n
				} else {
					r.Venue = "unlabelled venue"
				}
			}
		}
	}
	order := append(append([]string{}, outer...), inner...)
	if jup {
		order = append(append([]string{}, inner...), outer...)
	}
	// The venue is the first known swap program anywhere in the
	// transaction: a front-end app's own program that calls Pump.fun or a
	// pool inside is the router, not the venue.
	for _, p := range order {
		if Programs[p].Swap && p != JupiterV6 {
			r.VenueProgram, r.Venue = p, ProgramName(p)
			break
		}
	}
	if r.VenueProgram != "" && !jup {
		for _, p := range outer {
			if p != "" && !Neutral(p) && p != JupiterV6 && ProgramName(p) == "" {
				r.Router = AnotherApp
				break
			}
		}
	}
	if jup {
		pick(inner)
		pick(outer)
	} else {
		pick(outer)
		pick(inner)
	}
	if r.VenueProgram == "" && jup {
		r.Venue = "Jupiter"
		r.VenueProgram = JupiterV6
	}
	return r
}
