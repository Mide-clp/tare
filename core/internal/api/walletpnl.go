package api

import (
	"context"
	"fmt"
	"math"
	"math/big"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/pnl"
	"github.com/mide-clp/tare/internal/solana/decode"
	"github.com/mide-clp/tare/internal/sources"
	"github.com/mide-clp/tare/internal/swaps"
)

// pnlToken is one token's row: the calculation's figures with its name.
type pnlToken struct {
	*pnl.Token
	Symbol *string `json:"symbol"`
	Name   *string `json:"name"`
	// The token's logo (GeckoTerminal's image, "" or nil when none) and
	// CoinGecko's coin id when CoinGecko lists it.
	ImageURL *string `json:"image_url"`
	CoinID   *string `json:"coin_id"`
	// Trading cost of its checked trades in the period, how many were
	// checked, and its first and last trade in the period.
	CostSOL float64    `json:"cost_sol"`
	Priced  int        `json:"priced"`
	FirstAt *time.Time `json:"first_at"`
	LastAt  *time.Time `json:"last_at"`
	// CameFrom says where a token of unknown cost came from; nil for the others.
	CameFrom *cameFrom `json:"came_from,omitempty"`
}

// cameFrom is where a token of unknown cost came from: transfers in (Sent of
// them, from Senders addresses, the latest from Sender in short), trades for
// another token (ForToken), or sales of more than Tare saw arrive (Before:
// it came before the history Tare read). Airdrop: its first transfer in
// also gave it to 3 or more other wallets; First is when that was.
type cameFrom struct {
	Sent     int        `json:"sent"`
	Senders  int        `json:"senders"`
	Sender   string     `json:"sender,omitempty"`
	ForToken int        `json:"for_token"`
	Before   bool       `json:"before"`
	Airdrop  bool       `json:"airdrop"`
	First    *time.Time `json:"first_at,omitempty"`
}

// airdropOthers: a transfer in that also gave the token to this many other
// wallets is an airdrop.
const airdropOthers = 3

// othersCredited counts the other wallets whose balance of mint rose in the
// stored transaction raw.
func othersCredited(raw []byte, owner, mint string) int {
	tx, err := decode.ParseNotification(raw)
	if err != nil {
		return 0
	}
	amt := func(bs []decode.TokenBalance) map[int]*big.Int {
		m := map[int]*big.Int{}
		for _, b := range bs {
			if b.Mint == mint && b.Owner != owner {
				if v, ok := new(big.Int).SetString(b.UITokenAmount.Amount, 10); ok {
					m[b.AccountIndex] = v
				}
			}
		}
		return m
	}
	pre, post := amt(tx.Meta.PreTokenBalances), amt(tx.Meta.PostTokenBalances)
	n := 0
	for i, v := range post {
		was := pre[i]
		if was == nil {
			was = new(big.Int)
		}
		if v.Cmp(was) > 0 {
			n++
		}
	}
	return n
}

// cameFromOf reads where mint came from, for a token of unknown cost.
func (s *Server) cameFromOf(ctx context.Context, wl Wallet, t *pnl.Token, to time.Time) *cameFrom {
	c := &cameFrom{ForToken: t.Swapped + t.Unsplit, Before: t.SoldUnseen}
	var sig *string
	_ = s.DB.QueryRow(ctx, `select count(*)::int, count(distinct counterparty_hash)::int,
			(select signature from ledger where wallet_id = $1 and mint = $2 and kind = 'transfer_in' and at <= $3 order by at desc limit 1)
		from ledger where wallet_id = $1 and mint = $2 and kind = 'transfer_in' and at <= $3`, wl.ID, t.Mint, to).Scan(&c.Sent, &c.Senders, &sig)
	if c.Sent > 0 {
		// the first arrival: when, and whether it went to many wallets at once
		var raw []byte
		var at time.Time
		if err := s.DB.QueryRow(ctx, `select l.at, t.raw from ledger l join txs t on t.wallet_id = l.wallet_id and t.signature = l.signature
			where l.wallet_id = $1 and l.mint = $2 and l.kind = 'transfer_in' and l.at <= $3 order by l.at limit 1`, wl.ID, t.Mint, to).Scan(&at, &raw); err == nil {
			c.First = &at
			c.Airdrop = othersCredited(raw, wl.Address, t.Mint) >= airdropOthers
		}
	}
	if sig != nil && s.Engine != nil {
		// the sender is not stored: it is read again from the stored transaction
		var raw []byte
		if err := s.DB.QueryRow(ctx, `select raw from txs where wallet_id = $1 and signature = $2`, wl.ID, *sig).Scan(&raw); err == nil {
			if f, err := swaps.Derive(raw, wl.Address, s.Engine.Labels); err == nil {
				for _, en := range f.Entries {
					if en.Kind == swaps.KindTransferIn && en.Mint == t.Mint && en.Counterparty != "" {
						c.Sender = pipeline.Short(en.Counterparty)
						break
					}
				}
			}
		}
	}
	return c
}

