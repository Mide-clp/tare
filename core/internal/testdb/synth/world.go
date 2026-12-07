// Package synth is a made-up Solana wallet and its market, for tests and
// for the "Synthetic data" replay set. Nothing in it is real: every address
// is the SHA-256 of a label, every token is invented, every price comes from
// a seeded random walk. It is served by Server as a fake CoinGecko API and
// a fake Solana node, so the app's real pipeline (reader, decoder, pool
// match, fair price, cost split) runs on it unchanged.
package synth

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"math"
	"math/rand/v2"
	"sort"
	"time"

	"github.com/mide-clp/tare/internal/solana/decode"
	"github.com/mide-clp/tare/internal/venues"
)

// The synthetic month.
var (
	Start = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	End   = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
)

// SlotAt is the slot at a time: 2.5 slots a second from a made-up base.
func SlotAt(t time.Time) int64 {
	return 380_000_000 + int64(t.Sub(Start).Seconds()*2.5)
}

// Public program and mint ids used by the world (pinned, not wallets).
const (
	WSOL          = decode.WSOLMint
	USDC          = decode.USDCMint
	SystemProgram = decode.DefaultPubkey
	TokenProgram  = "TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA"
	ComputeBudget = "ComputeBudget111111111111111111111111111111"
	RaydiumAMM    = "675kPX9MHTjS2zt1qfr1NYHuzeLXfQM9H24wFSUt1Mp8"
	RaydiumCLMM   = "CAMMCzo5YL8w4VFF8KVHrK22GGUsp5VTaW7grrKgrWqK"
	RaydiumCPMM   = "CPMMoo8L3F4NbTegBCKVNunggL7H1ZpdTHKxQB5qKP1C"
	MeteoraDLMM   = "LBUZKhRxPF3XUpBCjp4YzTKgLccjZhTSDM9YuVaPwxo"
	MeteoraPools  = "Eo7WjKq67rjJQSZxS6z3YkapzY3eMj6Xy8X5EQVn5UaB"
	OrcaWhirlpool = "whirLbMiicVdio4qvUfM5KAg6Ct8VwpYzGff3uctyCc"
	PumpCurve     = decode.CurveProgramID
	PumpSwap      = decode.PumpSwapProgramID
	Jupiter       = venues.JupiterV6
	JitoTip       = "96gYZGLnJYVFmbjzopPSU6QiEV5fGqZNyN9nmNhvrZU5"
)

// Token is an invented token.
type Token struct {
	Symbol   string
	Name     string
	Mint     string
	Decimals int
	P0       float64 // starting price in SOL
	Vol      float64 // per-minute volatility
	Supply   float64
}

// Pool is an invented pool.
type Pool struct {
	Address  string
	Name     string
	Dex      string // CoinGecko dex id
	Program  string
	Token    *Token
	Quote    string  // WSOL or USDC
	Rate     float64 // background trades a minute
	DepthSOL float64 // impact scale
	FeeBps   float64
	Listed   bool // CoinGecko lists it
	Dark     bool // listed, but CoinGecko serves no trades and no candles for it
	Created  time.Time
}

// WalletTx is one transaction of the made-up wallet.
type WalletTx struct {
	Label    string
	Sig      string
	Slot     int64
	At       time.Time
	Raw      json.RawMessage
	SwapPool *Pool   // for swaps that CoinGecko sees
	Side     string  // buy or sell
	TokenAmt float64 // whole units
	QuoteAmt float64 // whole units of the pool's quote
	Kind     string
}

// World is the whole made-up market.
type World struct {
	Wallet  string
	Tokens  []*Token
	Pools   []*Pool
	SOLPool *Pool // SOL/USDC reference pool
	Txs     []*WalletTx
	walk    map[string][]float64 // minute log-price walk by mint
	solWalk []float64
	// trades the wallet put in each pool, for the CoinGecko feed
	own map[string][]Trade
	// trades at the same slot as a wallet swap (front-runs), by pool
	ties map[string][]Trade
	// extraRPC answers node methods added by later features (accounts, holders)
	extraRPC map[string]func(params []json.RawMessage) (any, error)
	// Mints are the tokens' own accounts on Solana (Check a token).
	Mints map[string]*MintSpec
	// NoCoinChart makes CoinGecko's SOL price history answer not found.
	NoCoinChart bool
}

