package api

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/tare/internal/benchmark"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/swaps"
	"github.com/mide-clp/tare/internal/venues"
)

// LeftOutWords are the plain words for each left-out reason.
var LeftOutWords = map[string]string{
	"token_to_token": "it swapped one token straight for another, so there was no SOL or dollar price to compare",
	"pool_not_found": "GeckoTerminal does not list the pool it traded in",
	"no_benchmark":   "no other trade in its pool was close enough in time to compare with",
	"failed_tx":      "the trade failed on Solana, so nothing was swapped",
	"call_budget":    "it is still to check",
	"no_prices":      "prices for its pool were not available",
	"too_small":      "it was under 0.01 SOL, too small to measure",
	"no_sol_price":   "SOL's dollar price at the time of the trade was not available",
}

// SwapRow is one swap as the blotter shows it.
type SwapRow struct {
	ID        int64     `json:"id"`
	Signature string    `json:"signature"`
	At        time.Time `json:"at"`
	Slot      int64     `json:"slot"`
	Mint      string    `json:"mint"`
	Symbol    *string   `json:"symbol"`
	// App is the trading app this trade paid a fee to, nil for direct
	// or unknown: no fee to an app Tare knows.
	App         *string  `json:"app"`
	Side        string   `json:"side"`
	SizeSOL     *float64 `json:"size_sol"`
	SizeUSD     *float64 `json:"size_usd"`
	TokenAmount float64  `json:"token_amount"`
	Quote       string   `json:"quote"`
	PriceUnit   string   `json:"price_unit"`
	Venue       *string  `json:"venue"`
	Router      *string  `json:"router"`
	RouteLabel  *string  `json:"route_label"`
	SwapPrice   *float64 `json:"swap_price"`
	FairPrice   *float64 `json:"fair_price"`
	CostBps     *float64 `json:"cost_bps"`
	CostBpsLo   *float64 `json:"cost_bps_lo"`
	CostBpsHi   *float64 `json:"cost_bps_hi"`
	CostSOL     *float64 `json:"cost_sol"`
	CostUSD     *float64 `json:"cost_usd"`
	ImpactBps   *float64 `json:"impact_bps"`
	TimingBps   *float64 `json:"timing_bps"`
	FeesBps     *float64 `json:"fees_bps"`
	Joined      bool     `json:"impact_timing_joined"`
	Grade       *string  `json:"grade"`
	// Exact is how exact the trade's market price is in time: "second",
	// "minute", "hour" or "day"; nil when it has none.
	Exact         *string    `json:"price_exact"`
	Status        string     `json:"status"`
	LeftOutReason *string    `json:"left_out_reason"`
	LeftOutWords  *string    `json:"left_out_words"`
	EstimatedBps  *float64   `json:"estimated_bps"`
	PoolAddress   *string    `json:"-"`
	PoolSource    *string    `json:"-"`
	MultiPool     bool       `json:"-"`
	SolUSD        *float64   `json:"-"`
	InUSD         bool       `json:"-"`
	quoteMint     string     `json:"-"`
	quoteAmt      float64    `json:"-"`
	impactUSD     *float64   `json:"-"`
	timingUSD     *float64   `json:"-"`
	feesUSD       *float64   `json:"-"`
	notionalUSD   *float64   `json:"-"`
	computedAt    *time.Time `json:"-"`
	// exact fees from the chain, lamports (first leg of a transaction only)
	baseLam, prioLam, tipLam, paidLam int64
}

// market is the swap's price part (size, waiting, or the two together) in
// USD: its cost less its fees. Zero for a swap that is not priced.
func (x SwapRow) market() float64 {
	if !x.priced() {
		return 0
	}
	return f0(x.impactUSD) + f0(x.timingUSD)
}

// fullSOL is the swap's share of the full cost in SOL: its price part when
// priced, and its fees, tips and outside payments always.
func (x SwapRow) fullSOL() float64 {
	v := float64(x.baseLam+x.prioLam+x.tipLam+x.paidLam) / 1e9
	if p := x.solPrice(); p > 0 {
		v += x.market() / p
	}
	return v
}