// walletPnL is GET /api/wallets/{id}/pnl: the wallet's trading profit and
// loss for the period (from, to), at average cost per token, realised and
// unrealised, per token and by day. Every trade and token transfer of the
// report is replayed, so a token bought before the period carries its cost
// in. Tokens sent to the wallet are reported apart.
func (s *Server) walletPnL(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	ctx := r.Context()
	rg := rangeOf(r, wl)

	// prices now: refreshed in the background when older than an hour, so
	// the page answers at once with the last prices and asks again after
	marking := s.markHeld(ctx, wl.ID)
	bk, err := s.book(ctx, wl, rg)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	res, solNow, markedAt := bk.Res, bk.SOLNow, bk.MarkedAt
	// every trade of the period is in the result: how many, and how many of
	// them Tare could not check the cost of, by reason (they still count here)
	counted := map[string]any{"trades": 0, "not_checked": []map[string]any{}}
	if cr, err := s.DB.Query(ctx, `select left_out_reason, count(*)::int from swaps where wallet_id = $1 and block_time between $2 and $3
		group by 1 order by 2 desc, 1`, wl.ID, rg.From, rg.To); err == nil {
		n := 0
		var out []map[string]any
		for cr.Next() {
			var why *string
			var k int
			if cr.Scan(&why, &k) != nil {
				continue
			}
			n += k
			if why != nil {
				out = append(out, map[string]any{"reason": *why, "count": k, "words": LeftOutWords[*why]})
			}
		}
		cr.Close()
		counted["trades"] = n
		if out != nil {
			counted["not_checked"] = out
		}
	}
	// each token's trading cost, first and last trade in the period: the
	// same rows What it cost reads
	type span struct {
		cost        float64
		priced      int
		first, last *time.Time
	}
	spans := map[string]*span{}
	if sr, err := s.swapRows(ctx, `where s.wallet_id = $1 and s.block_time between $2 and $3 order by s.block_time, s.id`, wl.ID, rg.From, rg.To); err == nil {
		for _, x := range sr {
			sp := spans[x.Mint]
			if sp == nil {
				sp = &span{}
				spans[x.Mint] = sp
			}
			sp.cost += x.fullSOL()
			if x.priced() {
				sp.priced++
			}
			at := x.At
			if sp.first == nil || at.Before(*sp.first) {
				sp.first = &at
			}
			if sp.last == nil || at.After(*sp.last) {
				sp.last = &at
			}
		}
	}
	s.tokenInfo(wl.ID)
	toks := make([]pnlToken, 0, len(res.Tokens))
	for _, t := range res.Tokens {
		var sym, name, img, coin *string
		_ = s.DB.QueryRow(ctx, `select symbol, name, nullif(image_url, ''), nullif(coin_id, '') from tokens where mint = $1`, t.Mint).Scan(&sym, &name, &img, &coin)
		pt := pnlToken{Token: t, Symbol: pipeline.CleanSymbolPtr(sym), Name: pipeline.CleanSymbolPtr(name), ImageURL: img, CoinID: coin}
		if sp := spans[t.Mint]; sp != nil {
			pt.CostSOL, pt.Priced, pt.FirstAt, pt.LastAt = round9(sp.cost), sp.priced, sp.first, sp.last
		}
		if t.ReceivedSoldSOL > 1e-9 || t.ReceivedQty > 1e-12 {
			pt.CameFrom = s.cameFromOf(ctx, wl, t, rg.To)
		}
		toks = append(toks, pt)
	}
	// the first transaction in the history Tare read for this wallet, not counting older buys read for one token
	var historyFrom *time.Time
	_ = s.DB.QueryRow(ctx, `select min(t.block_time) from txs t where t.wallet_id = $1
		and not exists (select 1 from token_sigs k where k.wallet_id = t.wallet_id and k.signature = t.signature)`, wl.ID).Scan(&historyFrom)
	older := s.olderBuys(ctx, wl, res)
	var winRate *float64
	if n := res.Wins + res.Losses; n > 0 {
		v := math.Round(float64(res.Wins)/float64(n)*1000) / 10
		winRate = &v
	}
	ok(w, map[string]any{
		"wallet": wl, "range": s.shownRange(ctx, r, wl, rg),
		"totals": map[string]any{"realised_sol": res.Realised, "unrealised_sol": res.Unrealised, "total_sol": res.Total,
			"realised_usd": res.RealUSD, "unrealised_usd": res.UnrealUSD, "total_usd": res.TotalUSD,
			"fees_sol": res.FeesSOL, "bought_sol": res.BoughtSOL, "sold_sol": res.SoldSOL, "trades": res.Trades,
			"tokens": len(res.Tokens), "wins": res.Wins, "losses": res.Losses, "win_rate_pct": winRate, "no_price": res.NoPrice,
			"held_cost_sol": res.HeldCostSOL, "held_value_sol": res.HeldValueSOL, "fallback_n": res.FallbackN, "fallback_sol": res.FallbackSOL,
			"received_sold_sol": res.ReceivedSoldSOL, "swapped": res.Swapped, "unsplit": res.Unsplit,
			"cost_in_sol": res.CostInSOL, "cost_out_sol": res.CostOutSOL,
			"earlier_sol": res.EarlierSOL, "earlier_n": res.EarlierN, "first_cost_sol": res.FirstCostSOL,
			"first_total_sol": bk.FirstTotal, "first_total_usd": bk.FirstTotalUSD},
		"counted": counted,
		"figures": bk.figures(),
		"tokens":  toks, "by_day": res.Days, "priced_at": markedAt, "sol_usd_now": solNow, "pricing_now": marking,
		"history_from": historyFrom, "older_buys": older, "opening": s.openings(wl, bk),
		"words": "Average cost per token. On sales: what sells in the period got, less the average cost of the units sold and the fees and tips of the period's trades. " +
			"On what is held: tokens bought and still held, at the price now, less their cost. A price now counts only from pools with real money in them; a token with no reliable price counts at a quote to sell it, else Jupiter's price or its last pool trade, never more than its pools could pay now. " +
			"A token held when the dates began counts at its value at the close of their first day. That is its top pool's close, else its last close before it, if the pool traded again later, else zero. " +
			"Tokens sent to the wallet are apart: what they sold for is not trading profit.",
	})
}

