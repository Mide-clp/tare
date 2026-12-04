package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/mide-clp/tare/internal/benchmark"
	"github.com/mide-clp/tare/internal/swaps"
)

// FeeShareMin is the share of a trade below which a payment to an outside
// account is taken for a tip, when its amounts do not say (fewer than three
// payments, or neither the amount nor the share is steady). Trading apps
// charge about 0.5 to 1% a trade; tips to sending services are flat and
// small (0.01 to 0.05% of the preview's trades, 4 Dec).
const FeeShareMin = 0.002

type paidAcct struct {
	short  string
	lams   []float64
	ratios []float64
}

// cv is the coefficient of variation, +Inf for fewer than two values.
func cv(v []float64) float64 {
	if len(v) < 2 {
		return math.Inf(1)
	}
	var m float64
	for _, x := range v {
		m += x
	}
	m /= float64(len(v))
	if m == 0 {
		return math.Inf(1)
	}
	var ss float64
	for _, x := range v {
		ss += (x - m) * (x - m)
	}
	return math.Sqrt(ss/float64(len(v)-1)) / m
}

// isAppFee says whether an account's payments are a trading app's fee (the
// same share of each trade) or tips (the same amount whatever the size).
func (a paidAcct) isAppFee() bool {
	if len(a.lams) >= 3 && len(a.ratios) >= 3 {
		cr, cl := cv(a.ratios), cv(a.lams)
		if cr < cl/2 {
			return true
		}
		if cl < cr/2 {
			return false
		}
	}
	if len(a.ratios) > 0 {
		return benchmark.Median(a.ratios) >= FeeShareMin
	}
	return true
}

// payment is one outside payment of the wallet's, with its trade's SOL
// quote in lamports (0 when not quoted in SOL).
type payment struct {
	sig, acct string
	lam       int64
	q         float64
}

// walletPayments reads every outside payment the wallet made, grouped by
// receiving account, so fees are told from tips per account.
func (s *Server) walletPayments(ctx context.Context, id int64) ([]payment, map[string]*paidAcct, error) {
	prs, err := s.DB.Query(ctx, `select p.signature, p.account_hash, p.account_short, p.lamports,
		(select max(x.quote_raw)::float8 from swaps x where x.wallet_id = p.wallet_id and x.signature = p.signature and x.quote_mint = $2)
		from payments p where p.wallet_id = $1`, id, swaps.WSOL)
	if err != nil {
		return nil, nil, err
	}
	defer prs.Close()
	accts := map[string]*paidAcct{}
	var pays []payment
	for prs.Next() {
		var p payment
		var short string
		var q *float64
		if err := prs.Scan(&p.sig, &p.acct, &short, &p.lam, &q); err != nil {
			return nil, nil, err
		}
		a := accts[p.acct]
		if a == nil {
			a = &paidAcct{short: short}
			accts[p.acct] = a
		}
		a.lams = append(a.lams, float64(p.lam))
		if q != nil && *q > 0 {
			p.q = *q
			a.ratios = append(a.ratios, float64(p.lam)/p.q)
		}
		pays = append(pays, p)
	}
	return pays, accts, prs.Err()
}

// tradeFees is one trade's outside payments split into its trading bot fee
// and its tips to sending services, in lamports.
func (s *Server) tradeFees(ctx context.Context, walletID int64, sig string) (bot, tips int64, err error) {
	pays, accts, err := s.walletPayments(ctx, walletID)
	if err != nil {
		return 0, 0, err
	}
	for _, p := range pays {
		if p.sig != sig {
			continue
		}
		if accts[p.acct].isAppFee() {
			bot += p.lam
		} else {
			tips += p.lam
		}
	}
	return bot, tips, nil
}