// Trade is one trade in a pool, as CoinGecko would report it.
type Trade struct {
	ID       string
	Pool     *Pool
	TxHash   string
	Sender   string
	Slot     int64
	At       time.Time
	Side     string  // buy or sell of the token
	TokenAmt float64 // whole units
	QuoteAmt float64 // whole units of the pool's quote
}

// Price is quote per token.
func (t Trade) Price() float64 { return t.QuoteAmt / t.TokenAmt }

func seed(parts ...string) *rand.Rand {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	s := h.Sum(nil)
	return rand.New(rand.NewPCG(binary.LittleEndian.Uint64(s[:8]), binary.LittleEndian.Uint64(s[8:16])))
}

const minutes = 30 * 24 * 60

// New builds the world. It is the same every time.
func New() *World {
	w := &World{Wallet: Key("wallet:demo"), walk: map[string][]float64{}, own: map[string][]Trade{}, ties: map[string][]Trade{},
		extraRPC: map[string]func([]json.RawMessage) (any, error){}}
	tok := func(sym, name string, p0, vol float64) *Token {
		t := &Token{Symbol: sym, Name: name, Mint: Key("mint:" + sym), Decimals: 6, P0: p0, Vol: vol, Supply: 1e9}
		w.Tokens = append(w.Tokens, t)
		return t
	}
	moss := tok("MOSS", "Moss", 0.00042, 0.0025)
	kelp := tok("KELP", "Kelp", 0.0031, 0.003)
	tarn := tok("TARN", "Tarn", 0.000088, 0.004)
	wren := tok("WREN", "Wren", 0.0000062, 0.006)
	dune := tok("DUNE", "Dune", 0.00019, 0.005)
	fern := tok("FERN", "Fern", 0.0012, 0.004)
	lark := tok("LARK", "Lark", 0.00051, 0.004)
	pool := func(name, dex, prog string, t *Token, quote string, rate, depth, fee float64, listed bool) *Pool {
		p := &Pool{Address: Key("pool:" + name), Name: name, Dex: dex, Program: prog, Token: t, Quote: quote, Rate: rate,
			DepthSOL: depth, FeeBps: fee, Listed: listed, Created: Start.Add(-time.Duration(len(name)*97) * time.Hour)}
		w.Pools = append(w.Pools, p)
		return p
	}
	pMoss := pool("MOSS / SOL", "raydium", RaydiumAMM, moss, WSOL, 4, 3000, 25, true)
	pMossU := pool("MOSS / USDC", "orca", OrcaWhirlpool, moss, USDC, 1.2, 1500, 5, true)
	pKelp := pool("KELP / SOL", "meteora", MeteoraDLMM, kelp, WSOL, 2.5, 900, 20, true)
	pool("KELP / SOL CLMM", "raydium-clmm", RaydiumCLMM, kelp, WSOL, 0.8, 500, 25, true)
	pTarn := pool("TARN / SOL", "raydium-cp", RaydiumCPMM, tarn, WSOL, 0.7, 160, 25, true)
	pWren := pool("WREN curve", "pump-fun", PumpCurve, wren, WSOL, 3, 70, 125, true)
	pDune := pool("DUNE / SOL", "pumpswap", PumpSwap, dune, WSOL, 2, 420, 25, true)
	pFern := pool("FERN / SOL", "raydium", RaydiumAMM, fern, WSOL, 1, 200, 25, true)
	pFernX := pool("FERN / SOL unlisted", "raydium", RaydiumAMM, fern, WSOL, 0, 200, 25, false)
	pFern.Dark = true
	pLark := pool("LARK / SOL", "meteora", MeteoraPools, lark, WSOL, 0.035, 130, 30, true)
	w.SOLPool = &Pool{Address: Key("pool:SOL / USDC"), Name: "SOL / USDC", Dex: "orca", Program: OrcaWhirlpool,
		Token: &Token{Symbol: "SOL", Name: "Wrapped SOL", Mint: WSOL, Decimals: 9, P0: 1}, Quote: USDC, Rate: 6, DepthSOL: 1e6, FeeBps: 4, Listed: true, Created: Start.AddDate(-2, 0, 0)}

	// price walks, one point a minute
	for _, t := range w.Tokens {
		r := seed("walk", t.Symbol)
		v := make([]float64, minutes+120)
		x := math.Log(t.P0)
		for i := range v {
			x += r.NormFloat64()*t.Vol + 0.00002*math.Sin(float64(i)/700)
			v[i] = x
		}
		w.walk[t.Mint] = v
	}
	{
		r := seed("walk", "SOL")
		v := make([]float64, minutes+120)
		x := math.Log(152.0)
		for i := range v {
			x += r.NormFloat64() * 0.0006
			v[i] = x
		}
		w.solWalk = v
	}

	w.buildWallet(map[string]*Pool{"MOSS": pMoss, "MOSSU": pMossU, "KELP": pKelp, "TARN": pTarn, "WREN": pWren,
		"DUNE": pDune, "FERN": pFern, "FERNX": pFernX, "LARK": pLark})
	w.addMints()
	return w
}