// olderKick keeps one older-buys pass a wallet at a time.
var olderKick sync.Map

// olderBuys is the progress of reading older buys for the period's tokens
// sold beyond what arrived (Tokens of them, Reading while any is still
// being listed or read). A token not asked yet starts its read, in the
// background.
func (s *Server) olderBuys(ctx context.Context, wl Wallet, res pnl.Result) map[string]any {
	var mints []string
	for _, t := range res.Tokens {
		if t.SoldUnseen {
			mints = append(mints, t.Mint)
		}
	}
	out := map[string]any{"tokens": len(mints), "reading": false}
	if len(mints) == 0 {
		return out
	}
	// asked: tokens listed under the current rule (or listing now); waiting:
	// tokens whose older buys are not all read yet
	var asked, waiting int
	if err := s.DB.QueryRow(ctx, `select count(*) filter (where h.listed_at is null or h.listed_at >= $3)::int, count(*) filter (where h.listed_at is null or (h.queued > 0 and (w.status in ('queued', 'reading', 'pricing')
			or exists (select 1 from token_sigs k join sig_queue q on q.wallet_id = k.wallet_id and q.signature = k.signature where k.wallet_id = h.wallet_id and k.mint = h.mint))))::int
		from token_history h join wallets w on w.id = h.wallet_id where h.wallet_id = $1 and h.mint = any($2)`, wl.ID, mints, pipeline.TokenHistorySince).Scan(&asked, &waiting); err != nil {
		s.logf("older buys for wallet %d: %v", wl.ID, err)
	}
	if asked < len(mints) && s.Engine != nil && (wl.Status == "ready" || wl.Status == "pricing") && wl.ResumeAt == nil {
		if _, busy := olderKick.LoadOrStore(wl.ID, true); !busy {
			go func(id int64) {
				defer olderKick.Delete(id)
				bctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
				defer cancel()
				if _, err := s.Engine.OlderBuys(bctx, id); err != nil {
					s.logf("older buys for wallet %d: %v", id, err)
				}
			}(wl.ID)
		}
		waiting += len(mints) - asked
	}
	// the page says which: reading now, stopped and taken up again at a time,
	// or stopped with no time set (the report failed: it is asked for again)
	out["reading_n"] = waiting
	switch {
	case waiting == 0:
	case wl.Status == "error":
		out["stopped"] = true
	case wl.ResumeAt != nil:
		out["stopped"], out["resume_at"] = true, wl.ResumeAt
	default:
		out["reading"] = true
	}
	return out
}