// solPrice is the swap's SOL price in USD, 0 when unknown.
func (x SwapRow) solPrice() float64 {
	if x.SolUSD == nil || *x.SolUSD <= 0 {
		return 0
	}
	return *x.SolUSD
}

const swapCols = `s.id, s.signature, s.block_time, s.slot, s.mint, t.symbol, s.side,
	s.token_raw::float8 / power(10, s.token_decimals), s.quote_mint, s.quote_raw::float8 / power(10, s.quote_decimals),
	s.size_usd, s.venue, s.router, s.route_label, s.swap_price, b.arrival_price,
	b.total_bps, b.total_bps_lo, b.total_bps_hi, b.total_usd, b.impact_bps, b.timing_bps, b.fees_bps, coalesce(b.joined, false),
	b.grade, s.status, s.left_out_reason, s.estimated_bps, s.pool_address, s.pool_source, s.multi_pool,
	coalesce(b.sol_usd, (select u.price from sol_usd u where u.minute <= date_trunc('minute', s.block_time) order by u.minute desc limit 1)),
	coalesce(b.in_usd, false), b.impact_usd, b.timing_usd, b.explicit_usd, b.notional_usd, b.computed_at,
	s.fee_base, s.fee_priority, s.tip, s.front_end_fee,
	(select min(p.app) from payments p where p.wallet_id = s.wallet_id and p.signature = s.signature),
	case when b.grade in ('A', 'B', 'C') then b.price_exact end`

const swapFrom = ` from swaps s left join benchmarks b on b.swap_id = s.id left join tokens t on t.mint = s.mint `

func scanSwap(r scanner) (SwapRow, error) {
	var x SwapRow
	err := r.Scan(&x.ID, &x.Signature, &x.At, &x.Slot, &x.Mint, &x.Symbol, &x.Side, &x.TokenAmount, &x.quoteMint, &x.quoteAmt,
		&x.SizeUSD, &x.Venue, &x.Router, &x.RouteLabel, &x.SwapPrice, &x.FairPrice,
		&x.CostBps, &x.CostBpsLo, &x.CostBpsHi, &x.CostUSD, &x.ImpactBps, &x.TimingBps, &x.FeesBps, &x.Joined,
		&x.Grade, &x.Status, &x.LeftOutReason, &x.EstimatedBps, &x.PoolAddress, &x.PoolSource, &x.MultiPool,
		&x.SolUSD, &x.InUSD, &x.impactUSD, &x.timingUSD, &x.feesUSD, &x.notionalUSD, &x.computedAt,
		&x.baseLam, &x.prioLam, &x.tipLam, &x.paidLam, &x.App, &x.Exact)
	if err != nil {
		return x, err
	}
	x.finish()
	return x, nil
}

func isSOL(m string) bool { return m == swaps.WSOL }

