package api

import (
	"context"
	"strings"
	"testing"
	"time"
)

func goodFacts() readyFacts {
	first := time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)
	typ, near := 90.0, 150.0
	return readyFacts{You: true, Size: 10, To: time.Date(2026, 11, 30, 23, 59, 59, 0, time.UTC), First: &first,
		Trades: 160, Checked: 140, Typical: &typ, Near: 8, NearBps: &near, LimitsSet: true, Held: 2, Planned: 2}
}

func checkBy(cs []readyCheck, key string) readyCheck {
	for _, c := range cs {
		if c.Key == key {
			return c
		}
	}
	return readyCheck{}
}

// H11 check 1: every check says what it needs and what the wallet has, with
// units, and names the page that helps.
func TestReadyEachCheckSaysNeedsAndHas(t *testing.T) {
	cs := readyChecks(goodFacts())
	if len(cs) != 8 {
		t.Fatalf("checks %d", len(cs))
	}
	shorts := []string{"A month of history", "100 trades checked", "Usual trades under 1.5%", "10 SOL trades under 2%",
		"Near its estimate", "Within your limits", "Exit plans written", "No moves left open"}
	for i, c := range cs {
		if c.N != i+1 || c.Short != shorts[i] || c.Needs == "" || c.Has == "" || c.Reason == "" || !strings.HasPrefix(c.Href, "#/") || c.Action == "" {
			t.Fatalf("check %d %+v", i+1, c)
		}
	}
	want := map[string]string{"history": "42 days", "checked": "140 checked", "usual": "0.90% typical", "size": "1.5% typical", "estimate": "none yet", "limits": "none over", "exits": "2 of 2", "moves": "none open"}
	for k, v := range want {
		if c := checkBy(cs, k); c.Has != v {
			t.Fatalf("%s has %q, want %q", k, c.Has, v)
		}
	}
	// the first check opens the Review (HANDOFF 5 Dec)
	if cs[0].Href != "#/review" {
		t.Fatalf("first %+v", cs[0])
	}
	// everything in place but the estimate, which Tare cannot link yet
	for _, c := range cs {
		if c.Met == (c.Key == "estimate") {
			t.Fatalf("met %+v", c)
		}
	}
	if c := checkBy(cs, "size"); c.Href != "#/planner?size=5" || c.Action != "Plan a cheaper size" {
		t.Fatalf("size %+v", c)
	}
}

// H11 check 2: a check that cannot be worked out reads not yet with why,
// never in place.
func TestReadyUnknownIsNeverMet(t *testing.T) {
	f := goodFacts()
	f.First, f.Typical, f.Near, f.NearBps, f.Trades, f.Checked = nil, nil, 0, nil, 0, 0
	cs := readyChecks(f)
	for _, k := range []string{"history", "usual", "size", "estimate"} {
		c := checkBy(cs, k)
		if c.Met || c.Known || c.Reason == "" {
			t.Fatalf("%s %+v", k, c)
		}
	}
	// too few trades near the size is not known either
	f = goodFacts()
	f.Near = 3
	if c := checkBy(readyChecks(f), "size"); c.Met || c.Known || c.Has != "3 trades, too few" {
		t.Fatalf("few %+v", c)
	}
	// thresholds: at the line is not under it
	f = goodFacts()
	at, over := 150.0, 200.0
	f.Typical, f.NearBps, f.Checked = &at, &over, 99
	cs = readyChecks(f)
	for _, k := range []string{"checked", "usual", "size"} {
		if c := checkBy(cs, k); c.Met || !c.Known {
			t.Fatalf("%s %+v", k, c)
		}
	}
	// no limits saved; a token held with no plan; a move open
	f = goodFacts()
	f.LimitsSet, f.Held, f.Planned, f.Unplanned, f.NeedYou = false, 4, 3, []string{"LARK"}, 2
	cs = readyChecks(f)
	if c := checkBy(cs, "limits"); c.Met || c.Has != "no limits saved" {
		t.Fatalf("limits %+v", c)
	}
	if c := checkBy(cs, "exits"); c.Met || c.Has != "3 of 4" || !strings.Contains(c.Reason, "LARK") {
		t.Fatalf("exits %+v", c)
	}
	if c := checkBy(cs, "moves"); c.Met || c.Has != "2 open" {
		t.Fatalf("moves %+v", c)
	}
}

// Voice: "you" on the reader's own wallet, "this wallet" or "its" on the
// sample; no dashes; examples named on the sample.
func TestReadyWords(t *testing.T) {
	f := goodFacts()
	f.You, f.Demo = false, true
	for _, c := range readyChecks(f) {
		all := c.Short + " " + c.Name + " " + c.Has + " " + c.Needs + " " + c.Reason
		if strings.Contains(" "+strings.ToLower(all)+" ", " you ") || strings.Contains(strings.ToLower(all), "your ") && c.Key != "exits" {
			t.Fatalf("sample says you: %q", all)
		}
		if strings.ContainsAny(all, "–—") {
			t.Fatalf("dash: %q", all)
		}
	}
	if c := checkBy(readyChecks(f), "exits"); c.Has != "2 of 2, examples" {
		t.Fatalf("sample exits %+v", c)
	}
	if c := checkBy(readyChecks(f), "limits"); !strings.Contains(c.Reason, "example limits") {
		t.Fatalf("sample limits %+v", c)
	}
}

