package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mide-clp/tare/internal/accounts"
	"github.com/mide-clp/tare/internal/benchmark"
	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/jupiter"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/planner"
)

// Plans one owner may ask for (each can cost CoinGecko calls on the shared key).
var (
	VisitorPlanLimits = []accounts.Limit{{Kind: "plan_hour", N: 20, Window: time.Hour}}
	UserPlanLimits    = []accounts.Limit{{Kind: "plan_hour", N: 60, Window: time.Hour}}
	IPPlanLimits      = []accounts.Limit{{Kind: "plan_day", N: 200, Window: 24 * time.Hour}}
)

// planRetryWords says when the planner may be asked again.
func planRetryWords(time.Duration) string { return LimitWords }

// dexNames are CoinGecko's exchange ids as the screens name them.
var dexNames = map[string]string{
	"pump-fun": "pump.fun", "pumpswap": "PumpSwap", "orca": "Orca",
	"raydium": "Raydium", "raydium-clmm": "Raydium CLMM", "raydium-cp": "Raydium CPMM", "raydium-launchlab": "Raydium LaunchLab",
	"meteora": "Meteora", "meteora-dlmm": "Meteora DLMM", "meteora-damm-v2": "Meteora DAMM v2", "meteora-dbc": "Meteora DBC",
}

// dexName names a CoinGecko exchange id: a known name, or the id in words.
func dexName(id string) string {
	if n, found := dexNames[id]; found {
		return n
	}
	n := strings.ReplaceAll(strings.TrimSpace(id), "-", " ")
	if n == "" {
		return ""
	}
	return strings.ToUpper(n[:1]) + n[1:]
}

// poolVenue is the exchange of a pool already read from CoinGecko, or "".
func (s *Server) poolVenue(ctx context.Context, pool string) string {
	var dex *string
	if err := s.DB.QueryRow(ctx, `select dex from pools where address = $1`, pool).Scan(&dex); err != nil || dex == nil {
		return ""
	}
	return dexName(*dex)
}

// poolReserveSOL is a pool's money in SOL: its size as CoinGecko last gave
// it, over the latest SOL price Tare holds; 0 when either is not stored.
func (s *Server) poolReserveSOL(ctx context.Context, pool string) float64 {
	var res, sol *float64
	_ = s.DB.QueryRow(ctx, `select (select reserve_usd from pools where address = $1),
		(select price from sol_usd order by minute desc limit 1)`, pool).Scan(&res, &sol)
	if res != nil && sol != nil && *res > 0 && *sol > 0 {
		return *res / *sol
	}
	return 0
}

// planCost is the planner's estimate for one trade from the pool's recent
// trades: the cost in one go and spread over three. Nothing is counted
// against an allowance here; the caller decides that.
func (s *Server) planCost(ctx context.Context, mint string, side benchmark.Side, sizeSOL float64) (costSOL, splitSOL float64, err error) {
	if s.Engine == nil {
		return 0, 0, errors.New("no engine")
	}
	d, err := s.Engine.PlanTrades(ctx, mint)
	if err != nil {
		return 0, 0, err
	}
	m, err := planner.Fit(planner.Costs(d.Trades, side))
	if err != nil {
		return 0, 0, err
	}
	return sizeSOL * m.At(sizeSOL).CostBps / 1e4, sizeSOL * m.At(sizeSOL/3).CostBps / 1e4, nil
}

// AllBeyondWords is said once, instead of a table, when every size shown is
// bigger than any recent trade in the pool.
const AllBeyondWords = "This pool had too few recent trades to estimate any size."

// tokenName is a token's symbol as CoinGecko gives it, or "this token".
func (s *Server) tokenName(ctx context.Context, mint string) string {
	if sym := s.symbolFor(ctx, mint); sym != "" {
		return sym
	}
	return "this token"
}

// symbolFor is the symbol Tare holds for a token: the one stored with it, else
// the token's side of a stored pool's name ("JUP / SOL"); "" when neither.
func (s *Server) symbolFor(ctx context.Context, mint string) string {
	var sym string
	_ = s.DB.QueryRow(ctx, `select coalesce(
		(select nullif(trim(symbol), '') from tokens where mint = $1),
		(select trim(split_part(name, ' / ', 1)) from pools where base_mint = $1 and name like '% / %' order by volume_24h_usd desc nulls last limit 1),
		'')`, mint).Scan(&sym)
	sym = html.UnescapeString(strings.TrimSpace(sym))
	if sym == "" || len([]rune(sym)) > 12 {
		return ""
	}
	return sym
}