func interp(v []float64, t time.Time) float64 {
	s := t.Sub(Start).Seconds() / 60
	if s < 0 {
		s = 0
	}
	i := int(s)
	if i >= len(v)-1 {
		return math.Exp(v[len(v)-1])
	}
	f := s - float64(i)
	return math.Exp(v[i]*(1-f) + v[i+1]*f)
}

// MarketSOL is a token's mid price in SOL at t.
func (w *World) MarketSOL(t *Token, at time.Time) float64 {
	if t.Mint == WSOL {
		return 1
	}
	return interp(w.walk[t.Mint], at)
}

// SOLUSD is SOL's dollar price at t.
func (w *World) SOLUSD(at time.Time) float64 { return interp(w.solWalk, at) }

// QuoteUSD is the dollar price of a pool's quote.
func (w *World) QuoteUSD(p *Pool, at time.Time) float64 {
	if p.Quote == USDC {
		return 1
	}
	return w.SOLUSD(at)
}

// Mid is the pool's mid price in its own quote.
func (w *World) Mid(p *Pool, at time.Time) float64 {
	m := w.MarketSOL(p.Token, at)
	if p.Token.Mint == WSOL {
		return w.SOLUSD(at)
	}
	if p.Quote == USDC {
		return m * w.SOLUSD(at)
	}
	return m
}

// Exec is the price a trade of sizeSOL gets in pool p at t: the mid moved
// by the pool's fee and by the trade's own size against the pool's depth.
func (w *World) Exec(p *Pool, at time.Time, side string, sizeSOL float64) float64 {
	imp := p.FeeBps/1e4 + 0.85*sizeSOL/p.DepthSOL
	m := w.Mid(p, at)
	if side == "buy" {
		return m * (1 + imp)
	}
	return m * (1 - imp)
}

