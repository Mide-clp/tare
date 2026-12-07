package synth

import (
	"slices"

	"encoding/json"
	"fmt"
	"github.com/mide-clp/tare/internal/solana/decode"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// PageSize of the fake trades/range call.
const PageSize = 300

// Server serves the world as a fake CoinGecko Pro API (under /api/v3) and a
// fake Solana node (JSON-RPC POSTs to /rpc).
func (w *World) Server() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/rpc", w.rpc)
	mux.HandleFunc("/api/v3/", w.cg)
	return mux
}

func writeJSON(rw http.ResponseWriter, v any) {
	rw.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(rw).Encode(v)
}

func (w *World) tokenPools(mint string) []*Pool {
	var out []*Pool
	for _, p := range w.Pools {
		if p.Listed && p.Token.Mint == mint {
			out = append(out, p)
		}
	}
	if mint == WSOL {
		out = append(out, w.SOLPool)
	}
	return out
}

func (w *World) poolJSON(p *Pool, at time.Time) map[string]any {
	base := p.Token.Mint
	// the last day: pump.fun's curve pools are traded by a few wallets,
	// PumpSwap's came in one burst in the last hour
	vol24 := p.Rate * 1440 * 1.2 * w.SOLUSD(at)
	h1Share := 1.1 / 24
	if p.Dex == "pumpswap" {
		h1Share = 0.7
	}
	trades := int(math.Round(p.Rate * 1440))
	traders := max(1, trades/4)
	if p.Dex == "pump-fun" {
		traders = max(1, trades/25)
	}
	change := func(d time.Duration) string {
		then := w.Mid(p, at.Add(-d))
		if then <= 0 {
			return "0"
		}
		return fmt.Sprintf("%.2f", 100*(w.Mid(p, at)/then-1))
	}
	return map[string]any{
		"id": "solana_" + p.Address, "type": "pool",
		"attributes": map[string]any{
			"address": p.Address, "name": p.Name, "pool_created_at": p.Created.Format(time.RFC3339),
			"reserve_in_usd":          fmt.Sprintf("%.2f", p.DepthSOL*2*w.SOLUSD(at)),
			"base_token_price_usd":    fmt.Sprintf("%.12g", w.Mid(p, at)*w.QuoteUSD(p, at)),
			"quote_token_price_usd":   fmt.Sprintf("%.6g", w.QuoteUSD(p, at)),
			"volume_usd":              map[string]any{"h24": fmt.Sprintf("%.2f", vol24), "h1": fmt.Sprintf("%.2f", vol24*h1Share)},
			"price_change_percentage": map[string]any{"h1": change(time.Hour), "h24": change(24 * time.Hour)},
			"transactions": map[string]any{"h24": map[string]any{"buys": trades / 2, "sells": trades - trades/2,
				"buyers": traders / 2, "sellers": traders - traders/2, "unique_traders": traders}},
		},
		"relationships": map[string]any{
			"base_token":  map[string]any{"data": map[string]any{"id": "solana_" + base, "type": "token"}},
			"quote_token": map[string]any{"data": map[string]any{"id": "solana_" + p.Quote, "type": "token"}},
			"dex":         map[string]any{"data": map[string]any{"id": p.Dex, "type": "dex"}},
		},
	}
}

// Now is the moment the synthetic recording was made.
var Now = time.Date(2026, 11, 30, 23, 30, 0, 0, time.UTC)

