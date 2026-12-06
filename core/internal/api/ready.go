package api

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/tare/internal/benchmark"
	"github.com/mide-clp/tare/internal/limits"
)

// Ready for bigger trades? Eight checks on a wallet's own record before
// it trades a bigger size, each in place or not yet, with what it needs,
// what the wallet has and the page that helps. It advises and blocks
// nothing: Tare cannot place trades, and every trade is signed in the
// person's own wallet. Every check is worked out from what Tare stored (the
// swaps and their checked costs, the limits, the exit plans and the
// transactions), so this page makes no CoinGecko or Solana call. A check
// that cannot be worked out reads not yet, with why; never in place.

// ReadySizes are the sizes, in SOL, the page asks about.
var ReadySizes = []float64{0.1, 0.2, 0.5, 1, 2, 5, 10, 20, 50}

// ReadyDefaultSize is the size asked about when none is given and the
// wallet has no trade to start from.
const ReadyDefaultSize = 1

// stepAbove is the first size the page offers above the wallet's own
// largest trade (never a size the user did not trade towards), or the largest size offered.
func stepAbove(largest float64) float64 {
	if largest <= 0 {
		return ReadyDefaultSize
	}
	for _, s := range ReadySizes {
		if s > largest*1.0001 {
			return s
		}
	}
	return ReadySizes[len(ReadySizes)-1]
}

// The thresholds the checks hold the record to.
const (
	readyHistoryDays = 30  // a month of trading history
	readyChecked     = 100 // trades with a market price
	readyUsualBps    = 150 // the typical trade's cost, under 1.5%
	readySizeBps     = 200 // trades near the size, under 2%
	readySizeMin     = 5   // fewest trades near the size to judge it from
	readyLimitDays   = 14  // no trade over a limit for this many days
)

// readyCheck is one check as the page shows it.
type readyCheck struct {
	N     int    `json:"n"`
	Key   string `json:"key"`
	Short string `json:"short"` // the block's name, the start of Name
	Name  string `json:"name"`  // what it takes, in full
	Met   bool   `json:"met"`
	// Known is false when the check could not be worked out; it then reads
	// not yet, never in place.
	Known  bool     `json:"known"`
	Has    string   `json:"has"`   // what the wallet has, in a few words with the number
	Value  *float64 `json:"value"` // that number, when there is one
	Needs  string   `json:"needs"` // what it needs, in a few words
	Reason string   `json:"reason"`
	Href   string   `json:"href"`   // the page that helps
	Action string   `json:"action"` // the button to it
}

// readyFacts is what the checks are worked out from, all read from storage.
type readyFacts struct {
	You  bool
	Size float64
	To   time.Time // the report's last day
	// First is the wallet's first trade Tare stored, nil with none.
	First *time.Time
	// Trades and Checked: the report's trades, and how many had a market price.
	Trades, Checked int
	// Typical is the checked trades' typical cost in basis points.
	Typical *float64
	// Near counts the checked trades from half to twice the size; NearBps is
	// their typical cost.
	Near    int
	NearBps *float64
	// Limits: whether any are set, and the trades
	// over one in the last readyLimitDays of the report.
	LimitsSet  bool
	LimitsOver int
	// Held counts the tokens still held; Planned those with a plan in force;
	// Unplanned names a few without one.
	Held, Planned int
	Unplanned     []string
	// NeedYou counts the unexpected moves not marked known that may cost the
	// wallet.
	NeedYou int
}

func f64(v float64) *float64 { return &v }

// sizeWords is a size in SOL as the page names it: "10 SOL", "0.5 SOL".
func sizeWords(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64) + " SOL"
}