// Trades are the pool's trades with from <= At < to, ordered by slot.
func (w *World) Trades(p *Pool, from, to time.Time) []Trade {
	if p.Dark || !p.Listed {
		return nil
	}
	var out []Trade
	h0 := from.Truncate(time.Hour)
	for h := h0; h.Before(to); h = h.Add(time.Hour) {
		for _, t := range w.hourTrades(p, h) {
			if !t.At.Before(from) && t.At.Before(to) {
				out = append(out, t)
			}
		}
	}
	for _, t := range append(append([]Trade{}, w.own[p.Address]...), w.ties[p.Address]...) {
		if !t.At.Before(from) && t.At.Before(to) {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Slot != out[j].Slot {
			return out[i].Slot < out[j].Slot
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (w *World) hourTrades(p *Pool, h time.Time) []Trade {
	if h.Before(Start.Add(-24*time.Hour)) || !h.Before(End.Add(48*time.Hour)) {
		return nil
	}
	r := seed("trades", p.Address, h.Format(time.RFC3339))
	// Poisson count
	lambda := p.Rate * 60
	n := 0
	if lambda > 0 {
		l, k, pr := math.Exp(-math.Min(lambda, 600)), 0, 1.0
		if lambda > 50 {
			n = int(math.Max(0, lambda+r.NormFloat64()*math.Sqrt(lambda)))
		} else {
			for {
				pr *= r.Float64()
				if pr <= l {
					break
				}
				k++
			}
			n = k
		}
	}
	out := make([]Trade, 0, n)
	for i := 0; i < n; i++ {
		at := h.Add(time.Duration(r.Float64() * float64(time.Hour))).Truncate(time.Millisecond * 400)
		side := "buy"
		if r.Float64() < 0.5 {
			side = "sell"
		}
		size := math.Exp(math.Log(0.9) + r.NormFloat64()*1.35)
		if p.Token.Mint == WSOL {
			size *= 20
		}
		px := w.Exec(p, at, side, size) * (1 + r.NormFloat64()*0.0002)
		qa := size
		if p.Quote == USDC && p.Token.Mint != WSOL {
			qa = size * w.SOLUSD(at)
		}
		if p.Token.Mint == WSOL {
			qa = size * px
		}
		ta := qa / px
		if p.Token.Mint == WSOL {
			ta = size
		}
		id := Key("trade:" + p.Address + h.Format(time.RFC3339) + itoa(i))
		out = append(out, Trade{ID: id[:24], Pool: p, TxHash: decode.Base58(SigOf("bg:" + id)), Sender: Key("trader:" + itoa(r.IntN(400))),
			Slot: SlotAt(at), At: at, Side: side, TokenAmt: ta, QuoteAmt: qa})
	}
	return out
}

// Candle is one minute bar.
type Candle struct {
	At                     time.Time
	Open, High, Low, Close float64
	Volume                 float64
}

// Candles are the pool's 1-minute candles from its trades, in the pool's
// quote (or in USD when usd is true), for minutes in [from, to). A minute
// with no trade has no candle, as on CoinGecko.
func (w *World) Candles(p *Pool, from, to time.Time, usd bool) []Candle {
	return w.FrameCandles(p, time.Minute, from, to, usd)
}

// FrameCandles are the pool's candles of length unit (a minute, an hour or
// a day) over [from, to).
func (w *World) FrameCandles(p *Pool, unit time.Duration, from, to time.Time, usd bool) []Candle {
	if unit > time.Minute {
		// the world trades around its month: longer candles need no hours far outside it
		if lo := Start.Add(-48 * time.Hour); from.Before(lo) {
			from = lo
		}
		if hi := End.Add(48 * time.Hour); to.After(hi) {
			to = hi
		}
		if !from.Before(to) {
			return nil
		}
	}
	ts := w.Trades(p, from.Truncate(unit), to)
	var out []Candle
	var cur *Candle
	for _, t := range ts {
		m := t.At.Truncate(unit)
		px := t.Price()
		vol := t.QuoteAmt * w.QuoteUSD(p, t.At)
		if usd {
			px *= w.QuoteUSD(p, t.At)
		}
		if cur == nil || !cur.At.Equal(m) {
			out = append(out, Candle{At: m, Open: px, High: px, Low: px, Close: px})
			cur = &out[len(out)-1]
		}
		cur.High = math.Max(cur.High, px)
		cur.Low = math.Min(cur.Low, px)
		cur.Close = px
		cur.Volume += vol
	}
	return out
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b [20]byte
	n := len(b)
	for i > 0 {
		n--
		b[n] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		n--
		b[n] = '-'
	}
	return string(b[n:])
}

func sortedKeys(m map[string]uint64) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// PoolByAddress finds a pool.
func (w *World) PoolByAddress(a string) *Pool {
	if a == w.SOLPool.Address {
		return w.SOLPool
	}
	for _, p := range w.Pools {
		if p.Address == a {
			return p
		}
	}
	return nil
}

// TokenByMint finds a token.
func (w *World) TokenByMint(m string) *Token {
	for _, t := range w.Tokens {
		if t.Mint == m {
			return t
		}
	}
	return nil
}