// MaxPlanSOL is the largest size the planner takes.
const MaxPlanSOL = 100000

// planEstimate is the size planner: POST /api/plan/estimate
// {"mint": "...", "side": "buy"|"sell", "size_sol": 5}. Nothing is sent.
func (s *Server) planEstimate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	who := whoOf(r)
	var body struct {
		Mint    string  `json:"mint"`
		Side    string  `json:"side"`
		SizeSOL float64 `json:"size_sol"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, "bad_body", "Send the token, side and size as JSON.")
		return
	}
	mint, err := pipeline.CleanAddress(body.Mint)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_mint", "That is not a token address.")
		return
	}
	side := benchmark.Side(body.Side)
	if side != benchmark.Buy && side != benchmark.Sell {
		fail(w, http.StatusBadRequest, "bad_side", "Choose buy or sell.")
		return
	}
	if !(body.SizeSOL > 0 && body.SizeSOL <= MaxPlanSOL) {
		fail(w, http.StatusBadRequest, "bad_size", "Choose a size above 0 and up to 100,000 SOL.")
		return
	}
	limits := VisitorPlanLimits
	if who.SignedIn() {
		limits = UserPlanLimits
	}
	good, after, err := s.Accounts.Take(ctx, who.Owner(), limits...)
	if err == nil && good {
		good, after, err = s.Accounts.Take(ctx, "ip:"+who.IPHash, IPPlanLimits...)
	}
	if err != nil {
		s.dbFail(w, err)
		return
	}
	if !good {
		send(w, http.StatusTooManyRequests, map[string]any{"error": planRetryWords(after), "code": "rate_limited",
			"retry_after_s": int(after.Seconds()) + 1, "signed_in": who.SignedIn()})
		return
	}
	d, err := s.Engine.PlanTrades(ctx, mint)
	switch {
	case errors.Is(err, pipeline.ErrNoSOLPool):
		fail(w, http.StatusNotFound, "no_pool", "Tare cannot estimate "+s.tokenName(ctx, mint)+": it has no pool that trades it against SOL.")
		return
	case errors.Is(err, cg.ErrNoAnalyst):
		fail(w, http.StatusServiceUnavailable, "no_analyst", "Plan a trade is not available just now. Try again later.")
		return
	case s.ceilingWait(w, err):
		return
	case err != nil:
		fail(w, http.StatusBadGateway, "source", "Tare could not get prices just now. Try again later.")
		return
	}
	sideTrades := 0
	for _, t := range d.Trades {
		if t.Side == side {
			sideTrades++
		}
	}
	pts := planner.Costs(d.Trades, side)
	out := map[string]any{
		"mint": mint, "symbol": s.symbolFor(ctx, mint), "side": side, "size_sol": body.SizeSOL, "pool": d.Pool,
		"window_from": d.From, "window_to": d.To, "trades_read": len(d.Trades), "side_trades": sideTrades,
		"partial": d.Partial, "pages": d.Pages,
		"note":        "From this pool's trades on GeckoTerminal: each trade's price against the trades around it. Nothing is sent.",
		"data_source": dataCredit,
	}
	if v := s.poolVenue(ctx, d.Pool); v != "" {
		out["venue"] = v
	}
	// The pool's money in SOL, so Plan a trade can weigh a size's share
	// of the pool against Your limits (stored figures only, no call). A
	// drained pool (under planner.MinReserveSOL) is not weighed: x times y
	// on nothing reads 100% for any size.
	reserve := s.poolReserveSOL(ctx, d.Pool)
	if reserve > 0 && !planner.Usable(reserve) {
		reserve = 0
		out["pool_empty_words"] = "The largest pool that trades it against SOL is nearly empty."
	}
	if reserve > 0 {
		out["pool_reserve_sol"] = reserve
	}
	if d.Partial {
		out["partial_words"] = "A busy pool: only its newest trades were read, not the full 24 hours."
	}
	// Use the pool's recent trades where they reach. Past them, use the pool's size.
	// Thus a pool with money in it always has an estimate.
	// This estimate is for the largest single pool only. It is the second line.
	// The headline is Jupiter's quote across all pools (addJupiter).
	m, _ := planner.Fit(pts)
	m = planner.WithPool(m, reserve, MaxPlanSOL)
	poolPct := -1.0
	if len(m.Bands) > 0 {
		poolPct = m.At(body.SizeSOL).CostBps / 100
	}
	s.addJupiter(ctx, out, mint, side, body.SizeSOL, poolPct, d.Pool, true)
	if reserve > 0 {
		out["pool_estimate"] = map[string]any{"reserve_sol": reserve, "impact_pct": planner.PoolImpact(reserve, body.SizeSOL),
			"under_1pct_sol": planner.LargestUnder(reserve, 1), "under_5pct_sol": planner.LargestUnder(reserve, 5)}
	}
	if w := tooBigWords(out, reserve, body.SizeSOL); w != "" {
		out["too_big_words"] = w
	}
	switch {
	case m.PoolFrom > 0 && m.PoolFrom <= planner.MinPoolSize && d.Partial:
		// a busy pool read in part: one sentence, not two that disagree
		delete(out, "partial_words")
		out["pool_words"] = "Only this busy pool's newest trades were read, so the estimate comes from the pool's size."
	case m.PoolFrom > 0 && m.PoolFrom <= planner.MinPoolSize:
		out["pool_words"] = "Too few recent trades in this pool, so the estimate comes from the pool's size."
	case m.PoolFrom > 0:
		out["pool_words"] = fmt.Sprintf("Past %s SOL, bigger than any recent trade, the estimate comes from the pool's size.", solWords(m.PoolFrom))
		out["pool_from_sol"] = m.PoolFrom
	}
	if len(m.Bands) == 0 {
		out["enough"] = false
		out["words"] = "No estimate: this pool's size is not known and it had too few recent trades."
		if w, empty := out["pool_empty_words"].(string); empty {
			out["words"] = "No estimate: " + strings.ToLower(w[:1]) + w[1:]
		}
		out["trades"] = m.Trades
		ok(w, out)
		return
	}
	est := m.At(body.SizeSOL)
	sizes := []planner.Estimate{}
	for _, f := range []float64{0.25, 0.5, 1, 2, 4} {
		sizes = append(sizes, m.At(body.SizeSOL*f))
	}
	// the same size in 3 smaller trades: each has less price impact
	each := m.At(body.SizeSOL / 3)
	out["cost_sol"] = body.SizeSOL * est.CostBps / 1e4
	out["split"] = map[string]any{"trades": 3, "size_sol_each": body.SizeSOL / 3, "cost_bps": each.CostBps,
		"cost_sol": body.SizeSOL * each.CostBps / 1e4, "saves_sol": body.SizeSOL * (est.CostBps - each.CostBps) / 1e4,
		"note": "Spread over a few minutes, so each trade meets a settled pool."}
	out["enough"] = true
	out["trades"] = m.Trades
	out["estimate"] = est
	out["sizes"] = sizes
	out["curve"] = m.Curve(body.SizeSOL, 20)
	out["bands"] = m.Bands
	out["max_sol"] = m.MaxSOL
	// every size on the page past the largest recent trade: no estimate
	// worth a table, only that the pool is too thin
	if m.AllBeyond(body.SizeSOL*0.25, body.SizeSOL*0.5, body.SizeSOL, body.SizeSOL*2, body.SizeSOL*4) {
		out["all_beyond"] = true
		out["all_beyond_words"] = AllBeyondWords
	}
	if est.Beyond {
		out["beyond_words"] = "Bigger than any recent trade in this pool, so the real cost is likely higher than this."
	}
	ok(w, out)
}

// planRoute is Jupiter's route and price impact alone, for a size the page
// reads off a plan it already has: no CoinGecko call and no plan spent.
func (s *Server) planRoute(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	mint, err := pipeline.CleanAddress(q.Get("mint"))
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_mint", "That is not a token address.")
		return
	}
	side := benchmark.Side(q.Get("side"))
	if side != benchmark.Buy && side != benchmark.Sell {
		fail(w, http.StatusBadRequest, "bad_side", "Choose buy or sell.")
		return
	}
	size, _ := strconv.ParseFloat(q.Get("size_sol"), 64)
	if !(size > 0 && size <= MaxPlanSOL) {
		fail(w, http.StatusBadRequest, "bad_size", "Choose a size above 0 and up to 100,000 SOL.")
		return
	}
	out := map[string]any{"mint": mint, "side": side, "size_sol": size}
	// the largest pool's own estimate for this size, from the plan the page
	// already has, so the reason for a gap can be given; -1 when none
	poolPct := -1.0
	if v, err := strconv.ParseFloat(q.Get("pool_pct"), 64); err == nil && v >= 0 {
		poolPct = v
	}
	s.addJupiter(r.Context(), out, mint, side, size, poolPct, q.Get("pool"), false)
	ok(w, out)
}

// tooBigWords says that a size is too big when it moves the price over 5%.
// It uses Jupiter's quote across all pools.
// With no quote, it uses the largest single pool and says so.
func tooBigWords(out map[string]any, reserve, size float64) string {
	if j, found := out["jupiter"].(map[string]any); found {
		impact, _ := j["impact_pct"].(float64)
		l, have := out["jupiter_largest"].(jupiter.Largest)
		if impact <= 5 || !have {
			return ""
		}
		return fmt.Sprintf("Too big for one trade: about %s price impact, even across all pools. The largest trade under 1%% is %s, under 5%% %s.",
			pctWords(impact), largestWords(l.Under1, l.Below1, l.More1), largestWords(l.Under5, l.Below5, l.More5))
	}
	if reserve <= 0 {
		return ""
	}
	impact := planner.PoolImpact(reserve, size)
	if impact <= 5 {
		return ""
	}
	return fmt.Sprintf("Too big for the largest single pool: about %s price impact. The largest trade under 1%% is %s SOL, under 5%% %s SOL.",
		pctWords(impact), solWords(planner.LargestUnder(reserve, 1)), solWords(planner.LargestUnder(reserve, 5)))
}

// largestWords gives the largest size under a price impact, for example "about 12 SOL".
// It gives "more than 2,500 SOL" when no size tested reaches the impact.
// It gives "under 0.05 SOL" when the smallest size tested is over.
func largestWords(under, below float64, more bool) string {
	if under > 0 && more {
		return "more than " + solWords(under) + " SOL"
	}
	if under > 0 {
		return "about " + solWords(under) + " SOL"
	}
	if below > 0 {
		return "under " + solWords(below) + " SOL"
	}
	return "not known"
}

// addJupiter adds Jupiter's quote for the trade across all pools.
// The price impact is measured against a small trade at the same moment.
// It also adds the same size as 3 smaller trades.
// With search, it adds the largest sizes under 1% and 5%.
// With no quote, it adds the reason.
// poolPct is the largest single pool's estimate (-1: none), and pool is its address.
// When the two estimates differ by much, gap_words says why.
func (s *Server) addJupiter(ctx context.Context, out map[string]any, mint string, side benchmark.Side, sizeSOL, poolPct float64, pool string, search bool) {
	if s.Jupiter == nil {
		return
	}
	jctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	sell := side == benchmark.Sell
	q, err := s.Jupiter.Impact(jctx, mint, sell, sizeSOL)
	switch {
	case errors.Is(err, jupiter.ErrNoRoute):
		out["jupiter_words"] = "Jupiter found no way to make this trade, so this estimate is from the largest single pool alone."
		return
	case err != nil:
		out["jupiter_words"] = "Jupiter did not answer just now, so this estimate is from the largest single pool alone."
		return
	}
	j := map[string]any{"impact_pct": q.ImpactPct, "cost_sol": sizeSOL * q.ImpactPct / 100, "venues": q.Venues, "pools": q.Pools, "at": q.At}
	if each, err := s.Jupiter.Impact(jctx, mint, sell, sizeSOL/3); err == nil {
		j["split"] = map[string]any{"trades": 3, "size_sol_each": sizeSOL / 3, "impact_pct": each.ImpactPct,
			"cost_sol": sizeSOL * each.ImpactPct / 100, "saves_sol": sizeSOL * (q.ImpactPct - each.ImpactPct) / 100}
	}
	out["jupiter"] = j
	if poolPct >= 0 {
		multi := len(q.Pools) > 1 || (len(q.Pools) == 1 && q.Pools[0] != pool)
		if w := planner.GapWords(q.ImpactPct, poolPct, multi); w != "" {
			out["gap_words"] = w
		}
	}
	if search {
		sctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		if l, err := s.Jupiter.Largest(sctx, mint, sell, sizeSOL, q.ImpactPct); err == nil {
			out["jupiter_largest"] = l
		}
	}
}

// solWords is a size in SOL as the page writes it: "0.25", "12", "1,250".
func solWords(v float64) string {
	switch {
	case v >= 1000:
		n := int64(math.Round(v))
		return fmt.Sprintf("%d,%03d", n/1000, n%1000)
	case v >= 10:
		return fmt.Sprintf("%.0f", v)
	case v >= 1:
		return fmt.Sprintf("%.1f", v)
	default:
		return fmt.Sprintf("%.2f", v)
	}
}