// readyChecks works the eight checks out from the facts, in their order.
func readyChecks(f readyFacts) []readyCheck {
	subj, owner, holds := "This wallet", "this wallet’s", "this wallet holds"
	if f.You {
		subj, owner, holds = "You", "your", "you hold"
	}
	the := "this wallet"
	if f.You {
		the = "your wallet"
	}
	size := sizeWords(f.Size)
	out := make([]readyCheck, 0, 8)

	// 1. A month of trading history: the first trade stored to the report's
	// last day, counting both days.
	c := readyCheck{N: 1, Key: "history", Short: "A month of history", Name: "A month of trading history",
		Needs: "30 days", Href: "#/review", Action: "See the review"}
	if f.First == nil {
		c.Has = "no trades yet"
		c.Reason = "Tare has found no trade in " + the + " yet."
	} else {
		fu := f.First.UTC()
		a := time.Date(fu.Year(), fu.Month(), fu.Day(), 0, 0, 0, 0, time.UTC)
		b := time.Date(f.To.Year(), f.To.Month(), f.To.Day(), 0, 0, 0, 0, time.UTC)
		days := int(b.Sub(a).Hours()/24) + 1
		if days < 1 {
			days = 1
		}
		c.Known, c.Met, c.Value = true, days >= readyHistoryDays, f64(float64(days))
		c.Has = plural(days, "day")
		c.Reason = "The first trade Tare found is from " + f.First.UTC().Format("2 January 2006") + "."
	}
	out = append(out, c)

	// 2. 100 trades checked: trades over the report's dates with a market price.
	c = readyCheck{N: 2, Key: "checked", Short: "100 trades checked", Name: "At least 100 trades with a market price",
		Needs: "100 checked", Href: "#/costs", Action: "See what it cost", Known: true,
		Met: f.Checked >= readyChecked, Value: f64(float64(f.Checked)), Has: commas(f.Checked) + " checked"}
	c.Reason = "Tare checked " + commas(f.Checked) + " of " + owner + " " + plural(f.Trades, "trade") + " against the market price."
	if f.Trades == 0 {
		c.Reason = "Tare found no trades in the report’s dates."
	}
	out = append(out, c)

	// 3. Usual trades under 1.5%: the checked trades' typical cost.
	c = readyCheck{N: 3, Key: "usual", Short: "Usual trades under 1.5%", Name: "Your usual trades cost under 1.5%",
		Needs: "under 1.5%", Href: "#/costs", Action: "See what it cost"}
	if !f.You {
		c.Name = "Its usual trades cost under 1.5%"
	}
	if f.Typical == nil {
		c.Has = "not known"
		c.Reason = "No trade had a market price to check against, so Tare cannot say what a typical trade costs."
	} else {
		c.Known, c.Met, c.Value = true, *f.Typical < readyUsualBps, f64(*f.Typical/100)
		c.Has = pctAt(*f.Typical/100) + " typical"
		c.Reason = "A typical trade cost " + pctAt(*f.Typical/100) + " of what was traded, on " + plural(f.Checked, "checked trade") + "."
	}
	out = append(out, c)

	// 4. Trades of the size under 2%: the wallet's own checked trades from
	// half to twice the size. Nothing is estimated from the market here.
	c = readyCheck{N: 4, Key: "size", Short: size + " trades under 2%", Name: size + " trades cost under 2%",
		Needs: "under 2%", Href: "#/planner?size=" + strconv.FormatFloat(cheaper(f.Size), 'f', -1, 64), Action: "Plan a cheaper size"}
	lo, hi := sizeWords(f.Size/2), sizeWords(f.Size*2)
	switch {
	case f.Near == 0:
		c.Has = "no trades this size"
		c.Reason = subj + " made no checked trade from " + lo + " to " + hi + ", so Tare cannot say what this size costs."
	case f.Near < readySizeMin || f.NearBps == nil:
		c.Has = plural(f.Near, "trade") + ", too few"
		c.Reason = "Only " + plural(f.Near, "checked trade") + " from " + lo + " to " + hi + ". Tare needs " + strconv.Itoa(readySizeMin) + " to say what this size costs."
	default:
		v := *f.NearBps / 100
		c.Known, c.Met, c.Value = true, *f.NearBps < readySizeBps, f64(v)
		c.Has = pctAt(v) + " typical"
		c.Reason = "A typical trade from " + lo + " to " + hi + " cost " + pctAt(v) + ", on " + plural(f.Near, "checked trade") + "."
	}
	out = append(out, c)

	// 5. Near its estimate: a planned trade, made in the person's own wallet,
	// that landed near its estimate. Tare keeps no estimate per wallet, so
	// nothing links a plan to a later trade: never in place yet.
	c = readyCheck{N: 5, Key: "estimate", Short: "Near its estimate", Name: "Made one planned trade in your own wallet, and it landed near its estimate",
		Needs: "within 0.25%", Has: "none yet", Href: "#/planner", Action: "Plan a trade",
		Reason: "Plan a trade in Tare, then make it in your own wallet. Tare does not keep its estimates yet, so it cannot compare a trade with one."}
	if !f.You {
		c.Name = "Made one planned trade in its own wallet, and it landed near its estimate"
		c.Reason = "A trade planned in Tare, then made in this wallet, would count. Tare does not keep its estimates yet, so it cannot compare a trade with one."
	}
	out = append(out, c)

	// 6. Within your limits: no trade over a limit in the report's last 14 days.
	c = readyCheck{N: 6, Key: "limits", Short: "Within your limits", Name: "No trades over your limits for 14 days",
		Needs: "none in 14 days", Href: "#/limits", Action: "Review your limits"}
	if !f.You {
		c.Short, c.Name = "Within its limits", "No trades over its limits for 14 days"
	}
	switch {
	case !f.LimitsSet:
		c.Has = "no limits saved"
		c.Reason = "No limits are saved for " + the + " yet, so there is nothing to keep to."
		if f.You {
			c.Reason = "You have not saved limits for this wallet yet, so there is nothing to keep to."
		}
		c.Known = true
	default:
		c.Known, c.Met, c.Value = true, f.LimitsOver == 0, f64(float64(f.LimitsOver))
		c.Has = plural(f.LimitsOver, "trade") + " over"
		if f.LimitsOver == 0 {
			c.Has = "none over"
		}
		whose := owner + " limits"
		c.Reason = "Weighed against " + whose + ", from " + dayMon(f.To.AddDate(0, 0, -readyLimitDays+1)) + " to " + dayMon(f.To) + "."
	}
	out = append(out, c)

	// 7. Exit plans written: every token still held has a plan in force.
	c = readyCheck{N: 7, Key: "exits", Short: "Exit plans written", Name: "An exit plan for every token held",
		Needs: "every token held", Href: "#/exits", Action: "Write an exit plan", Known: true,
		Met: f.Planned >= f.Held, Value: f64(float64(f.Planned))}
	switch {
	case f.Held == 0:
		c.Has = "no tokens held"
		c.Reason = "Every token " + strings.ToLower(subj) + " bought is sold, so no plan is needed."
	default:
		c.Has = strconv.Itoa(f.Planned) + " of " + strconv.Itoa(f.Held)
		switch {
		case f.Planned >= f.Held:
			c.Reason = "Every token " + holds + " has a plan for when to sell."
		default:
			c.Reason = plural(f.Held-f.Planned, "token") + " still held " + hasHave(f.Held-f.Planned) + " no plan"
			if len(f.Unplanned) > 0 {
				c.Reason += ": " + strings.Join(f.Unplanned, ", ")
			}
			c.Reason += "."
		}
	}
	out = append(out, c)

	// 8. No moves left open: no unexpected move that needs action.
	c = readyCheck{N: 8, Key: "moves", Short: "No moves left open", Name: "No unexpected moves left open",
		Needs: "none open", Href: "#/moves?reach=review", Action: "See unexpected moves", Known: true,
		Met: f.NeedYou == 0, Value: f64(float64(f.NeedYou))}
	if f.NeedYou == 0 {
		c.Has = "none open"
		c.Reason = "No unexpected move in " + the + " needs a look."
	} else {
		c.Has = commas(f.NeedYou) + " open"
		c.Reason = plural(f.NeedYou, "unexpected move") + " may cost " + the + " and " + hasHave(f.NeedYou) + " not been marked as known."
	}
	out = append(out, c)
	return out
}