// walletBook is the one reckoning of a report's trades over a period: every
// page that prints what was bought, sold, paid in fees or made reads it.
type walletBook struct {
	Res      pnl.Result
	SOLNow   float64
	MarkedAt *time.Time
	// OpenDay is the day whose close values what is held at the start (nil
	// for the whole history); FirstTotal the result with those tokens at what
	// they first cost instead, when any has a value then.
	OpenDay       *time.Time
	FirstTotal    *float64
	FirstTotalUSD *float64
}

// Figures are the period's one set of numbers: what every page shows as
// bought, sold, fees and result.
type Figures struct {
	Trades     int     `json:"trades"`
	BoughtSOL  float64 `json:"bought_sol"`
	SoldSOL    float64 `json:"sold_sol"`
	FeesSOL    float64 `json:"fees_sol"`
	Realised   float64 `json:"realised_sol"`
	Unrealised float64 `json:"unrealised_sol"`
	Total      float64 `json:"total_sol"`
	TotalUSD   float64 `json:"total_usd"`
	// ReceivedSoldSOL is what tokens of unknown cost sold for: in SoldSOL,
	// never in the result.
	ReceivedSoldSOL float64 `json:"received_sold_sol"`
	NoPrice         int     `json:"no_price"`
	// HeldCostSOL and HeldValueSOL: what is still held, its cost and its
	// value now; FallbackN held tokens with no reliable price are in it at
	// FallbackSOL (what they could be sold for: see heldFallbacks).
	HeldCostSOL  float64 `json:"held_cost_sol"`
	HeldValueSOL float64 `json:"held_value_sol"`
	FallbackN    int     `json:"fallback_n"`
	FallbackSOL  float64 `json:"fallback_sol"`
	// CostInSOL: what tokens bought before the dates cost, for what was sold
	// or held in them. CostOutSOL: cost that left with tokens sent away or
	// traded for another token. With them the Bridge adds up to Total.
	CostInSOL  float64 `json:"cost_in_sol"`
	CostOutSOL float64 `json:"cost_out_sol"`
	// EarlierSOL is the part of Total on the EarlierN tokens held when the dates began.
	EarlierSOL float64 `json:"earlier_sol"`
	EarlierN   int     `json:"earlier_n"`
	// Those tokens count at their value when the dates began (CostInSOL);
	// OpenWaiting of them have none yet and count at what they first cost.
	// FirstCostSOL is what they first cost, and FirstTotal the result counted
	// that way (nil when no token has a value at the start).
	FirstCostSOL  float64  `json:"first_cost_sol"`
	OpenWaiting   int      `json:"open_waiting"`
	FirstTotal    *float64 `json:"first_total_sol"`
	FirstTotalUSD *float64 `json:"first_total_usd"`
	Bridge        []Step   `json:"bridge"`
	Words         string   `json:"words"`
}

// Step is one line of the bridge from what was sold to the result: Key,
// the signed amount in SOL, and Cents, that amount in hundredths as printed,
// so the printed lines add up to the printed result.
type Step struct {
	Key   string  `json:"key"`
	SOL   float64 `json:"sol"`
	Cents int64   `json:"cents"`
}

