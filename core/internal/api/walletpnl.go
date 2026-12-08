package api

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/pnl"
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
// it came before the history Tare read).
type cameFrom struct {
	Sent     int    `json:"sent"`
	Senders  int    `json:"senders"`
	Sender   string `json:"sender,omitempty"`
	ForToken int    `json:"for_token"`
	Before   bool   `json:"before"`
}

// cameFromOf reads where mint came from, for a token of unknown cost.
func (s *Server) cameFromOf(ctx context.Context, wl Wallet, t *pnl.Token, to time.Time) *cameFrom {
	c := &cameFrom{ForToken: t.Swapped + t.Unsplit, Before: t.SoldUnseen}
	var sig *string
	_ = s.DB.QueryRow(ctx, `select count(*)::int, count(distinct counterparty_hash)::int,
			(select signature from ledger where wallet_id = $1 and mint = $2 and kind = 'transfer_in' and at <= $3 order by at desc limit 1)
		from ledger where wallet_id = $1 and mint = $2 and kind = 'transfer_in' and at <= $3`, wl.ID, t.Mint, to).Scan(&c.Sent, &c.Senders, &sig)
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
	// the first transaction in the history Tare read for this wallet
	var historyFrom *time.Time
	_ = s.DB.QueryRow(ctx, `select min(block_time) from txs where wallet_id = $1`, wl.ID).Scan(&historyFrom)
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
			"received_sold_sol": res.ReceivedSoldSOL, "swapped": res.Swapped, "unsplit": res.Unsplit},
		"counted": counted,
		"figures": bk.figures(),
		"tokens":  toks, "by_day": res.Days, "priced_at": markedAt, "sol_usd_now": solNow, "pricing_now": marking,
		"history_from": historyFrom,
		"words": "Average cost per token. On sales: what sells in the period got, less the average cost of the units sold and the fees and tips of the period's trades. " +
			"On what is held: tokens bought and still held, at the price now, less their cost. A price now counts only from pools with real money in them; a token with no reliable price counts at a quote to sell it, else Jupiter's price or its last pool trade, never more than its pools could pay now. " +
			"Tokens sent to the wallet are apart: what they sold for is not trading profit.",
	})
}

// walletBook is the one reckoning of a report's trades over a period: every
// page that prints what was bought, sold, paid in fees or made reads it.
type walletBook struct {
	Res      pnl.Result
	SOLNow   float64
	MarkedAt *time.Time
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
	Words        string  `json:"words"`
}

// FiguresWords says what the figures are, once, for every page.
const FiguresWords = "Every trade of the period, at average cost per token. Bought and sold: the SOL paid and received (a trade in dollars at SOL's price then). " +
	"The result: on sales, what they got less the average cost of what was sold and the fees; on what is still held, its value now less its cost, at a reliable price, else Jupiter's quote to sell it, else its last pool trade, else zero. " +
	"Tokens whose cost Tare does not know (sent to the wallet, or bought before the history read) are in sold, never in the result."

func (b *walletBook) figures() Figures {
	r := b.Res
	return Figures{Trades: r.Trades, BoughtSOL: r.BoughtSOL, SoldSOL: r.SoldSOL, FeesSOL: r.FeesSOL, Realised: r.Realised, Unrealised: r.Unrealised,
		Total: r.Total, TotalUSD: r.TotalUSD, ReceivedSoldSOL: r.ReceivedSoldSOL, NoPrice: r.NoPrice,
		HeldCostSOL: r.HeldCostSOL, HeldValueSOL: r.HeldValueSOL, FallbackN: r.FallbackN, FallbackSOL: r.FallbackSOL, Words: FiguresWords}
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

	res := pnl.ComputeMarks(events, rg.From, rg.To, marks, solNow)
	return &walletBook{Res: res, SOLNow: solNow, MarkedAt: markedAt}, nil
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

// SumWords is the period's whole sum in one plain row, so anyone can check
// the result: "Bought 863.90 SOL · Sold 972.45 SOL (+154.97 SOL whose cost
// Tare does not know, kept apart) · Fees 7.03 SOL · Still held: cost 130.35
// SOL, worth 74.75 SOL now".
// SumLine is the sum row in short, for the one line under the share
// card's figure, short enough for the square card: "Bought 863.90 · Sold
// 972.45 · Fees 7.03 · Held 99.48 → now 16.88 = −34.87 SOL".
func (f Figures) SumLine() string {
	n := func(x float64) string { return numAt(math.Abs(x), 2) }
	sign := ""
	switch {
	case f.Total <= -5e-3:
		sign = "\u2212"
	case f.Total >= 5e-3:
		sign = "+"
	}
	return "Bought " + n(f.BoughtSOL) + " \u00b7 Sold " + n(f.SoldSOL) + " \u00b7 Fees " + n(f.FeesSOL) +
		" \u00b7 Held " + n(f.HeldCostSOL) + " \u2192 now " + n(f.HeldValueSOL) + " = " + sign + n(f.Total) + " SOL"
}

func (f Figures) SumWords() string {
	n := func(x float64) string { return numAt(x, 2) + " SOL" }
	d := func(x float64) string {
		if x <= -5e-3 {
			return "\u2212" + numAt(-x, 2)
		}
		return numAt(math.Abs(x), 2)
	}
	sold := "Sold " + n(f.SoldSOL)
	if f.ReceivedSoldSOL > 5e-3 {
		sold += " (+" + n(f.ReceivedSoldSOL) + " whose cost Tare does not know, kept apart)"
	}
	held := "Still held: cost " + n(f.HeldCostSOL) + ", worth " + n(f.HeldValueSOL) + " now"
	if f.FallbackN > 0 {
		they := "they"
		if f.FallbackN == 1 {
			they = "it"
		}
		held += fmt.Sprintf(" (%d of them valued at what %s could be sold for: %s)", f.FallbackN, they, n(f.FallbackSOL))
	}
	return "Bought " + n(f.BoughtSOL) + " \u00b7 " + sold + " \u00b7 Fees " + n(f.FeesSOL) + " \u00b7 " + held +
		". Total = " + d(f.Realised) + " + (" + d(f.HeldValueSOL) + " \u2212 " + d(f.HeldCostSOL) + ") = " + d(f.Total) + " SOL"
}