// finish fills the derived fields: the quote's name, sizes and cost in SOL,
// the swap price in the unit it was compared in, and the left-out words.
func (x *SwapRow) finish() {
	x.Symbol = pipeline.CleanSymbolPtr(x.Symbol)
	if x.RouteLabel != nil {
		l := routeWords(*x.RouteLabel)
		x.RouteLabel = &l
	}
	if x.Venue != nil {
		v := exchangeWords(*x.Venue)
		x.Venue = &v
	}
	// A size part below zero means the split failed for this trade (stored
	// before the engine said so): its size and waiting parts become one.
	if !x.Joined && x.ImpactBps != nil && *x.ImpactBps < 0 {
		x.Joined = true
		v := *x.ImpactBps + f0(x.TimingBps)
		x.ImpactBps = &v
		z := 0.0
		x.TimingBps = &z
		if x.impactUSD != nil || x.timingUSD != nil {
			u := f0(x.impactUSD) + f0(x.timingUSD)
			x.impactUSD = &u
			x.timingUSD = &z
		}
	}
	switch {
	case isSOL(x.quoteMint):
		x.Quote = "SOL"
	case x.quoteMint == swaps.USDC:
		x.Quote = "USDC"
	case x.quoteMint == swaps.USDT:
		x.Quote = "USDT"
	default:
		x.Quote = "token"
	}
	x.PriceUnit = x.Quote
	sol := 0.0
	if x.SolUSD != nil && *x.SolUSD > 0 {
		sol = *x.SolUSD
	}
	if isSOL(x.quoteMint) {
		v := x.quoteAmt
		x.SizeSOL = &v
	} else if x.SizeUSD != nil && sol > 0 {
		v := *x.SizeUSD / sol
		x.SizeSOL = &v
	}
	if x.InUSD && x.SwapPrice != nil {
		q := 1.0
		if isSOL(x.quoteMint) {
			q = sol
		}
		if q > 0 {
			v := *x.SwapPrice * q
			x.SwapPrice = &v
			x.PriceUnit = "USD"
		}
	}
	if x.CostUSD != nil && sol > 0 {
		v := *x.CostUSD / sol
		x.CostSOL = &v
	}
	// With no dollar price for SOL at that time, a trade made for SOL still
	// has its cost in SOL: its share of the SOL traded.
	if x.CostSOL == nil && x.CostBps != nil && x.SizeSOL != nil && isSOL(x.quoteMint) {
		v := *x.SizeSOL * *x.CostBps / 1e4
		x.CostSOL = &v
	}
	if x.Grade != nil && *x.Grade == "none" {
		x.CostBps, x.CostBpsLo, x.CostBpsHi, x.CostUSD, x.CostSOL = nil, nil, nil, nil, nil
	}
	if x.LeftOutReason != nil {
		if w, ok := LeftOutWords[*x.LeftOutReason]; ok {
			x.LeftOutWords = &w
		}
	}
}