// bridge is the steps from sold to the result. The four main ones always
// show; the others only when they are 0.005 SOL or more. Cents are rounded
// so they sum to the rounded result, the largest remainders moving first.
func (f Figures) bridge() []Step {
	all := []Step{{Key: "sold", SOL: f.SoldSOL}, {Key: "unknown", SOL: -f.ReceivedSoldSOL}, {Key: "bought", SOL: -f.BoughtSOL},
		{Key: "fees", SOL: -f.FeesSOL}, {Key: "earlier", SOL: -f.CostInSOL}, {Key: "away", SOL: f.CostOutSOL},
		{Key: "held", SOL: f.HeldValueSOL}}
	var out []Step
	for _, s := range all {
		if s.Key == "sold" || s.Key == "bought" || s.Key == "fees" || s.Key == "held" || math.Abs(s.SOL) >= 5e-3 {
			out = append(out, s)
		}
	}
	return fitCents(out, f.Total)
}

// fitCents rounds each step to hundredths so they sum to total rounded.
func fitCents(steps []Step, total float64) []Step {
	want := int64(math.Round(total * 100))
	var sum int64
	for i := range steps {
		steps[i].Cents = int64(math.Round(steps[i].SOL * 100))
		sum += steps[i].Cents
	}
	gap := want - sum
	if gap == 0 || int(math.Abs(float64(gap))) > len(steps) {
		return steps
	}
	idx := make([]int, len(steps))
	for i := range idx {
		idx[i] = i
	}
	// a step rounded against the gap moves first, the small lines before the
	// ones printed elsewhere on the page, then the one rounded furthest
	off := func(i int) float64 { return (steps[i].SOL*100 - float64(steps[i].Cents)) * float64(gap) }
	rank := map[string]int{"away": 0, "earlier": 1, "unknown": 2, "fees": 3, "held": 4, "sold": 5, "bought": 6}
	sort.SliceStable(idx, func(a, b int) bool {
		x, y := idx[a], idx[b]
		if (off(x) > 0) != (off(y) > 0) {
			return off(x) > 0
		}
		if rank[steps[x].Key] != rank[steps[y].Key] {
			return rank[steps[x].Key] < rank[steps[y].Key]
		}
		return off(x) > off(y)
	})
	unit := int64(1)
	if gap < 0 {
		unit = -1
	}
	for k := 0; gap != 0; k++ {
		steps[idx[k]].Cents += unit
		gap -= unit
	}
	return steps
}

// FiguresWords says what the figures are, once, for every page.
const FiguresWords = "Every trade of the period, at average cost per token. Bought and sold: the SOL paid and received (a trade in dollars at SOL's price then). " +
	"The result: on sales, what they got less the average cost of what was sold and the fees; on what is still held, its value now less its cost, at a reliable price, else Jupiter's quote to sell it, else its last pool trade, else zero. " +
	"A token held when the dates began counts at its value at the close of their first day, not at what it first cost. So the result is only what was made or lost in the dates. " +
	"Tokens whose cost Tare does not know (sent to the wallet, or bought before the history read) are in sold, never in the result."

func (b *walletBook) figures() Figures {
	r := b.Res
	return Figures{Trades: r.Trades, BoughtSOL: r.BoughtSOL, SoldSOL: r.SoldSOL, FeesSOL: r.FeesSOL, Realised: r.Realised, Unrealised: r.Unrealised,
		Total: r.Total, TotalUSD: r.TotalUSD, ReceivedSoldSOL: r.ReceivedSoldSOL, NoPrice: r.NoPrice,
		HeldCostSOL: r.HeldCostSOL, HeldValueSOL: r.HeldValueSOL, FallbackN: r.FallbackN, FallbackSOL: r.FallbackSOL,
		CostInSOL: r.CostInSOL, CostOutSOL: r.CostOutSOL, EarlierSOL: r.EarlierSOL, EarlierN: r.EarlierN,
		FirstCostSOL: r.FirstCostSOL, OpenWaiting: r.OpenWaiting, FirstTotal: b.FirstTotal, FirstTotalUSD: b.FirstTotalUSD, Words: FiguresWords}.withBridge()
}

func (f Figures) withBridge() Figures {
	f.Bridge = f.bridge()
	return f
}

