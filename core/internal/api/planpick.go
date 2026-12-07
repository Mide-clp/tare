package api

import (
	"context"
	"errors"
	"math"
	"net/http"
	"sort"
	"strconv"

	"github.com/mide-clp/tare/internal/benchmark"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/planner"
)

// LiveVolumeTimes is how many times a trade's size a SOL pool must have
// traded in its last 24 hours (as CoinGecko last gave it) for Tare to offer a
// plan of that trade when no recent trades of the pool are at hand.
const LiveVolumeTimes = 20

// PlanPickScan bounds how many of a wallet's costliest trades are tried.
const PlanPickScan = 40

// planPick answers GET /api/wallets/{id}/plan-pick (from, to, day as on
// costs): the costliest priced trade in the period that Plan a trade can
// estimate, and which of the wallet's tokens it can estimate at all. Nothing
// here calls CoinGecko: plans read in the last few minutes are fitted; otherwise a SOL pool with enough 24-hour volume is taken as a
// yes. "pick" is null when no trade can be estimated, and the button that
// opens a plan is then not shown.
func (s *Server) planPick(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	ctx := r.Context()
	rg := rangeOf(r, wl)
	rows, err := s.swapRows(ctx, `where s.wallet_id = $1 and s.block_time between $2 and $3 order by s.block_time, s.id`, wl.ID, rg.From, rg.To)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	var priced []SwapRow
	for _, x := range rows {
		if x.priced() && x.SizeSOL != nil && *x.SizeSOL > 0 && x.CostSOL != nil {
			priced = append(priced, x)
		}
	}
	sort.SliceStable(priced, func(i, j int) bool { return *priced[i].CostSOL > *priced[j].CostSOL })
	pr := planReader{s: s, hints: map[string]pipeline.PlanHint{}, fits: map[string]*planner.Model{}}
	var pick map[string]any
	can := map[string]bool{}
	var order []string
	for i, x := range priced {
		if _, seen := can[x.Mint]; !seen {
			can[x.Mint] = false
			order = append(order, x.Mint)
		}
		if i >= PlanPickScan || (pick != nil && can[x.Mint]) {
			continue
		}
		size := roundSig(*x.SizeSOL, 2)
		yes, err := pr.ready(ctx, x.Mint, benchmark.Side(x.Side), size, x.SizeUSD)
		if err != nil {
			s.dbFail(w, err)
			return
		}
		if !yes {
			continue
		}
		can[x.Mint] = true
		if pick == nil {
			pick = map[string]any{"mint": x.Mint, "symbol": x.Symbol, "side": x.Side, "size_sol": size,
				"cost_sol": *x.CostSOL, "signature": x.Signature}
		}
	}
	tokens := []map[string]any{}
	for _, m := range order {
		tokens = append(tokens, map[string]any{"mint": m, "can_plan": can[m]})
	}
	// the wallet's usual buy in the period: the size the page opens on
	var buys []float64
	for _, x := range rows {
		if x.Side == "buy" && x.SizeSOL != nil && *x.SizeSOL > 0 {
			buys = append(buys, *x.SizeSOL)
		}
	}
	median := 0.0
	if n := len(buys); n > 0 {
		sort.Float64s(buys)
		median = buys[n/2]
		if n%2 == 0 {
			median = (buys[n/2-1] + buys[n/2]) / 2
		}
		median = roundSig(median, 2)
	}
	ok(w, map[string]any{"range": rg, "pick": pick, "tokens": tokens, "median_buy_sol": median})
}

// planReader answers whether a trade can be estimated, reading each token
// and side once.
type planReader struct {
	s     *Server
	hints map[string]pipeline.PlanHint
	fits  map[string]*planner.Model // nil: too few trades
}

func (p *planReader) ready(ctx context.Context, mint string, side benchmark.Side, size float64, sizeUSD *float64) (bool, error) {
	if p.s.Engine == nil {
		return false, nil
	}
	h, seen := p.hints[mint]
	if !seen {
		var err error
		if h, err = p.s.Engine.PlanKnown(ctx, mint); err != nil {
			return false, err
		}
		p.hints[mint] = h
	}
	if h.Data == nil {
		// live, nothing read lately: a SOL pool whose day's volume is many
		// times this trade
		if !h.SOLPool || h.Volume24hUSD <= 0 {
			return false, nil
		}
		return sizeUSD == nil || h.Volume24hUSD >= LiveVolumeTimes**sizeUSD, nil
	}
	k := mint + "|" + string(side)
	m, seen := p.fits[k]
	if !seen {
		fit, err := planner.Fit(planner.Costs(h.Data.Trades, side))
		if err != nil && !errors.Is(err, planner.ErrTooFew) {
			return false, err
		}
		if err == nil {
			m = &fit
		}
		p.fits[k] = m
	}
	// the trade's own size must be within the pool's recent trades
	return m != nil && !m.AllBeyond(size), nil
}

// roundSig rounds v to n significant figures, as the screens write a size.
func roundSig(v float64, n int) float64 {
	if v == 0 {
		return 0
	}
	f, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', n, 64), 64)
	if math.IsNaN(f) {
		return v
	}
	return f
}