func (w *World) cg(rw http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v3")
	q := r.URL.Query()
	parts := strings.Split(strings.Trim(path, "/"), "/")
	switch {
	case path == "/key":
		writeJSON(rw, map[string]any{"plan": "Analyst (synthetic)", "rate_limit_request_per_minute": 500,
			"monthly_call_credit": 500000, "current_total_monthly_calls": 1284, "current_remaining_monthly_calls": 498716})
	case len(parts) == 7 && parts[3] == "pools" && parts[5] == "trades" && parts[6] == "range":
		p := w.PoolByAddress(parts[4])
		if p == nil {
			http.NotFound(rw, r)
			return
		}
		from, _ := strconv.ParseInt(q.Get("from"), 10, 64)
		to, _ := strconv.ParseInt(q.Get("to"), 10, 64)
		if to > Now.Unix() || from > Now.Unix() {
			// as CoinGecko answers (seen live on 3 Dec 2026)
			rw.WriteHeader(http.StatusBadRequest)
			writeJSON(rw, map[string]any{"status": map[string]any{"error_code": 400, "error_message": "Invalid range: to/from cannot be in the future."}})
			return
		}
		ts := w.Trades(p, time.Unix(from, 0).UTC(), time.Unix(to, 0).UTC().Add(time.Second))
		off, _ := strconv.Atoi(q.Get("cursor"))
		end := off + PageSize
		next := ""
		if end < len(ts) {
			next = strconv.Itoa(end)
		} else {
			end = len(ts)
		}
		if off > len(ts) {
			off = len(ts)
		}
		data := []any{}
		for _, t := range ts[off:end] {
			data = append(data, w.tradeJSON(t))
		}
		writeJSON(rw, map[string]any{"data": data, "meta": map[string]any{"next_cursor": next}})
	case len(parts) == 4 && parts[0] == "coins" && parts[1] == "solana" && parts[2] == "market_chart" && parts[3] == "range":
		// SOL's dollar price every hour, as CoinGecko answers a range of 2 to 90 days
		if w.NoCoinChart {
			http.NotFound(rw, r)
			return
		}
		from, _ := strconv.ParseInt(q.Get("from"), 10, 64)
		to, _ := strconv.ParseInt(q.Get("to"), 10, 64)
		prices := [][]any{}
		for t := time.Unix(from, 0).UTC().Truncate(time.Hour).Add(time.Hour); !t.After(time.Unix(to, 0)); t = t.Add(time.Hour) {
			prices = append(prices, []any{t.UnixMilli(), w.SOLUSD(t)})
		}
		writeJSON(rw, map[string]any{"prices": prices, "market_caps": [][]any{}, "total_volumes": [][]any{}})
	case len(parts) == 7 && parts[3] == "pools" && parts[5] == "ohlcv":
		p := w.PoolByAddress(parts[4])
		if p == nil {
			http.NotFound(rw, r)
			return
		}
		before, _ := strconv.ParseInt(q.Get("before_timestamp"), 10, 64)
		limit, _ := strconv.Atoi(q.Get("limit"))
		if limit <= 0 || limit > 1000 {
			limit = 100
		}
		unit := map[string]time.Duration{"hour": time.Hour, "day": 24 * time.Hour}[parts[6]]
		if unit == 0 {
			unit = time.Minute
		}
		to := time.Unix(before, 0).UTC()
		from := to.Add(-time.Duration(limit) * unit)
		cs := w.FrameCandles(p, unit, from, to, q.Get("currency") == "usd")
		list := [][]any{}
		for i := len(cs) - 1; i >= 0; i-- { // newest first, as CoinGecko answers
			c := cs[i]
			list = append(list, []any{c.At.Unix(), c.Open, c.High, c.Low, c.Close, c.Volume})
		}
		writeJSON(rw, map[string]any{"data": map[string]any{"id": "ohlcv", "type": "ohlcv_request_response",
			"attributes": map[string]any{"ohlcv_list": list}},
			"meta": map[string]any{"base": map[string]any{"address": p.Token.Mint, "symbol": p.Token.Symbol},
				"quote": map[string]any{"address": p.Quote}}})
	case len(parts) == 6 && parts[3] == "tokens" && parts[5] == "pools":
		data := []any{}
		for _, p := range w.tokenPools(parts[4]) {
			data = append(data, w.poolJSON(p, Now))
		}
		writeJSON(rw, map[string]any{"data": data})
	case len(parts) == 6 && parts[3] == "pools" && parts[4] == "multi":
		data := []any{}
		for _, a := range strings.Split(parts[5], ",") {
			if p := w.PoolByAddress(a); p != nil && p.Listed {
				data = append(data, w.poolJSON(p, Now))
			}
		}
		writeJSON(rw, map[string]any{"data": data})
	case len(parts) == 6 && parts[1] == "simple" && parts[4] == "token_price":
		prices, reserves := map[string]string{}, map[string]string{}
		for _, m := range strings.Split(parts[5], ",") {
			if m == WSOL {
				prices[m] = fmt.Sprintf("%.6f", w.SOLUSD(Now))
				continue
			}
			if t := w.TokenByMint(m); t != nil {
				prices[m] = fmt.Sprintf("%.12g", w.MarketSOL(t, Now)*w.SOLUSD(Now))
				r := 0.0
				for _, p := range w.tokenPools(m) {
					r += p.DepthSOL * 2 * w.SOLUSD(Now)
				}
				reserves[m] = fmt.Sprintf("%.2f", r)
			}
		}
		attrs := map[string]any{"token_prices": prices}
		if q.Get("include_total_reserve_in_usd") == "true" {
			attrs["total_reserve_in_usd"] = reserves
		}
		writeJSON(rw, map[string]any{"data": map[string]any{"id": "prices", "type": "simple_token_price", "attributes": attrs}})
	case len(parts) == 6 && parts[3] == "wallets" && parts[5] == "trades":
		// CoinGecko's own reading of the wallet: it misses the swaps it has
		// no pool for, as a real index would.
		from, _ := strconv.ParseInt(q.Get("from"), 10, 64)
		to, _ := strconv.ParseInt(q.Get("to"), 10, 64)
		data := []any{}
		for _, tx := range w.Txs {
			if to > 0 && (tx.At.Unix() < from || tx.At.Unix() > to) {
				continue
			}
			if tx.SwapPool != nil && tx.SwapPool.Listed && !tx.SwapPool.Dark && tx.Kind == "swap" {
				j := w.tradeJSON(Trade{ID: "w" + tx.Sig[:16], Pool: tx.SwapPool, TxHash: tx.Sig, Sender: w.Wallet,
					Slot: tx.Slot, At: tx.At, Side: tx.Side, TokenAmt: tx.TokenAmt, QuoteAmt: tx.QuoteAmt})
				j["attributes"].(map[string]any)["pool_address"] = tx.SwapPool.Address
				data = append(data, j)
			}
		}
		writeJSON(rw, map[string]any{"data": data, "meta": map[string]any{"next_cursor": nil}})
	case len(parts) == 4 && parts[1] == "wallets" && parts[3] == "pnl":
		// CoinGecko's P&L by token over the wallet's whole history, from the
		// swaps it can see, average cost in USD; 100 tokens a page.
		type acc struct {
			mint, symbol        string
			buys, sells         int
			qty, cost, realised float64
		}
		byMint := map[string]*acc{}
		var order []string
		for _, tx := range w.Txs {
			if tx.Kind != "swap" || tx.SwapPool == nil || !tx.SwapPool.Listed || tx.SwapPool.Dark || tx.TokenAmt <= 0 {
				continue
			}
			t := tx.SwapPool.Token
			a := byMint[t.Mint]
			if a == nil {
				a = &acc{mint: t.Mint, symbol: t.Symbol}
				byMint[t.Mint] = a
				order = append(order, t.Mint)
			}
			usd := tx.QuoteAmt * w.QuoteUSD(tx.SwapPool, tx.At)
			if tx.Side == "buy" {
				a.buys++
				a.qty += tx.TokenAmt
				a.cost += usd
			} else {
				a.sells++
				if a.qty > 0 {
					sold := math.Min(tx.TokenAmt, a.qty)
					basis := a.cost * sold / a.qty
					a.realised += usd*sold/tx.TokenAmt - basis
					a.cost -= basis
					a.qty -= sold
				}
			}
		}
		sort.SliceStable(order, func(i, j int) bool {
			return math.Abs(byMint[order[i]].realised) > math.Abs(byMint[order[j]].realised)
		})
		page, _ := strconv.Atoi(q.Get("page"))
		if page < 1 {
			page = 1
		}
		stats := []any{}
		for i := (page - 1) * 100; i < len(order) && i < page*100; i++ {
			a := byMint[order[i]]
			stats = append(stats, map[string]any{"network": "solana", "address": a.mint, "symbol": a.symbol,
				"realized_pnl_usd": strconv.FormatFloat(a.realised, 'f', 6, 64),
				"total_buy_count":  a.buys, "total_sell_count": a.sells})
		}
		writeJSON(rw, map[string]any{"data": map[string]any{"attributes": map[string]any{
			"total_tokens": len(order), "token_stats": stats}}})
	default:
		http.NotFound(rw, r)
	}
}

