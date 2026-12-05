package api

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/mide-clp/tare/internal/apps"
)

// AppUse is one trading app's trades in the review (PLAN-v3 T6): how many,
// the SOL they moved, what the app took, its rate as measured and as the
// app publishes it, and what the same trades would have paid in Jupiter's
// published fee.
type AppUse struct {
	App       string     `json:"app"` // "" is direct or unknown
	Trades    int        `json:"trades"`
	VolumeSOL float64    `json:"volume_sol"`
	FeeSOL    float64    `json:"fee_sol"`
	FeePct    *float64   `json:"fee_pct"` // fee over volume, nil with no volume
	Published *apps.Rate `json:"published"`
	RouteSOL  float64    `json:"route_sol"` // the same trades at the route's rates
	SavedSOL  float64    `json:"saved_sol"` // fee less route; below zero the route costs more
	NewTrades int        `json:"new_trades"`
}

// AppCompare is the T6 answer: one row per app, and the route compared with.
type AppCompare struct {
	Apps  []AppUse   `json:"apps"`
	Route apps.Route `json:"route"`
	Note  string     `json:"note"`
}

// appCompare works T6 out over the review's swaps. A swap's app fee is what
// it paid to accounts whose payments rise with the trade's size (the same
// test as the cost report's Fees and tips); tips and network fees are left
// out, since every route pays them. Token age decides Jupiter's rate per
// trade; with no known age the higher rate is taken.
func (s *Server) appCompare(ctx context.Context, id int64, rows []SwapRow, born map[string]time.Time) (AppCompare, error) {
	out := AppCompare{Apps: []AppUse{}, Route: apps.Jupiter,
		Note: "App fees are the SOL each trade paid to its app's fee account. The pool's own fee is in the price whichever way the trade is made, so it is not compared. Network fees and tips are left out: every way of trading pays them."}
	pays, accts, err := s.walletPayments(ctx, id)
	if err != nil {
		return out, err
	}
	feeLam := map[string]int64{}
	for _, p := range pays {
		if a := accts[p.acct]; a != nil && a.isAppFee() {
			feeLam[p.sig] += p.lam
		}
	}
	by := map[string]*AppUse{}
	seen := map[string]bool{}
	r := apps.Jupiter
	for _, x := range rows {
		if x.SizeSOL == nil || *x.SizeSOL <= 0 {
			continue
		}
		name := ""
		if x.App != nil {
			name = *x.App
		}
		u := by[name]
		if u == nil {
			u = &AppUse{App: name}
			if rt, ok := apps.Rates[name]; ok {
				u.Published = &rt
			}
			by[name] = u
		}
		u.Trades++
		u.VolumeSOL += *x.SizeSOL
		if !seen[x.Signature] { // one fee per transaction, however many swaps it holds
			u.FeeSOL += float64(feeLam[x.Signature]) / 1e9
			seen[x.Signature] = true
		}
		pct := r.NewPct
		if b, ok := born[x.Mint]; ok && x.At.Sub(b) >= time.Duration(r.NewHours*float64(time.Hour)) {
			pct = r.Pct
		} else {
			u.NewTrades++
		}
		u.RouteSOL += *x.SizeSOL * pct / 100
	}
	for _, u := range by {
		if u.VolumeSOL > 0 {
			p := round9(u.FeeSOL / u.VolumeSOL * 100)
			u.FeePct = &p
		}
		u.SavedSOL = round9(u.FeeSOL - u.RouteSOL)
		u.VolumeSOL, u.FeeSOL, u.RouteSOL = round9(u.VolumeSOL), round9(u.FeeSOL), round9(u.RouteSOL)
		out.Apps = append(out.Apps, *u)
	}
	// named apps first, by trades; direct or unknown last
	sort.Slice(out.Apps, func(i, j int) bool {
		a, b := out.Apps[i], out.Apps[j]
		if (a.App == "") != (b.App == "") {
			return b.App == ""
		}
		return a.Trades > b.Trades
	})
	return out, nil
}

func round9(v float64) float64 { return math.Round(v*1e9) / 1e9 }