// figuresOf is the report's figures for the period, nil when they cannot be read.
func (s *Server) figuresOf(ctx context.Context, wl Wallet, rg Range) *Figures {
	b, err := s.book(ctx, wl, rg)
	if err != nil {
		return nil
	}
	f := b.figures()
	return &f
}

// book replays every trade and token transfer of the report up to the
// period's end and reckons the period: the one function every total reads.
func (s *Server) book(ctx context.Context, wl Wallet, rg Range) (*walletBook, error) {
	var events []pnl.Event
	rows, err := s.DB.Query(ctx, `select s.block_time, s.mint, s.side, s.token_raw::float8 / power(10, s.token_decimals),
		s.quote_mint, s.quote_raw::float8 / power(10, s.quote_decimals),
		(s.fee_base + s.fee_priority + s.tip + s.front_end_fee)::float8 / 1e9,
		coalesce(b.sol_usd,
			(select u.price from sol_usd u where u.minute between s.block_time - interval '1 day' and s.block_time order by u.minute desc limit 1),
			(select c.close from cg_candles c where c.pool_address = $3 and c.currency = 'usd' and c.timeframe in ('hour', 'day') and c.close > 0
				and c.ts between s.block_time - interval '1 day' and s.block_time order by c.ts desc limit 1), 0),
		s.signature, coalesce(s.left_out_reason = 'token_to_token' and (s.tx_quote_raw is null or s.quote_raw = 0), false)
		from swaps s left join benchmarks b on b.swap_id = s.id
		where s.wallet_id = $1 and s.block_time <= $2`, wl.ID, rg.To, s.Engine.Cfg.SOLUSDPool)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var e pnl.Event
		var quote string
		var q float64
		if err := rows.Scan(&e.At, &e.Mint, &e.Kind, &e.Qty, &quote, &q, &e.Fees, &e.SOLUSD, &e.Sig, &e.Shared); err != nil {
			rows.Close()
			return nil, err
		}
		switch {
		// a trade for another token is stored with no SOL side: its value is not known
		case quote == swaps.WSOL && q > 0:
			e.SOL = &q
		case (quote == swaps.USDC || quote == swaps.USDT) && q > 0 && e.SOLUSD > 0:
			v := q / e.SOLUSD
			e.SOL = &v
		}
		events = append(events, e)
	}
	rows.Close()
	rows, err = s.DB.Query(ctx, `select at, mint, kind, abs(amount_raw)::float8 / power(10, decimals) from ledger
		where wallet_id = $1 and mint <> '' and kind in ('transfer_in', 'transfer_out') and at <= $2`, wl.ID, rg.To)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var e pnl.Event
		var kind string
		if err := rows.Scan(&e.At, &e.Mint, &kind, &e.Qty); err != nil {
			rows.Close()
			return nil, err
		}
		e.Kind = map[string]string{"transfer_in": "in", "transfer_out": "out"}[kind]
		events = append(events, e)
	}
	rows.Close()

	// prices now: each held token's dollar price over SOL's, with the money
	// in its pools (a price read before that was kept has none: not reliable)
	var solNow float64
	_ = s.DB.QueryRow(ctx, `select price from sol_usd order by minute desc limit 1`).Scan(&solNow)
	marks := map[string]pnl.Mark{}
	var markedAt *time.Time
	if solNow > 0 {
		rows, err = s.DB.Query(ctx, `select mint, coalesce(mark_usd, 0), coalesce(reserve_usd, 0), marked_at, coalesce(fallback_sol, 0), coalesce(fallback_by, '')
			from positions where wallet_id = $1 and (mark_usd > 0 or fallback_by is not null)`, wl.ID)
		if err == nil {
			for rows.Next() {
				var m, by string
				var v, rsv, fb float64
				var at *time.Time
				if rows.Scan(&m, &v, &rsv, &at, &fb, &by) == nil {
					marks[m] = pnl.Mark{SOL: v / solNow, ReserveUSD: rsv, FallbackSOL: fb, FallbackBy: by}
					if at != nil && (markedAt == nil || at.After(*markedAt)) {
						markedAt = at
					}
				}
			}
			rows.Close()
		}
	}

	// a token held when the period began counts at its value then (kept per
	// token and day: see Engine.Opening); one not valued yet, at what it first cost
	bk := &walletBook{SOLNow: solNow, MarkedAt: markedAt}
	var open map[string]float64
	if day, ok := openDay(rg); ok {
		bk.OpenDay = &day
		open = map[string]float64{}
		if rows, err := s.DB.Query(ctx, `select mint, price_sol from opening_prices where day = $1`, day); err == nil {
			for rows.Next() {
				var m string
				var p float64
				if rows.Scan(&m, &p) == nil {
					open[m] = p
				}
			}
			rows.Close()
		}
	}
	bk.Res = pnl.ComputeOpen(append([]pnl.Event(nil), events...), rg.From, rg.To, marks, open, solNow)
	if bk.Res.OpenN > 0 {
		first := pnl.ComputeMarks(events, rg.From, rg.To, marks, solNow)
		bk.FirstTotal, bk.FirstTotalUSD = &first.Total, &first.TotalUSD
	}
	return bk, nil
}