func (s *Server) swapRows(ctx context.Context, where string, args ...any) ([]SwapRow, error) {
	rows, err := s.DB.Query(ctx, `select `+swapCols+swapFrom+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SwapRow{}
	for rows.Next() {
		x, err := scanSwap(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// --- costs

type costTotals struct {
	Swaps     int      `json:"swaps"`
	Priced    int      `json:"priced"`
	LeftOut   int      `json:"left_out"`
	Pending   int      `json:"pending"`
	CostSOL   float64  `json:"cost_sol"`
	CostUSD   float64  `json:"cost_usd"`
	CostBps   *float64 `json:"cost_bps"`
	MedianBps *float64 `json:"median_bps"`
	VolumeSOL float64  `json:"volume_sol"`
	// PricedVolumeSOL is the SOL traded in the priced swaps only: the base the
	// cost and its percent are measured on ("from 61 of 151 trades").
	PricedVolumeSOL       float64  `json:"priced_volume_sol"`
	ImpactSOL             float64  `json:"impact_sol"`
	ImpactBps             *float64 `json:"impact_bps"`
	TimingSOL             float64  `json:"timing_sol"`
	TimingBps             *float64 `json:"timing_bps"`
	FeesSOL               float64  `json:"fees_sol"`
	FeesBps               *float64 `json:"fees_bps"`
	ImpactTimingJoinedSOL float64  `json:"impact_timing_joined_sol"`
	ImpactTimingJoinedBps *float64 `json:"impact_timing_joined_bps"`
	// The full cost: the fee lines, exact from the chain for every
	// trade read. FeesSOL is their sum; CostSOL adds the price parts and
	// failed transactions. CostBps is CostSOL over VolumeSOL.
	NetworkSOL float64 `json:"network_sol"`
	TipsSOL    float64 `json:"tips_sol"`
	AppFeesSOL float64 `json:"bot_sol"` // trading bot fees
	BotN       int     `json:"bot_n"`
	FailedSOL  float64 `json:"failed_sol"`
	FailedTxs  int     `json:"failed_n"`
	// PricedCostBps is the priced trades' own cost (price and their fees)
	// over what they traded.
	PricedCostBps *float64   `json:"priced_cost_bps"`
	Lines         []costLine `json:"lines"`
}

// costLine is one line of the full cost's breakdown, with where the money
// went.
type costLine struct {
	Key    string      `json:"key"` // impact, timing, joined, bot, tips, network, failed
	Source string      `json:"source"`
	SOL    float64     `json:"sol"`
	Bps    *float64    `json:"bps"` // of what was traded
	N      int         `json:"n"`   // trades or transactions behind the line
	Where  []whereItem `json:"where"`
}

type whereItem struct {
	Label string  `json:"label"`
	SOL   float64 `json:"sol"`
	N     int     `json:"n"`
}

type group struct {
	Key       string   `json:"key"`
	N         int      `json:"n"`
	Priced    int      `json:"priced"`
	VolumeSOL float64  `json:"volume_sol"`
	CostSOL   float64  `json:"cost_sol"`
	CostBps   *float64 `json:"cost_bps"`
	MedianBps *float64 `json:"median_bps"`
	Q1Bps     *float64 `json:"q1_bps"`
	Q3Bps     *float64 `json:"q3_bps"`
	bps       []float64
	notional  float64
	costUSD   float64
}

func bpsOf(usd, notional float64) *float64 {
	if notional <= 0 {
		return nil
	}
	v := usd / notional * 1e4
	return &v
}

func medianOf(v []float64) *float64 {
	if len(v) == 0 {
		return nil
	}
	m := benchmark.Median(v)
	return &m
}

// MinSpread is the fewest priced swaps that get a spread (q1 and q3).
const MinSpread = 4

// quartiles are the 25th and 75th percentiles (linear between the two
// nearest ranks), nil with fewer than MinSpread values.
func quartiles(v []float64) (q1, q3 *float64) {
	if len(v) < MinSpread {
		return nil, nil
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	at := func(p float64) *float64 {
		h := p * float64(len(s)-1)
		lo := int(math.Floor(h))
		x := s[lo]
		if lo+1 < len(s) {
			x += (h - float64(lo)) * (s[lo+1] - s[lo])
		}
		return &x
	}
	return at(0.25), at(0.75)
}

func f0(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// priced is a swap with a cost.
func (x SwapRow) priced() bool {
	return x.Status == "priced" && x.CostUSD != nil && x.SolUSD != nil && *x.SolUSD > 0 && x.notionalUSD != nil && *x.notionalUSD > 0
}

// noSOLPrice is a trade marked checked whose cost cannot be said: it was
// stored without SOL's dollar price, so its dollars are zero. It is counted
// as left out for that reason, never at zero and never dropped unsaid.
func (x SwapRow) noSOLPrice() bool { return x.Status == "priced" && !x.priced() }

// totals adds up the swaps (the full cost). The price parts (size,
// waiting, or the two joined) come from the priced swaps; the fees come
// from the chain for every swap read, priced or not: the network and
// priority fee, tips, and SOL paid to accounts outside the trade. The cost
// is their sum. split gives, by signature, the lamports of a swap's outside
// payments that are tips to a sending service (the rest are trading-app
// fees); nil counts them all as trading-app fees.
func totals(rows []SwapRow) costTotals { return totalsWith(rows, nil) }

func totalsWith(rows []SwapRow, split map[string]int64) costTotals {
	var t costTotals
	var notional, impUSD, timUSD, joinUSD, pricedUSD float64
	var all []float64
	for _, x := range rows {
		t.Swaps++
		switch x.Status {
		case "left_out":
			t.LeftOut++
		case "pending":
			t.Pending++
		}
		if x.noSOLPrice() {
			t.LeftOut++
		}
		if x.SizeSOL != nil {
			t.VolumeSOL += *x.SizeSOL
		}
		sol := x.solPrice()
		tipsOut := split[x.Signature]
		if tipsOut > x.paidLam {
			tipsOut = x.paidLam
		}
		net, tip, app := float64(x.baseLam+x.prioLam)/1e9, float64(x.tipLam+tipsOut)/1e9, float64(x.paidLam-tipsOut)/1e9
		t.NetworkSOL += net
		t.TipsSOL += tip
		t.AppFeesSOL += app
		t.CostUSD += (net + tip + app) * sol
		if !x.priced() {
			continue
		}
		t.Priced++
		if x.SizeSOL != nil {
			t.PricedVolumeSOL += *x.SizeSOL
		}
		notional += *x.notionalUSD
		pricedUSD += *x.CostUSD
		t.CostUSD += x.market()
		if x.Joined {
			j := f0(x.impactUSD) + f0(x.timingUSD)
			joinUSD += j
			t.ImpactTimingJoinedSOL += j / sol
		} else {
			impUSD += f0(x.impactUSD)
			timUSD += f0(x.timingUSD)
			t.ImpactSOL += f0(x.impactUSD) / sol
			t.TimingSOL += f0(x.timingUSD) / sol
		}
		all = append(all, *x.CostBps)
	}
	t.FeesSOL = t.NetworkSOL + t.TipsSOL + t.AppFeesSOL
	t.CostSOL = t.ImpactSOL + t.TimingSOL + t.ImpactTimingJoinedSOL + t.FeesSOL
	t.PricedCostBps = bpsOf(pricedUSD, notional)
	t.CostBps = solBps(t.CostSOL, t.VolumeSOL)
	t.ImpactBps = bpsOf(impUSD, notional)
	t.TimingBps = bpsOf(timUSD, notional)
	t.FeesBps = solBps(t.FeesSOL, t.VolumeSOL)
	t.ImpactTimingJoinedBps = bpsOf(joinUSD, notional)
	t.MedianBps = medianOf(all)
	return t
}

// solBps is part over whole in basis points, nil without a whole.
func solBps(part, whole float64) *float64 {
	if whole <= 0 {
		return nil
	}
	v := part / whole * 1e4
	return &v
}

// SizeBands are the by-size strip's bands in SOL.
var SizeBands = []struct {
	Label  string
	Lo, Hi float64
}{{"under 0.5 SOL", 0, 0.5}, {"0.5–2 SOL", 0.5, 2}, {"2–5 SOL", 2, 5}, {"5–20 SOL", 5, 20}, {"20 SOL and over", 20, math.Inf(1)}}

func groupBy(rows []SwapRow, key func(SwapRow) string) []group {
	m := map[string]*group{}
	var order []string
	for _, x := range rows {
		k := key(x)
		g := m[k]
		if g == nil {
			g = &group{Key: k}
			m[k] = g
			order = append(order, k)
		}
		g.N++
		if x.SizeSOL != nil {
			g.VolumeSOL += *x.SizeSOL
		}
		g.CostSOL += float64(x.baseLam+x.prioLam+x.tipLam+x.paidLam) / 1e9
		if x.priced() {
			g.Priced++
			g.CostSOL += x.market() / *x.SolUSD
			g.costUSD += *x.CostUSD
			g.notional += *x.notionalUSD
			g.bps = append(g.bps, *x.CostBps)
		}
	}
	out := make([]group, 0, len(order))
	for _, k := range order {
		g := m[k]
		g.CostBps = bpsOf(g.costUSD, g.notional)
		g.MedianBps = medianOf(g.bps)
		g.Q1Bps, g.Q3Bps = quartiles(g.bps)
		out = append(out, *g)
	}
	return out
}

func symbolOf(x SwapRow) string {
	if x.Symbol != nil && *x.Symbol != "" {
		return *x.Symbol
	}
	return x.Mint[:4] + "…" + x.Mint[len(x.Mint)-4:]
}

func venueOf(x SwapRow) string {
	if x.Venue != nil && *x.Venue != "" {
		return exchangeWords(*x.Venue)
	}
	return "Unknown venue"
}

func (s *Server) costs(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	rg := rangeOf(r, wl)
	cond, args := `where s.wallet_id = $1 and s.block_time between $2 and $3`, []any{wl.ID, rg.From, rg.To}
	if m := r.URL.Query().Get("mint"); m != "" {
		cond += ` and s.mint = $4`
		args = append(args, m)
	}
	rows, err := s.swapRows(r.Context(), cond+` order by s.block_time, s.id`, args...)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	t, err := s.fullTotals(r.Context(), wl.ID, rows, rg.From, rg.To, r.URL.Query().Get("mint") == "")
	if err != nil {
		s.dbFail(w, err)
		return
	}
	reasons := map[string]int{}
	grades := map[string]int{"A": 0, "B": 0, "C": 0, "none": 0}
	exact := map[string]int{"second": 0, "minute": 0, "hour": 0, "day": 0}
	var scatter []map[string]any
	var oldest *time.Time
	for _, x := range rows {
		if x.LeftOutReason != nil {
			reasons[*x.LeftOutReason]++
		} else if x.noSOLPrice() {
			reasons["no_sol_price"]++
		}
		// how exact the market price is, for the trades in the total only
		if x.Exact != nil && x.priced() {
			exact[*x.Exact]++
		}
		if x.Grade != nil && (x.priced() || x.Status == "left_out") {
			grades[*x.Grade]++
		} else if x.Status == "left_out" {
			grades["none"]++
		}
		if x.priced() {
			if oldest == nil || x.At.Before(*oldest) {
				at := x.At
				oldest = &at
			}
			if x.SizeSOL != nil {
				scatter = append(scatter, map[string]any{"signature": x.Signature, "size_sol": *x.SizeSOL, "cost_bps": *x.CostBps, "grade": x.Grade})
			}
		}
	}
	left := []map[string]any{}
	var rk []string
	for k := range reasons {
		rk = append(rk, k)
	}
	sort.Strings(rk)
	for _, k := range rk {
		left = append(left, map[string]any{"reason": k, "words": LeftOutWords[k], "count": reasons[k]})
	}
	bands := []map[string]any{}
	for _, b := range SizeBands {
		var in []SwapRow
		for _, x := range rows {
			if x.SizeSOL != nil && *x.SizeSOL >= b.Lo && *x.SizeSOL < b.Hi {
				in = append(in, x)
			}
		}
		bt := totals(in)
		var bps []float64
		for _, x := range in {
			if x.priced() {
				bps = append(bps, *x.CostBps)
			}
		}
		q1, q3 := quartiles(bps)
		hi := any(b.Hi)
		if math.IsInf(b.Hi, 1) {
			hi = nil
		}
		bands = append(bands, map[string]any{"band": b.Label, "lo": b.Lo, "hi": hi, "n": bt.Priced, "median_bps": bt.MedianBps,
			"q1_bps": q1, "q3_bps": q3, "cost_sol": bt.CostSOL})
	}
	var groups []group
	switch r.URL.Query().Get("group") {
	case "token":
		groups = groupBy(rows, symbolOf)
	case "venue":
		groups = groupBy(rows, venueOf)
	case "hour":
		// in the reader's time zone: tz is minutes east of UTC, as the browser knows it
		tz, _ := strconv.Atoi(r.URL.Query().Get("tz"))
		if tz < -14*60 || tz > 14*60 {
			tz = 0
		}
		loc := time.FixedZone("", tz*60)
		groups = groupBy(rows, func(x SwapRow) string { return fmt.Sprintf("%02d:00", x.At.In(loc).Hour()) })
		sort.Slice(groups, func(i, j int) bool { return groups[i].Key < groups[j].Key })
	}
	if groups != nil && r.URL.Query().Get("group") != "hour" {
		sort.SliceStable(groups, func(i, j int) bool { return groups[i].CostSOL > groups[j].CostSOL })
	}
	if scatter == nil {
		scatter = []map[string]any{}
	}
	var back any
	if oldest != nil {
		back = oldest.Format("2006-01-02")
	}
	// the period's one set of numbers (Profit and loss's): what was traded,
	// in all, is what was bought plus what was sold there
	var figs *Figures
	if r.URL.Query().Get("mint") == "" {
		if figs = s.figuresOf(r.Context(), wl, rg); figs != nil {
			t.VolumeSOL = figs.BoughtSOL + figs.SoldSOL
		}
	}
	ok(w, map[string]any{
		"wallet": wl, "range": s.shownRange(r.Context(), r, wl, rg), "priced_back_to": back, "totals": t, "left_out_by_reason": left, "figures": figs,
		"grades": grades, "exact": exact, "by_size": bands, "scatter": scatter, "groups": groups,
	})
}

// --- swaps list

var swapSorts = map[string]string{
	"time":     "s.block_time",
	"cost_bps": "b.total_bps",
	"cost_sol": "(b.total_usd / nullif(b.sol_usd, 0))",
	"size":     "s.size_usd",
}

func (s *Server) swaps(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	q := r.URL.Query()
	rg := rangeOf(r, wl)
	where := []string{"s.wallet_id = $1", "s.block_time between $2 and $3"}
	args := []any{wl.ID, rg.From, rg.To}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if g := q.Get("grade"); g != "" {
		add("b.grade = $%d", g)
	}
	if v := q.Get("venue"); v != "" {
		add("s.venue = $%d", v)
	}
	if v := q.Get("mint"); v != "" {
		add("s.mint = $%d", v)
	}
	if v := q.Get("status"); v != "" {
		add("s.status = $%d", v)
	}
	if v := q.Get("side"); v == "buy" || v == "sell" {
		add("s.side = $%d", v)
	}
	col, found := swapSorts[q.Get("sort")]
	if !found {
		col = swapSorts["time"]
	}
	dir := "desc"
	if q.Get("dir") == "asc" {
		dir = "asc"
	}
	cond := " where " + strings.Join(where, " and ")
	var total int
	if err := s.DB.QueryRow(r.Context(), `select count(*)`+swapFrom+cond, args...).Scan(&total); err != nil {
		s.dbFail(w, err)
		return
	}
	limit := intParam(r, "limit", 50, 1, 500)
	offset := intParam(r, "offset", 0, 0, 1<<30)
	rows, err := s.swapRows(r.Context(), cond+fmt.Sprintf(" order by %s %s nulls last, s.id %s limit %d offset %d", col, dir, dir, limit, offset), args...)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	ok(w, map[string]any{"rows": rows, "total": total})
}

// solMint is wrapped SOL, the mint the swaps table stores for a SOL quote.
const solMint = swaps.WSOL

// routeWords rewrites a route label stored in the older "Router → Exchange"
// form the way a user reads it: "Orca, through Jupiter", or the exchange
// alone when the app was not known.
func routeWords(l string) string {
	router, venue, ok := strings.Cut(l, " → ")
	if !ok {
		// "Orca · through Jupiter": the exchange, then the app
		return strings.Replace(exchangeWords(l), ", through ", " · through ", 1)
	}
	if router == venues.AnotherApp || router == "" {
		return exchangeWords(venue)
	}
	return exchangeWords(venue) + " · through " + router
}

// UnknownExchange names an exchange whose program is not in Tare's table.
const UnknownExchange = "an exchange Tare does not recognise"

// exchangeWords words the stored "unlabelled venue" for a reader.
func exchangeWords(l string) string {
	return strings.Replace(l, "unlabelled venue", UnknownExchange, 1)
}

// reasonWords rewrites how-sure reasons stored with the older grade letters.
func reasonWords(r string) string {
	for _, p := range [][2]string{
		{"Grade A: ", "Exact to the second: "}, {"Grade B: ", "Exact to the second: "}, {"Grade C: ", "Exact to the minute: "},
		{"Very sure: ", "Exact to the second: "}, {"Fairly sure: ", "Exact to the second: "}, {"Rough: the market price is known to the hour", "Exact to the hour: the market price is known to the hour"},
		{"Rough: the market price is known to the day", "Exact to the day: the market price is known to the day"}, {"Rough: ", "Exact to the minute: "},
		{" Fairly sure at most: the trade went through more than one pool.", " The trade went through more than one pool, so price impact and delay can't be split."},
		// copy-lint-ignore: the left side of each pair is an old stored word, rewritten here
		{"Left out: ", "Could not be checked: "}, {"Could not be priced: ", "Could not be checked: "}, {" Capped at B: the route crossed more than one pool.", " The trade went through more than one pool, so price impact and delay can't be split."},
		{"so impact and timing are one figure", "so size and waiting can't be told apart"},
		{"The fair price is the open of the 1-minute candle your swap fell in.", "so the market price is the price at the start of that minute."},
		{"so size and waiting can't be told apart", "so price impact and delay can't be split"}, {"so the fair price is", "so the market price is"},
		{" of your size", " of about your size"}, {"a trade ", "another trade "},
	} {
		r = strings.ReplaceAll(r, p[0], p[1])
	}
	return r
}
