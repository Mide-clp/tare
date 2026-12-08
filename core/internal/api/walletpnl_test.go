package api

import (
	"math"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/accounts"
)

// The wallet's profit and loss adds up: on sales plus on what is held makes
// the total, each token's two parts make its total, and the tokens add up to
// the headline. The day-by-day line ends on the headline.
func TestWalletPnLAddsUp(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	wl := p.add(e.world.Wallet)
	var out struct {
		Totals struct {
			Realised   float64 `json:"realised_sol"`
			Unrealised float64 `json:"unrealised_sol"`
			Total      float64 `json:"total_sol"`
			Trades     int     `json:"trades"`
		} `json:"totals"`
		Tokens []struct {
			Mint       string   `json:"mint"`
			Realised   float64  `json:"realised_sol"`
			Unrealised *float64 `json:"unrealised_sol"`
			Total      float64  `json:"total_sol"`
		} `json:"tokens"`
		Days []struct {
			Total float64 `json:"total_sol"`
		} `json:"by_day"`
		Counted struct {
			Trades     int `json:"trades"`
			NotChecked []struct {
				Reason string `json:"reason"`
				Count  int    `json:"count"`
				Words  string `json:"words"`
			} `json:"not_checked"`
		} `json:"counted"`
	}
	p.get("/api/wallets/"+wl.Token+"/pnl", &out)
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-6 }
	if len(out.Tokens) == 0 || out.Totals.Trades == 0 {
		t.Fatalf("no tokens: %+v", out.Totals)
	}
	if !near(out.Totals.Realised+out.Totals.Unrealised, out.Totals.Total) {
		t.Fatalf("parts %v + %v, total %v", out.Totals.Realised, out.Totals.Unrealised, out.Totals.Total)
	}
	sum := 0.0
	for _, x := range out.Tokens {
		u := 0.0
		if x.Unrealised != nil {
			u = *x.Unrealised
		}
		if !near(x.Realised+u, x.Total) {
			t.Fatalf("token %s: %v + %v, total %v", x.Mint[:4], x.Realised, u, x.Total)
		}
		sum += x.Total
	}
	if !near(sum, out.Totals.Total) {
		t.Fatalf("tokens %v, headline %v", sum, out.Totals.Total)
	}
	if n := len(out.Days); n == 0 || !near(out.Days[n-1].Total, out.Totals.Total) {
		t.Fatalf("the line does not end on the headline")
	}
	// every trade of the period is in the result, none dropped: the ones not
	// checked are counted with their reason, and still in the trades
	if out.Counted.Trades != out.Totals.Trades {
		t.Fatalf("%d trades in the period, %d in the result", out.Counted.Trades, out.Totals.Trades)
	}
	var left int
	_ = e.engine.DB.QueryRow(t.Context(), `select count(*) from swaps s join wallets w on w.id = s.wallet_id where w.token = $1 and s.status = 'left_out'`, wl.Token).Scan(&left)
	n := 0
	for _, x := range out.Counted.NotChecked {
		n += x.Count
		if x.Words == "" {
			t.Errorf("reason %s has no words", x.Reason)
		}
	}
	if n != left {
		t.Errorf("not checked %d, left out %d", n, left)
	}
	// the synthetic pools hold real money: every held token has a price now
}