// openDay is the day whose close values what is held when the period
// begins; none for the whole history (nothing is held before it).
func openDay(rg Range) (time.Time, bool) {
	if rg.From.Before(time.Date(2009, 1, 1, 0, 0, 0, 0, time.UTC)) {
		return time.Time{}, false
	}
	return rg.From.UTC().Truncate(24 * time.Hour), true
}

// openKick keeps one pass reading values at the start a wallet at a time;
// openStop holds, per wallet, when a pass that met the day's call limit goes on.
var openKick, openStop sync.Map

// openings is the progress of valuing the tokens held when the period
// began: Waiting of them have no value then yet and count at what they
// first cost. A pass reads them in the background; one stopped by the
// day's call limit goes on at the next day, and the page says when.
func (s *Server) openings(wl Wallet, bk *walletBook) map[string]any {
	res := bk.Res
	out := map[string]any{"tokens": res.OpenN + res.OpenWaiting, "waiting": res.OpenWaiting}
	if bk.OpenDay != nil {
		out["day"] = bk.OpenDay.Format("2006-01-02")
	}
	if res.OpenWaiting == 0 || bk.OpenDay == nil {
		return out
	}
	day := *bk.OpenDay
	now := time.Now().UTC()
	tomorrow := now.Truncate(24 * time.Hour).Add(24 * time.Hour)
	if !day.Before(now.Truncate(24 * time.Hour)) {
		// the day has not closed yet
		out["resume_at"] = tomorrow
		return out
	}
	if v, ok := openStop.Load(wl.ID); ok && now.Before(v.(time.Time)) {
		out["resume_at"] = v.(time.Time)
		return out
	}
	out["reading"] = true
	if s.Engine == nil {
		return out
	}
	var mints []string
	for _, t := range res.Tokens {
		if t.OpenQty > 1e-12 && !t.Opened {
			mints = append(mints, t.Mint)
		}
	}
	if _, busy := openKick.LoadOrStore(wl.ID, true); busy {
		return out
	}
	go func(id int64) {
		defer openKick.Delete(id)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		for _, m := range mints {
			if err := s.Engine.Opening(ctx, m, day); err != nil {
				s.logf("value at the start of %s for wallet %d: %v", pipeline.Short(m), id, err)
				if sources.Stopped(err) {
					openStop.Store(id, tomorrow)
				}
				return
			}
		}
	}(wl.ID)
	return out
}

// markHeld refreshes the prices now of a wallet's held tokens in the
// background, one refresh a wallet at a time. It reports whether one runs.
func (s *Server) markHeld(ctx context.Context, id int64) bool {
	if _, busy := s.marking.LoadOrStore(id, true); busy {
		return true
	}
	stale, err := s.Engine.HeldStale(ctx, id, time.Hour)
	var due bool
	if err == nil {
		// a held token without a reliable price is priced another way, hourly too
		err = s.DB.QueryRow(ctx, `select exists (select 1 from positions where wallet_id = $1 and qty_raw > 0
			and (fallback_at is null or fallback_at < now() - interval '1 hour'))`, id).Scan(&due)
	}
	if err != nil || (!stale && !due) {
		s.marking.Delete(id)
		return false
	}
	go func() {
		defer s.marking.Delete(id)
		mctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		if stale {
			if err := s.Engine.MarkHeld(mctx, id, time.Hour); err != nil {
				s.logf("prices now for wallet %d: %v", id, err)
				return
			}
		}
		if err := s.heldFallbacks(mctx, id); err != nil {
			s.logf("held values for wallet %d: %v", id, err)
		}
	}()
	return true
}