type readyResp struct {
	SizeSOL float64      `json:"size_sol"`
	Checks  []readyCheck `json:"checks"`
	Met     int          `json:"met"`
	Total   int          `json:"total"`
	Example bool         `json:"example"`
	You     bool         `json:"you"`
}

// H11 through the route: eight checks at the size asked, a size not
// offered refused, someone else reads it as this wallet; limits and plans saved
// on the limits and exits pages move their checks; the sample reads the
// example limits and plans.
func TestReadyRoute(t *testing.T) {
	e := setup(t)
	a := e.person(t)
	wl := a.add(e.world.Wallet)
	path := "/api/wallets/" + wl.Token + "/ready"

	var rr readyResp
	a.get(path, &rr)
	if rr.SizeSOL != 10 || len(rr.Checks) != 8 || rr.Total != 8 || rr.Example || !rr.You {
		t.Fatalf("ready %+v", rr)
	}
	met := 0
	for _, c := range rr.Checks {
		if c.Met {
			met++
		}
		if c.Met && !c.Known {
			t.Fatalf("met but not known %+v", c)
		}
	}
	if met != rr.Met {
		t.Fatalf("met %d, said %d", met, rr.Met)
	}
	if c := checkBy(rr.Checks, "limits"); c.Met || c.Has != "no limits saved" {
		t.Fatalf("limits before %+v", c)
	}
	if c := checkBy(rr.Checks, "estimate"); c.Met || c.Known {
		t.Fatalf("estimate %+v", c)
	}
	var costs struct {
		Totals struct{ Swaps, Priced int } `json:"totals"`
	}
	a.get("/api/wallets/"+wl.Token+"/costs", &costs)
	if c := checkBy(rr.Checks, "checked"); c.Value == nil || int(*c.Value) != costs.Totals.Priced {
		t.Fatalf("checked %+v, costs %+v", c, costs.Totals)
	}

	a.get(path+"?size=2", &rr)
	if rr.SizeSOL != 2 || checkBy(rr.Checks, "size").Short != "2 SOL trades under 2%" {
		t.Fatalf("size 2 %+v", rr)
	}
	if c := rawDo(a, "GET", path+"?size=3", nil, nil); c != 400 {
		t.Fatalf("size 3: %d", c)
	}
	// someone who did not add the wallet, where its report is open to them,
	// reads it in "this wallet" words
	var other readyResp
	if c := e.person(t).do("GET", path, nil, &other); c == 200 && other.You {
		t.Fatalf("stranger reads you %+v", other)
	}

	// limits saved with a tiny largest trade: the trades over it in the
	// report's last 14 days are the check's number
	var lr limitsResp
	if c := a.do("PUT", "/api/wallets/"+wl.Token+"/limits", map[string]any{"max_trade_sol": 0.0001, "max_pool_pct": 100, "daily_loss_sol": 100000, "max_impact_pct": 100}, &lr); c != 200 {
		t.Fatalf("save limits %d", c)
	}
	var lim struct {
		Range  struct{ To time.Time } `json:"range"`
		Breaks []struct {
			Signature string    `json:"signature"`
			At        time.Time `json:"at"`
		} `json:"breaks"`
	}
	a.get("/api/wallets/"+wl.Token+"/limits", &lim)
	to := lim.Range.To.UTC()
	since := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -13)
	over := map[string]bool{}
	for _, b := range lim.Breaks {
		if !b.At.Before(since) {
			over[b.Signature] = true
		}
	}
	a.get(path, &rr)
	if c := checkBy(rr.Checks, "limits"); !c.Known || c.Value == nil || int(*c.Value) != len(over) || c.Met != (len(over) == 0) {
		t.Fatalf("limits after %+v, over %d", c, len(over))
	}

	// a plan on a token still held counts
	var ex struct {
		Tokens []struct {
			Mint string `json:"mint"`
			Held bool   `json:"held"`
		} `json:"tokens"`
	}
	a.get("/api/wallets/"+wl.Token+"/exits", &ex)
	before := *checkBy(rr.Checks, "exits").Value
	for _, tk := range ex.Tokens {
		if !tk.Held {
			continue
		}
		if c := a.do("PUT", "/api/wallets/"+wl.Token+"/exits/"+tk.Mint, map[string]any{"steps": []exitStep{{2, "share", share(50)}}}, nil); c != 200 {
			t.Fatalf("plan %d", c)
		}
		rr = readyResp{}
		a.get(path, &rr)
		if c := checkBy(rr.Checks, "exits"); *c.Value != before+1 {
			t.Fatalf("exits %+v before %+v", c, before)
		}
		break
	}

	// the sample wallet: example limits and plans, in "this wallet" words
	if _, err := e.api.DB.Exec(context.Background(), `update wallets set demo = true, public = true where token = $1`, wl.Token); err != nil {
		t.Fatal(err)
	}
	rr = readyResp{}
	a.get(path, &rr)
	if !rr.Example || rr.You {
		t.Fatalf("sample %+v", rr)
	}
	if c := checkBy(rr.Checks, "limits"); !c.Known || !strings.Contains(c.Reason, "example limits") {
		t.Fatalf("sample limits %+v", c)
	}
	if c := checkBy(rr.Checks, "exits"); !c.Met {
		t.Fatalf("sample exits %+v", c)
	}
}