// One report over one period shows one bought, one sold, one fees and one
// result on every page: Overview (summary), Profit and loss, What it cost and
// Review all carry the same figures, read from one function, and the
// figures each page prints from them agree.
func TestOneSetOfFiguresEverywhere(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	wl := p.add(e.world.Wallet)
	type figs struct {
		Trades     int     `json:"trades"`
		BoughtSOL  float64 `json:"bought_sol"`
		SoldSOL    float64 `json:"sold_sol"`
		FeesSOL    float64 `json:"fees_sol"`
		Realised   float64 `json:"realised_sol"`
		Unrealised float64 `json:"unrealised_sol"`
		Total      float64 `json:"total_sol"`
	}
	var pl struct {
		Figures *figs `json:"figures"`
		Totals  struct {
			Bought float64 `json:"bought_sol"`
			Sold   float64 `json:"sold_sol"`
			Fees   float64 `json:"fees_sol"`
			Total  float64 `json:"total_sol"`
			Trades int     `json:"trades"`
		} `json:"totals"`
	}
	var ov struct {
		Figures *figs `json:"figures"`
		Money   struct {
			All struct {
				Net    float64 `json:"net_sol"`
				Bought float64 `json:"bought_sol"`
				Sold   float64 `json:"sold_sol"`
				Fees   float64 `json:"fees_sol"`
			} `json:"all"`
			Closed struct {
				Net float64 `json:"net_sol"`
			} `json:"closed"`
		} `json:"money"`
	}
	var co struct {
		Figures *figs `json:"figures"`
		Totals  struct {
			Volume float64 `json:"volume_sol"`
		} `json:"totals"`
	}
	var rv struct {
		Figures *figs `json:"figures"`
	}
	base := "/api/wallets/" + wl.Token
	p.get(base+"/pnl", &pl)
	p.get(base+"/summary", &ov)
	p.get(base+"/costs", &co)
	p.get(base+"/trips", &rv)
	if pl.Figures == nil || ov.Figures == nil || co.Figures == nil || rv.Figures == nil {
		t.Fatalf("a page has no figures: pnl %v overview %v cost %v review %v", pl.Figures, ov.Figures, co.Figures, rv.Figures)
	}
	f := *pl.Figures
	if f.Trades == 0 || f.BoughtSOL <= 0 || f.SoldSOL <= 0 {
		t.Fatalf("no figures: %+v", f)
	}
	for name, g := range map[string]figs{"overview": *ov.Figures, "what it cost": *co.Figures, "review": *rv.Figures} {
		if g != f {
			t.Errorf("%s: %+v, Profit and loss %+v", name, g, f)
		}
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	// what each page prints from them
	if !near(pl.Totals.Bought, f.BoughtSOL) || !near(pl.Totals.Sold, f.SoldSOL) || !near(pl.Totals.Total, f.Total) || pl.Totals.Trades != f.Trades {
		t.Errorf("Profit and loss totals %+v", pl.Totals)
	}
	if a := ov.Money.All; !near(a.Bought, f.BoughtSOL) || !near(a.Sold, f.SoldSOL) || !near(a.Fees, f.FeesSOL) || !near(a.Net, f.Total) {
		t.Errorf("overview money %+v", a)
	}
	if !near(co.Totals.Volume, f.BoughtSOL+f.SoldSOL) {
		t.Errorf("what it cost traded %v, bought and sold %v", co.Totals.Volume, f.BoughtSOL+f.SoldSOL)
	}
}

// One wallet over one period has one headline result and one trade count:
// Review, Exits, Profit and loss, Overview and the share card all lead with the
// period's result, sold plus still held at today's prices. Review's buys
// since sold are a part under it, never the headline.
func TestOneHeadlineEverywhere(t *testing.T) {
	e := setup(t)
	p := e.person(t)
	wl := p.add(e.world.Wallet)
	var w Wallet
	p.get("/api/wallets/"+wl.Token, &w)
	if w.WindowFrom == nil || w.WindowTo == nil {
		t.Fatalf("no window: %+v", w)
	}
	from, to := w.WindowFrom.UTC().Format(time.RFC3339), w.WindowTo.UTC().Format(time.RFC3339)
	q := "?from=" + url.QueryEscape(from) + "&to=" + url.QueryEscape(to)
	type head struct {
		Figures *struct {
			Trades int     `json:"trades"`
			Total  float64 `json:"total_sol"`
		} `json:"figures"`
	}
	var rv, pl, ov head
	var plt struct {
		Totals struct {
			Total  float64 `json:"total_sol"`
			Trades int     `json:"trades"`
		} `json:"totals"`
	}
	base := "/api/wallets/" + wl.Token
	p.get(base+"/trips"+q, &rv)
	// Exits reads the same answer as Review: its own figure (the sold buys it
	// could price) sits beside the period's one result, never in its place
	var ex struct {
		head
		ExitReport *struct {
			Buys int `json:"buys"`
		} `json:"exit_report"`
	}
	p.get(base+"/trips"+q, &ex)
	if ex.Figures == nil || *ex.Figures != *rv.Figures {
		t.Errorf("Exits' result %+v, Review's %+v", ex.Figures, rv.Figures)
	}
	p.get(base+"/pnl"+q, &pl)
	p.get(base+"/pnl"+q, &plt)
	p.get(base+"/summary"+q, &ov)
	if rv.Figures == nil || pl.Figures == nil || ov.Figures == nil {
		t.Fatalf("a page has no headline: review %v, profit and loss %v, overview %v", rv.Figures, pl.Figures, ov.Figures)
	}
	f := *pl.Figures
	if f.Trades == 0 {
		t.Fatalf("no trades in the period")
	}
	if *rv.Figures != f || *ov.Figures != f {
		t.Errorf("headlines differ: review %+v, profit and loss %+v, overview %+v", *rv.Figures, f, *ov.Figures)
	}
	if math.Abs(plt.Totals.Total-f.Total) > 1e-9 || plt.Totals.Trades != f.Trades {
		t.Errorf("Profit and loss prints %+v, the headline is %+v", plt.Totals, f)
	}
	// the share card for the same period
	r := httptest.NewRequest("GET", base+"/card.png"+q, nil)
	var id int64
	if err := e.engine.DB.QueryRow(t.Context(), `select id from wallets where token = $1`, wl.Token).Scan(&id); err != nil {
		t.Fatal(err)
	}
	stored, err := e.api.walletByID(t.Context(), accounts.Who{}, id)
	if err != nil {
		t.Fatal(err)
	}
	v, ref, err := e.api.cardFor(t.Context(), r, stored, false, "tare.test")
	if err != nil || ref != nil {
		t.Fatalf("card: %v %+v", err, ref)
	}
	d := solDecimals(math.Abs(f.Total))
	verb := "Made "
	if f.Total < 0 {
		verb = "Lost "
	}
	if fig := v.card.Figure; !strings.HasPrefix(fig, verb) || !strings.Contains(v.card.Headline, strings.TrimPrefix(fig, verb)+" SOL") {
		t.Errorf("card says %q / %q, the period's result is %v (%d decimals)", fig, v.card.Headline, f.Total, d)
	}
	if !strings.Contains(v.card.Kicker, plural(f.Trades, "trade")) {
		t.Errorf("card counts %q, the period has %d trades", v.card.Kicker, f.Trades)
	}
	if !strings.Contains(v.card.Sub, "Of which, buys it has since sold") {
		t.Errorf("card's sold buys are not a labelled part: %q", v.card.Sub)
	}
}