func hasHave(n int) string {
	if n == 1 {
		return "has"
	}
	return "have"
}

// cheaper is the next size down the page offers, or the smallest.
func cheaper(v float64) float64 {
	for i := len(ReadySizes) - 1; i >= 0; i-- {
		if ReadySizes[i] < v {
			return ReadySizes[i]
		}
	}
	return ReadySizes[0]
}

// readySize reads ?size=, one of ReadySizes; ok is false for anything else.
func readySize(r *http.Request) (float64, bool) {
	q := r.URL.Query().Get("size")
	if q == "" {
		return ReadyDefaultSize, true
	}
	v, err := strconv.ParseFloat(q, 64)
	if err != nil {
		return 0, false
	}
	for _, s := range ReadySizes {
		if s == v {
			return v, true
		}
	}
	return 0, false
}

// readyFactsOf reads the facts for a wallet over rg, from storage only.
func (s *Server) readyFactsOf(ctx context.Context, wl Wallet, rg Range, size float64, owner string) (readyFacts, error) {
	f := readyFacts{You: wl.Yours, Size: size, To: rg.To.UTC()}
	var first *time.Time
	if err := s.DB.QueryRow(ctx, `select min(block_time) from swaps where wallet_id = $1`, wl.ID).Scan(&first); err != nil {
		return f, err
	}
	f.First = first

	// checks 2 to 4: the report's trades and their checked costs
	rows, err := s.swapRows(ctx, `where s.wallet_id = $1 and s.block_time between $2 and $3 order by s.block_time, s.id`, wl.ID, rg.From, rg.To)
	if err != nil {
		return f, err
	}
	t := totals(rows)
	f.Trades, f.Checked, f.Typical = t.Swaps, t.Priced, t.MedianBps
	var near []float64
	for _, x := range rows {
		if x.priced() && x.SizeSOL != nil && *x.SizeSOL >= size/2 && *x.SizeSOL <= size*2 {
			near = append(near, *x.CostBps)
		}
	}
	f.Near = len(near)
	if len(near) > 0 {
		m := benchmark.Median(near)
		f.NearBps = &m
	}

	// check 6: the limits in force, weighed as Your limits weighs them,
	// counting the trades over one in the last days
	set, saved := limits.Example(), false
	cur, err := limits.Current(ctx, s.DB, wl.ID, owner)
	if err != nil {
		return f, err
	}
	if cur != nil {
		set, saved = cur.Set, true
	}
	f.LimitsSet = saved
	if saved {
		trades, err := s.limitTrades(ctx, wl, rg)
		if err != nil {
			return f, err
		}
		closes, err := s.limitCloses(ctx, wl, rg, false)
		if err != nil {
			return f, err
		}
		_, breaks := limits.Read(set, trades, closes)
		day := time.Date(f.To.Year(), f.To.Month(), f.To.Day(), 0, 0, 0, 0, time.UTC)
		since := day.AddDate(0, 0, -readyLimitDays+1)
		over := map[string]bool{}
		for _, b := range breaks {
			if !b.At.Before(since) && !b.At.After(rg.To) {
				over[b.Signature] = true
			}
		}
		f.LimitsOver = len(over)
	}

	// check 7: the tokens still held, and those with a plan in force
	toks, err := s.exitTokensOf(ctx, wl, "", false)
	if err != nil {
		return f, err
	}
	sort.SliceStable(toks, func(i, j int) bool { return toks[i].last.After(toks[j].last) })
	for _, x := range toks {
		if !x.Held {
			continue
		}
		f.Held++
		if x.Plan != nil {
			f.Planned++
		} else if len(f.Unplanned) < 3 {
			name := x.Symbol
			if name == "" {
				name = x.Mint[:4] + "…" + x.Mint[len(x.Mint)-4:]
			}
			f.Unplanned = append(f.Unplanned, name)
		}
	}

	// check 8: unexpected moves over every transaction read
	mv, err := s.movesOf(ctx, wl, rg, true)
	if err != nil {
		return f, err
	}
	f.NeedYou = mv.NeedYou
	return f, nil
}