func (w *World) tradeJSON(t Trade) map[string]any {
	p := t.Pool
	qusd := w.QuoteUSD(p, t.At)
	tusd := t.Price() * qusd
	from, to := p.Quote, p.Token.Mint
	fa, ta := t.QuoteAmt, t.TokenAmt
	pf, pt := qusd, tusd
	if t.Side == "sell" {
		from, to, fa, ta, pf, pt = to, from, ta, fa, pt, pf
	}
	return map[string]any{"id": t.ID, "type": "trade", "attributes": map[string]any{
		"block_number": t.Slot, "block_timestamp": t.At.Format(time.RFC3339), "tx_hash": t.TxHash,
		"tx_from_address": t.Sender, "kind": t.Side,
		"from_token_address": from, "to_token_address": to,
		"from_token_amount": fmt.Sprintf("%.9f", fa), "to_token_amount": fmt.Sprintf("%.9f", ta),
		"price_from_in_usd": fmt.Sprintf("%.12g", pf), "price_to_in_usd": fmt.Sprintf("%.12g", pt),
		"volume_in_usd": fmt.Sprintf("%.4f", t.QuoteAmt*qusd), "is_anomalous": false,
	}}
}

func (w *World) rpc(rw http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	var req struct {
		ID     any               `json:"id"`
		Method string            `json:"method"`
		Params []json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(b, &req); err != nil {
		http.Error(rw, "bad json", 400)
		return
	}
	res, err := w.answer(req.Method, req.Params)
	out := map[string]any{"jsonrpc": "2.0", "id": req.ID}
	if err != nil {
		out["error"] = map[string]any{"code": -32601, "message": err.Error()}
	} else {
		out["result"] = res
	}
	writeJSON(rw, out)
}

func (w *World) answer(method string, params []json.RawMessage) (any, error) {
	str := func(i int) string {
		var s string
		if i < len(params) {
			_ = json.Unmarshal(params[i], &s)
		}
		return s
	}
	switch method {
	case "getSlot":
		return SlotAt(Now), nil
	case "getSignaturesForAddress":
		// the wallet's own address, or one of its accounts (a token
		// account): the wallet's transactions that touch it
		addr := str(0)
		touches := func(t *WalletTx) bool {
			if addr == w.Wallet {
				return true
			}
			tx, err := decode.ParseNotification(t.Raw)
			return err == nil && slices.Contains(tx.Accounts, addr)
		}
		var opt struct {
			Limit  int    `json:"limit"`
			Before string `json:"before"`
			Until  string `json:"until"`
		}
		if len(params) > 1 {
			_ = json.Unmarshal(params[1], &opt)
		}
		if opt.Limit <= 0 {
			opt.Limit = 1000
		}
		var txs []*WalletTx
		for _, t := range w.Txs {
			if touches(t) {
				txs = append(txs, t)
			}
		}
		sort.SliceStable(txs, func(i, j int) bool { return txs[i].Slot > txs[j].Slot })
		var out []any
		started := opt.Before == ""
		for _, t := range txs {
			if !started {
				if t.Sig == opt.Before {
					started = true
				}
				continue
			}
			if opt.Until != "" && t.Sig == opt.Until {
				break
			}
			var errv any
			if t.Kind == "failed" {
				errv = map[string]any{"InstructionError": []any{0, map[string]any{"Custom": 6001}}}
			}
			out = append(out, map[string]any{"signature": t.Sig, "slot": t.Slot, "err": errv, "blockTime": t.At.Unix(), "confirmationStatus": "finalized"})
			if len(out) >= opt.Limit {
				break
			}
		}
		if out == nil {
			out = []any{}
		}
		return out, nil
	case "getTransaction":
		s := str(0)
		for _, t := range w.Txs {
			if t.Sig == s {
				return t.Raw, nil
			}
		}
		return nil, nil
	}
	if h, ok := w.extraRPC[method]; ok {
		return h(params)
	}
	return nil, fmt.Errorf("method %s not served by the synthetic node", method)
}