// fullTotals is totals with the outside payments split into trading-app
// fees and tips, failed transactions added (whole-wallet views only), and
// the breakdown's lines with where the money went (F18).
func (s *Server) fullTotals(ctx context.Context, id int64, rows []SwapRow, from, to time.Time, withFailed bool) (costTotals, error) {
	pays, accts, err := s.walletPayments(ctx, id)
	if err != nil {
		return costTotals{}, err
	}
	in := map[string]SwapRow{}
	for _, x := range rows {
		if x.paidLam > 0 {
			in[x.Signature] = x
		}
	}
	split := map[string]int64{}
	type agg struct {
		short string
		lam   int64
		n     int
	}
	feeBy, tipBy := map[string]*agg{}, map[string]*agg{}
	var botShares []float64
	botSigs := map[string]bool{}
	for _, p := range pays {
		if _, ok := in[p.sig]; !ok {
			continue
		}
		a := accts[p.acct]
		by := feeBy
		if a.isAppFee() {
			if p.q > 0 {
				botShares = append(botShares, float64(p.lam)/p.q)
			}
			botSigs[p.sig] = true
		} else {
			split[p.sig] += p.lam
			by = tipBy
		}
		g := by[p.acct]
		if g == nil {
			g = &agg{short: a.short}
			by[p.acct] = g
		}
		g.lam += p.lam
		g.n++
	}
	t := totalsWith(rows, split)

	var failedBy []whereItem
	if withFailed {
		frs, err := s.DB.Query(ctx, `select coalesce(t.route, ''), count(*)::int, sum(t.fee_lamports)::float8 / 1e9,
			sum(t.fee_lamports::float8 / 1e9 * coalesce((select u.price from sol_usd u where u.minute <= date_trunc('minute', t.block_time) order by u.minute desc limit 1), 0))
			from txs t where t.wallet_id = $1 and t.failed and t.fee_payer and t.block_time between $2 and $3 and t.route is not null
			group by 1 order by 3 desc`, id, from, to)
		if err != nil {
			return t, err
		}
		for frs.Next() {
			var route string
			var n int
			var sol, usd float64
			if err := frs.Scan(&route, &n, &sol, &usd); err != nil {
				frs.Close()
				return t, err
			}
			t.FailedTxs += n
			t.FailedSOL += sol
			t.CostUSD += usd
			failedBy = append(failedBy, whereItem{Label: "On " + routeWords(route), SOL: sol, N: n})
		}
		frs.Close()
		t.CostSOL += t.FailedSOL
		t.CostBps = solBps(t.CostSOL, t.VolumeSOL)
	}

	// the lines, in the order the cost card shows them: the price parts,
	// then Fees and tips line by line
	var nImp, nJoin, nNet, nTip int
	var jito int64
	for _, x := range rows {
		if x.priced() {
			if x.Joined {
				nJoin++
			} else {
				nImp++
			}
		}
		if x.baseLam+x.prioLam > 0 {
			nNet++
		}
		if x.tipLam > 0 || split[x.Signature] > 0 {
			nTip++
		}
		jito += x.tipLam
	}
	t.BotN = len(botSigs)
	line := func(key, source string, sol float64, n int, where []whereItem) costLine {
		if where == nil {
			where = []whereItem{}
		}
		return costLine{Key: key, Source: source, SOL: sol, Bps: solBps(sol, t.VolumeSOL), N: n, Where: where}
	}
	sorted := func(m map[string]*agg, label string, other string) []whereItem {
		var v []*agg
		for _, g := range m {
			v = append(v, g)
		}
		sort.Slice(v, func(i, j int) bool { return v[i].lam > v[j].lam || (v[i].lam == v[j].lam && v[i].short < v[j].short) })
		var out []whereItem
		var rest agg
		restAccts := 0
		for i, g := range v {
			if i < 3 {
				out = append(out, whereItem{Label: fmt.Sprintf(label, g.short), SOL: float64(g.lam) / 1e9, N: g.n})
				continue
			}
			rest.lam += g.lam
			rest.n += g.n
			restAccts++
		}
		if restAccts > 0 {
			out = append(out, whereItem{Label: fmt.Sprintf(other, restAccts), SOL: float64(rest.lam) / 1e9, N: rest.n})
		}
		return out
	}
	price := "Compared with other people's trades in the same pool at the same moment."
	botSource := ""
	if t.BotN > 0 {
		share := ""
		if len(botShares) > 0 {
			share = " about " + pctWords(benchmark.Median(botShares)*100) + " of"
		}
		botSource = fmt.Sprintf("A trading bot took%s each of the %s it placed. From Solana.", share, plural(t.BotN, "trade"))
		if t.BotN == 1 {
			botSource = fmt.Sprintf("A trading bot took%s the trade it placed. From Solana.", share)
		}
	}
	var tipWhere []whereItem
	if jito > 0 {
		tipWhere = append(tipWhere, whereItem{Label: "Tips to Jito", SOL: float64(jito) / 1e9})
	}
	tipWhere = append(tipWhere, sorted(tipBy, "Tips to %s, a sending service", "Tips to %d other sending services")...)
	failedSource := ""
	if t.FailedTxs > 0 {
		failedSource = fmt.Sprintf("%s failed, so no trade happened, but each paid its fees. From Solana.", plural(t.FailedTxs, "transaction"))
		if t.FailedTxs == 1 {
			failedSource = "1 transaction failed, so no trade happened, but it paid its fees. From Solana."
		}
	}
	t.Lines = []costLine{
		line("impact", price, t.ImpactSOL, nImp, nil),
		line("timing", price, t.TimingSOL, nImp, nil),
		line("joined", price, t.ImpactTimingJoinedSOL, nJoin, nil),
		line("bot", botSource, t.AppFeesSOL, t.BotN, sorted(feeBy, "Sent to %s", "Sent to %d other accounts")),
		line("tips", "Paid so trades landed sooner. From Solana.", t.TipsSOL, nTip, tipWhere),
		line("network", "Solana's fee for every transaction, with any priority fee. From Solana.", t.NetworkSOL, nNet, nil),
	}
	if withFailed {
		t.Lines = append(t.Lines, line("failed", failedSource, t.FailedSOL, t.FailedTxs, failedBy))
	}
	return t, nil
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%s %ss", commas(n), noun)
}