// tokenInfo reads the logos of a wallet's tokens in the background, at most
// every 10 minutes a wallet.
func (s *Server) tokenInfo(id int64) {
	if s.Engine == nil || s.Engine.CG == nil {
		return
	}
	now := time.Now()
	if v, seen := s.infoAt.Load(id); seen && now.Sub(v.(time.Time)) < 10*time.Minute {
		return
	}
	s.infoAt.Store(id, now)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := s.Engine.TokenInfo(ctx, id); err != nil {
			s.logf("token logos for wallet %d: %v", id, err)
		}
	}()
}

// cents prints hundredths as "863.90", without a sign.
func cents(c int64) string {
	if c < 0 {
		c = -c
	}
	return fmt.Sprintf("%d.%02d", c/100, c%100)
}

// signedCents prints hundredths with a true minus below zero.
func signedCents(c int64) string {
	if c < 0 {
		return "\u2212" + cents(c)
	}
	return cents(c)
}

// steps is the bridge, worked out when the figures came without it.
func (f Figures) steps() map[string]int64 {
	b := f.Bridge
	if b == nil {
		b = f.bridge()
	}
	m := map[string]int64{}
	for _, s := range b {
		m[s.Key] = s.Cents
	}
	return m
}

// SumLine is the bridge in short, result first, for the one line under the
// share card's figure; a cut at its end loses only small parts:
// "−34.74 SOL = sold 817.48 − paid 863.90 − fees 7.03 + held now 17.01 + 1.70 sent away".
// Sold here is what tokens of known cost sold for.
func (f Figures) SumLine() string {
	m := f.steps()
	tot := int64(math.Round(f.Total * 100))
	out := signedCents(tot) + " SOL = sold " + cents(m["sold"]+m["unknown"]) + " \u2212 paid " + cents(m["bought"]) + " \u2212 fees " + cents(m["fees"])
	if c, ok := m["earlier"]; ok {
		out += " \u2212 held at the start " + cents(c)
	}
	out += " + held now " + cents(m["held"])
	if c, ok := m["away"]; ok {
		out += " + " + cents(c) + " sent away"
	}
	return out
}

// SumWords is the bridge in plain sentences, for the card's description:
// "Sold 972.45 SOL. Less 154.97 SOL of sales whose cost Tare does not know,
// 863.90 SOL paid for buys and 7.03 SOL in fees and tips. Plus 17.01 SOL,
// what is still held is worth now; it cost 99.48 SOL. Plus 1.70 SOL of cost
// that left with tokens sent away. Result: −34.74 SOL".
func (f Figures) SumWords() string {
	m := f.steps()
	sol := func(c int64) string { return cents(c) + " SOL" }
	less := []string{}
	if c, ok := m["unknown"]; ok {
		less = append(less, sol(c)+" of sales whose cost Tare does not know")
	}
	less = append(less, sol(m["bought"])+" paid for buys")
	if c, ok := m["earlier"]; ok {
		less = append(less, sol(c)+" that tokens held at the start were worth then")
	}
	less = append(less, sol(m["fees"])+" in fees and tips")
	out := "Sold " + sol(m["sold"]) + ". Less " + listWords(less) + ". Plus " + sol(m["held"]) + ", what is still held is worth now; it cost " + numAt(f.HeldCostSOL, 2) + " SOL."
	if f.FallbackN > 0 {
		they := "they"
		if f.FallbackN == 1 {
			they = "it"
		}
		out += fmt.Sprintf(" %d of them %s valued at what %s could be sold for.", f.FallbackN, map[bool]string{true: "is", false: "are"}[f.FallbackN == 1], they)
	}
	if c, ok := m["away"]; ok {
		out += " Plus " + sol(c) + " of cost that left with tokens sent away."
	}
	return out + " Result: " + signedCents(int64(math.Round(f.Total*100))) + " SOL"
}

// listWords joins "a", "b" and "c" as "a, b and c".
func listWords(xs []string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	out := xs[0]
	for _, x := range xs[1 : len(xs)-1] {
		out += ", " + x
	}
	return out + " and " + xs[len(xs)-1]
}
