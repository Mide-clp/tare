package api

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"strings"
	"time"

	"github.com/mide-clp/tare/internal/accounts"
	"github.com/mide-clp/tare/internal/benchmark"
	"github.com/mide-clp/tare/internal/cg"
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
		"note":        "From this pool's CoinGecko trades: each trade's price against the trades around it. Nothing is sent.",
		"data_source": "Data by CoinGecko API",
	}
	if v := s.poolVenue(ctx, d.Pool); v != "" {
		out["venue"] = v
	}
	// The pool's money in SOL, so Plan a trade can weigh a size's share
	// of the pool against Your limits (stored figures only, no call)
	if v := s.poolReserveSOL(ctx, d.Pool); v > 0 {
		out["pool_reserve_sol"] = v
	}
	if d.Partial {
		out["partial_words"] = "A busy pool: only its newest trades were read, not the full 24 hours."
	}
	m, err := planner.Fit(pts)
	if errors.Is(err, planner.ErrTooFew) {
		out["enough"] = false
		out["words"] = "Too few trades to estimate."
		if len(d.Trades) == 0 {
			out["words"] = "No recent trades to estimate from."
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
