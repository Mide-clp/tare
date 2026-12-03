package api

import (
	"fmt"
	"math"
	"net/http"
	"sort"
	"time"

	"github.com/mide-clp/tare/internal/pipeline"
)

// PnLGapPct is the gap, in percent of CoinGecko's figure, above which a
// token is marked (F17 check 2). Gaps under PnLGapMinUSD are not marked.
const (
	PnLGapPct    = 5.0
	PnLGapMinUSD = 1.0
)

// pnlRow is one token the report traded, beside CoinGecko's figures.
type pnlRow struct {
	Mint       string   `json:"mint"`
	Symbol     *string  `json:"symbol"`
	TareBuys   int      `json:"tare_buys"`
	TareSells  int      `json:"tare_sells"`
	TareUSD    *float64 `json:"tare_realised_usd"`
	TareState  *string  `json:"tare_state"` // open, closed, inherited, free, complex
	CGBuys     *int     `json:"coingecko_buys"`
	CGSells    *int     `json:"coingecko_sells"`
	CGUSD      *float64 `json:"coingecko_realised_usd"`
	Comparable bool     `json:"comparable"`
	Why        string   `json:"why,omitempty"` // why a token is not compared
	GapUSD     *float64 `json:"gap_usd,omitempty"`
	GapPct     *float64 `json:"gap_pct,omitempty"`
	Marked     bool     `json:"marked"`
}

// pnlTotals are the sums over the comparable tokens.
type pnlTotals struct {
	Tokens  int      `json:"tokens"`
	TareUSD float64  `json:"tare_realised_usd"`
	CGUSD   float64  `json:"coingecko_realised_usd"`
	GapPct  *float64 `json:"gap_pct"`
	Marked  int      `json:"marked"`
}

func gapPct(tare, cg float64) *float64 {
	if math.Abs(cg) < 1e-9 {
		if math.Abs(tare) < 1e-9 {
			z := 0.0
			return &z
		}
		return nil
	}
	g := 100 * math.Abs(tare-cg) / math.Abs(cg)
	return &g
}

// comparePnL decides, token by token, what can be compared: a token is
// comparable when both sides count the same buys and sells (its whole
// history is inside the report's window) and Tare priced it.
func comparePnL(rows []pnlRow) ([]pnlRow, pnlTotals) {
	var t pnlTotals
	for i := range rows {
		r := &rows[i]
		switch {
		case r.CGBuys == nil:
			r.Why = "not in CoinGecko's list for this wallet"
		case *r.CGBuys != r.TareBuys || *r.CGSells != r.TareSells:
			r.Why = fmt.Sprintf("CoinGecko counts %d buys and %d sells over the wallet's whole history, Tare %d and %d in this report: traded outside the report's window, or swaps one side did not see",
				*r.CGBuys, *r.CGSells, r.TareBuys, r.TareSells)
		case r.TareState != nil && *r.TareState != "open" && *r.TareState != "closed":
			r.Why = "Tare's cost basis for this token is incomplete (" + *r.TareState + "): some units arrived by transfer or a swap was not priced"
		case r.TareUSD == nil || r.CGUSD == nil:
			r.Why = "no realised figure: not sold yet, or not priced"
		default:
			r.Comparable = true
			g := *r.TareUSD - *r.CGUSD
			r.GapUSD = &g
			r.GapPct = gapPct(*r.TareUSD, *r.CGUSD)
			r.Marked = math.Abs(g) >= PnLGapMinUSD && (r.GapPct == nil || *r.GapPct > PnLGapPct)
			t.Tokens++
			t.TareUSD += *r.TareUSD
			t.CGUSD += *r.CGUSD
			if r.Marked {
				t.Marked++
			}
		}
	}
	if t.Tokens > 0 {
		t.GapPct = gapPct(t.TareUSD, t.CGUSD)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Marked != rows[j].Marked {
			return rows[i].Marked
		}
		if rows[i].Comparable != rows[j].Comparable {
			return rows[i].Comparable
		}
		return rows[i].Mint < rows[j].Mint
	})
	return rows, t
}

var pnlWords = map[string]string{
	"not_in_recording": "Not in recorded data: a recording never holds the wallet's lifetime P&L. Live reports show it.",
	"unavailable":      "CoinGecko's P&L for this wallet could not be read for this report.",
	"":                 "Compared once the report is finished.",
}

// pnlCheck is F17: GET /api/wallets/{id}/pnl-check.
func (s *Server) pnlCheck(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	var status *string
	var at *time.Time
	if err := s.DB.QueryRow(ctx, `select pnl_check, pnl_check_at from wallets where id = $1`, wl.ID).Scan(&status, &at); err != nil {
		s.dbFail(w, err)
		return
	}
	st := ""
	if status != nil {
		st = *status
	}
	out := map[string]any{"status": st, "checked_at": at, "data_source": "Data by CoinGecko API",
		"note": "CoinGecko's P&L covers the wallet's whole history. Only tokens whose every trade is in this report are compared."}
	if st != "done" {
		if st == "" {
			out["status"] = "pending"
		}
		out["words"] = pnlWords[st]
		ok(w, out)
		return
	}
	rows := []pnlRow{}
	q, err := s.DB.Query(ctx, `with l as (select mint, count(*) filter (where side = 'buy')::int b, count(*) filter (where side = 'sell')::int s
			from position_log where wallet_id = $1 and side in ('buy', 'sell') group by mint)
		select l.mint, coalesce(nullif(c.symbol, ''), t.symbol), l.b, l.s, p.realised_usd, p.state, c.buys, c.sells, c.realised_usd
		from l left join positions p on p.wallet_id = $1 and p.mint = l.mint
		left join cg_wallet_pnl c on c.wallet_id = $1 and c.mint = l.mint
		left join tokens t on t.mint = l.mint`, wl.ID)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	for q.Next() {
		var x pnlRow
		if err := q.Scan(&x.Mint, &x.Symbol, &x.TareBuys, &x.TareSells, &x.TareUSD, &x.TareState, &x.CGBuys, &x.CGSells, &x.CGUSD); err != nil {
			q.Close()
			s.dbFail(w, err)
			return
		}
		x.Symbol = pipeline.CleanSymbolPtr(x.Symbol)
		rows = append(rows, x)
	}
	q.Close()
	rows, t := comparePnL(rows)
	out["tokens"], out["totals"] = rows, t
	switch {
	case t.Tokens == 0:
		out["words"] = "No token can be compared: each was traded outside this report's window, not sold, or has a swap Tare could not price."
	case t.GapPct == nil:
		out["words"] = fmt.Sprintf("%d tokens compared: Tare $%.2f, CoinGecko $%.2f realised.", t.Tokens, t.TareUSD, t.CGUSD)
	default:
		out["words"] = fmt.Sprintf("%d tokens compared: Tare $%.2f, CoinGecko $%.2f realised, %.1f%% apart.", t.Tokens, t.TareUSD, t.CGUSD, *t.GapPct)
	}
	ok(w, out)
}
