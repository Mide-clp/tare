package api

import (
	"math"
	"strings"
	"testing"

	"github.com/mide-clp/tare/internal/apps"
)

// T6: every rate shown names its page and the day it was read, and the
// app rows add up to the trades the review read, each priced at Jupiter's
// published rate (never below its lowest, never above its highest).
func TestAppCompareNamesItsRates(t *testing.T) {
	for name, r := range apps.Rates {
		if !strings.HasPrefix(r.Source, "https://") || len(r.Read) != 10 || r.Note == "" || r.Pct <= 0 {
			t.Errorf("rate for %s lacks its source, read date or note: %+v", name, r)
		}
	}
	e := setup(t)
	a := e.person(t)
	wl := a.add(e.world.Wallet)
	var out struct {
		Trades int        `json:"trades"`
		Apps   AppCompare `json:"apps"`
	}
	a.get("/api/wallets/"+wl.Token+"/trips", &out)
	if out.Apps.Route.Source == "" || out.Apps.Route.Read == "" {
		t.Fatalf("the route has no source: %+v", out.Apps.Route)
	}
	n := 0
	for _, u := range out.Apps.Apps {
		n += u.Trades
		lo, hi := u.VolumeSOL*apps.Jupiter.Pct/100, u.VolumeSOL*apps.Jupiter.NewPct/100
		if u.RouteSOL < lo-1e-9 || u.RouteSOL > hi+1e-9 {
			t.Errorf("%q: route %.6f outside %.6f..%.6f", u.App, u.RouteSOL, lo, hi)
		}
		if math.Abs(u.SavedSOL-(u.FeeSOL-u.RouteSOL)) > 1e-6 {
			t.Errorf("%q: saved %.6f is not fee less route", u.App, u.SavedSOL)
		}
	}
	if n == 0 || n > out.Trades {
		t.Errorf("apps count %d trades of %d read", n, out.Trades)
	}
}