func commas(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// pctWords is a percent in the words' form: 1 decimal from 1%, 2 below.
func pctWords(p float64) string {
	if p >= 1 {
		return strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%.1f", p), "0"), ".") + "%"
	}
	return fmt.Sprintf("%.2f%%", p)
}

// failedTxs lists the wallet's failed transactions in the period: when, what
// it tried (the exchange or app it went through), the fee it paid and why it
// failed, in plain words (F18).
func (s *Server) failedTxs(w http.ResponseWriter, r *http.Request) {
	wl, good := s.walletFor(w, r)
	if !good {
		return
	}
	rg := rangeOf(r, wl)
	rows, err := s.DB.Query(r.Context(), `select t.signature, t.block_time, t.route, t.fee_lamports, t.raw->'meta'->'err',
		coalesce((select u.price from sol_usd u where u.minute <= date_trunc('minute', t.block_time) order by u.minute desc limit 1), 0)
		from txs t where t.wallet_id = $1 and t.failed and t.fee_payer and t.route is not null and t.block_time between $2 and $3
		order by t.block_time desc limit 500`, wl.ID, rg.From, rg.To)
	if err != nil {
		s.dbFail(w, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var sig, route string
		var at time.Time
		var lam int64
		var why []byte
		var usd float64
		if err := rows.Scan(&sig, &at, &route, &lam, &why, &usd); err != nil {
			s.dbFail(w, err)
			return
		}
		sol := float64(lam) / 1e9
		var feeUSD any
		if usd > 0 {
			feeUSD = sol * usd
		}
		out = append(out, map[string]any{"signature": sig, "at": at, "tried": "A trade on " + routeWords(route),
			"fee_sol": sol, "fee_usd": feeUSD, "why": failedWhy(why)})
	}
	ok(w, map[string]any{"range": rg, "rows": out})
}

// failedWhy says why a transaction failed, from its error, in plain words.
func failedWhy(raw []byte) string {
	var e any
	_ = json.Unmarshal(raw, &e)
	m, _ := e.(map[string]any)
	if ie, found := m["InstructionError"].([]any); found && len(ie) == 2 {
		if c, isMap := ie[1].(map[string]any); isMap {
			if _, custom := c["Custom"]; custom {
				return "The exchange stopped it, most often because the price moved past the trade's limit."
			}
		}
		if s, isStr := ie[1].(string); isStr && strings.Contains(s, "Insufficient") {
			return "The wallet did not hold enough to pay for it."
		}
		return "One of its steps failed on Solana."
	}
	if _, found := m["InsufficientFundsForRent"]; found {
		return "The wallet did not hold enough SOL to pay for it."
	}
	return "Solana did not run it."
}