// ready is GET /api/wallets/{id}/ready?size=10 (and from, to as on costs).
func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	size, sized := readySize(r)
	if !sized {
		fail(w, http.StatusBadRequest, "bad_size", "Choose a size of 0.1, 0.2, 0.5, 1, 2, 5, 10, 20 or 50 SOL.")
		return
	}
	rg := rangeOf(r, wl)
	if r.URL.Query().Get("size") == "" {
		rows, err := s.swapRows(r.Context(), `where s.wallet_id = $1 and s.block_time between $2 and $3 order by s.block_time, s.id`, wl.ID, rg.From, rg.To)
		if err != nil {
			s.dbFail(w, err)
			return
		}
		largest := 0.0
		for _, x := range rows {
			if x.SizeSOL != nil && *x.SizeSOL > largest {
				largest = *x.SizeSOL
			}
		}
		size = stepAbove(largest)
	}
	f, err := s.readyFactsOf(r.Context(), wl, rg, size, limitsOwner(r))
	if err != nil {
		s.dbFail(w, err)
		return
	}
	checks := readyChecks(f)
	met := 0
	for _, c := range checks {
		if c.Met {
			met++
		}
	}
	ok(w, map[string]any{
		"range": s.shownRange(r.Context(), r, wl, rg), "size_sol": size, "sizes": ReadySizes, "checks": checks, "met": met, "total": len(checks),
		"ready": met == len(checks), "you": f.You,
		"note": "Every check is worked out from what Tare stored: the swaps and their checked costs, the limits, the exit plans and the transactions. " +
			"A check that cannot be worked out reads met false and known false. Size trades are the wallet's own checked trades from half to twice the size. " +
			"Limits count trades over one from the report's last " + strconv.Itoa(readyLimitDays) + " days, counting the last. Nothing is blocked.",
	})
}
