package synth

import (
	"math"
	"sort"
	"time"
)

const rentToken = 2039280 // rent-exempt minimum of a token account

type event struct {
	at    time.Time
	kind  string // swap, solin, solout, tokin, tokout, approve, failed, t2t
	pool  *Pool
	pool2 *Pool // second pool of a route through two
	jup   bool
	side  string
	size  float64 // SOL for buys; fraction of holding for sells
	tie   bool
	tok   *Token
	amt   float64
	tag   string
}

func (w *World) buildWallet(p map[string]*Pool) {
	r := seed("wallet-schedule")
	var evs []event
	type pick struct {
		key    string
		weight float64
	}
	picks := []pick{{"MOSS", 25}, {"KELP", 18}, {"TARN", 10}, {"WREN", 14}, {"DUNE", 12}, {"LARK", 8}, {"FERN", 5}}
	tot := 0.0
	for _, k := range picks {
		tot += k.weight
	}
	holding := map[string]bool{}
	for d := 0; d < 30; d++ {
		n := 3 + r.IntN(5)
		for i := 0; i < n; i++ {
			at := Start.AddDate(0, 0, d).Add(time.Duration(2+r.Float64()*21) * time.Hour).Add(time.Duration(r.IntN(3600)) * time.Second).Truncate(time.Second)
			x := r.Float64() * tot
			key := picks[0].key
			for _, k := range picks {
				if x < k.weight {
					key = k.key
					break
				}
				x -= k.weight
			}
			e := event{at: at, kind: "swap"}
			switch key {
			case "MOSS":
				switch v := r.Float64(); {
				case v < 0.6:
					e.pool, e.jup = p["MOSS"], true
				case v < 0.8:
					e.pool = p["MOSS"]
				default:
					e.pool = p["MOSSU"]
				}
			case "KELP":
				e.pool, e.jup = p["KELP"], true
				if r.Float64() < 0.12 {
					e.pool2 = w.Pools[3] // the CLMM pool: a route through both
				}
			case "FERN":
				if r.Float64() < 0.5 {
					e.pool, e.jup = p["FERNX"], true
				} else {
					e.pool = p["FERN"]
				}
			default:
				e.pool = p[key]
			}
			sym := e.pool.Token.Symbol
			if holding[sym] && r.Float64() < 0.45 {
				e.side = "sell"
				e.size = 0.25 + 0.75*r.Float64()
				if r.Float64() < 0.35 {
					e.size = 1
					holding[sym] = false
				}
			} else {
				e.side = "buy"
				hi := math.Min(25, e.pool.DepthSOL/8)
				e.size = math.Exp(math.Log(0.3) + r.Float64()*(math.Log(hi)-math.Log(0.3)))
				holding[sym] = true
			}
			e.tie = r.Float64() < 0.14
			evs = append(evs, e)
		}
	}
	// what else a wallet does
	evs = append(evs,
		event{at: Start.Add(30 * time.Minute), kind: "solin", amt: 400, tag: "funding"},
		event{at: Start.AddDate(0, 0, 9).Add(5 * time.Hour), kind: "solout", amt: 12, tag: "out-1"},
		event{at: Start.AddDate(0, 0, 14).Add(9 * time.Hour), kind: "solin", amt: 40, tag: "in-2"},
		event{at: Start.AddDate(0, 0, 21).Add(13 * time.Hour), kind: "solout", amt: 25, tag: "out-2"},
		event{at: Start.AddDate(0, 0, 27).Add(16 * time.Hour), kind: "solout", amt: 3.5, tag: "out-3-new"},
		event{at: Start.AddDate(0, 0, 6).Add(11 * time.Hour), kind: "tokin", tok: p["TARN"].Token, amt: 250000, tag: "gift"},
		event{at: Start.AddDate(0, 0, 18).Add(2 * time.Hour), kind: "tokin", tok: p["LARK"].Token, amt: 4200, tag: "unasked"},
		event{at: Start.AddDate(0, 0, 23).Add(20 * time.Hour), kind: "tokout", tok: p["KELP"].Token, amt: 150, tag: "kelp-out"},
		event{at: Start.AddDate(0, 0, 12).Add(15 * time.Hour), kind: "approve", tok: p["MOSS"].Token, tag: "approve"},
		event{at: Start.AddDate(0, 0, 4).Add(17 * time.Hour), kind: "failed", pool: p["WREN"], tag: "fail-1"},
		event{at: Start.AddDate(0, 0, 19).Add(8 * time.Hour), kind: "failed", pool: p["DUNE"], tag: "fail-2"},
		event{at: Start.AddDate(0, 0, 16).Add(19 * time.Hour), kind: "t2t", pool: p["MOSS"], pool2: p["KELP"], tag: "t2t"},
	)
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].at.Before(evs[j].at) })

	// balances, carried through the month
	lam := uint64(2_500_000_000) // the wallet starts with 2.5 SOL
	usdc := uint64(3000_000000)  // and 3,000 USDC
	toks := map[string]uint64{}  // raw token balance by mint
	hasAcct := map[string]bool{}
	pr := seed("wallet-amounts")
	for i, e := range evs {
		label := e.kind + ":" + itoa(i) + ":" + e.tag
		slot := SlotAt(e.at)
		prio := uint64(pr.IntN(250_000))
		fee := 5000 + prio
		tip := uint64(0)
		if pr.Float64() < 0.4 {
			tip = uint64(10_000 + pr.IntN(900_000))
		}
		cb := Ix{Program: ComputeBudget, Data: append([]byte{3}, U64(prio*5)...)}
		spec := TxSpec{SigLabel: label, Slot: slot, BlockTime: e.at.Unix(), Signers: []string{w.Wallet}, Fee: fee,
			PreLamports: map[string]uint64{}, PostLamports: map[string]uint64{}}
		tx := &WalletTx{Label: label, Slot: slot, At: e.at, Kind: e.kind}
		switch e.kind {
		case "swap", "failed":
			pool := e.pool
			t := pool.Token
			ata := Key("ata:" + w.Wallet + t.Mint)
			vault := Key("vault:" + pool.Address + t.Mint)
			qvault := Key("vault:" + pool.Address + "quote")
			uata := Key("ata:" + w.Wallet + USDC)
			mid := w.MarketSOL(t, e.at)
			side := e.side
			sizeSOL := e.size
			raw := toks[t.Mint]
			if e.kind == "failed" {
				side, sizeSOL = "buy", 2
			}
			if side == "sell" {
				sizeSOL = float64(raw) / 1e6 * e.size * mid
				if sizeSOL < 0.01 {
					side, sizeSOL = "buy", 0.5
				}
			}
			// the swap's price: the pool's execution price, a timing drift
			// against the trader, and noise
			px := w.Exec(pool, e.at, side, sizeSOL)
			drift := math.Abs(pr.NormFloat64())*0.0006 + pr.NormFloat64()*0.0012
			if side == "buy" {
				px *= 1 + drift
			} else {
				px *= 1 - drift
			}
			var tokRaw uint64
			var quoteAmt float64 // whole quote units
			if side == "buy" {
				quoteAmt = sizeSOL
				if pool.Quote == USDC {
					quoteAmt = sizeSOL * w.SOLUSD(e.at)
				}
				tokRaw = uint64(quoteAmt / px * 1e6)
			} else {
				tokRaw = uint64(float64(raw) * e.size)
				if e.size >= 1 {
					tokRaw = raw
				}
				quoteAmt = float64(tokRaw) / 1e6 * px
			}
			// instructions
			venueIx := Ix{Program: pool.Program, Accounts: []string{pool.Address, vault, qvault, w.Wallet, ata}, Data: []byte{9, 1}}
			outer := []Ix{cb}
			inner := map[int][]Ix{}
			if e.jup {
				jix := Ix{Program: Jupiter, Accounts: []string{w.Wallet, ata, pool.Address}, Data: []byte{0xe5, 0x17, 0xcb, 0x97}}
				outer = append(outer, jix)
				in := []Ix{venueIx}
				if e.pool2 != nil {
					in = append(in, Ix{Program: e.pool2.Program, Accounts: []string{e.pool2.Address, Key("vault:" + e.pool2.Address + t.Mint)}, Data: []byte{9, 2}})
				}
				inner[1] = in
			} else {
				outer = append(outer, venueIx)
			}
			if tip > 0 {
				outer = append(outer, Ix{Program: SystemProgram, Accounts: []string{w.Wallet, JitoTip}, Data: append([]byte{2, 0, 0, 0}, U64(tip)...)})
			}
			spec.Outer, spec.Inner = outer, inner
			q := uint64(quoteAmt * 1e9)
			if pool.Quote == USDC {
				q = uint64(quoteAmt * 1e6)
			}
			newAcct := !hasAcct[t.Mint] && side == "buy"
			ataPre := uint64(rentToken)
			if newAcct {
				ataPre = 0
			}
			spec.PreLamports[w.Wallet] = lam
			spec.PreLamports[ata] = ataPre
			spec.PreLamports[qvault] = 900_000_000_000
			spec.PreLamports[JitoTip] = 5_000_000_000
			vaultTok := uint64(500_000_000_000_000)
			if e.kind == "failed" {
				spec.Failed = true
				spec.PostLamports[w.Wallet] = lam - fee
				lam -= fee
				spec.PreTok = []Balance{{ata, t.Mint, w.Wallet, raw, 6}, {vault, t.Mint, pool.Address, vaultTok, 6}}
				spec.PostTok = spec.PreTok
				tx.Kind = "failed"
				break
			}
			spec.PostLamports[ata] = rentToken
			spec.PostLamports[JitoTip] = 5_000_000_000 + tip
			rent := uint64(0)
			if newAcct {
				rent = rentToken
				hasAcct[t.Mint] = true
			}
			post := toks[t.Mint]
			vpost := vaultTok
			if side == "buy" {
				post += tokRaw
				vpost -= tokRaw
			} else {
				post -= tokRaw
				vpost += tokRaw
			}
			spec.PreTok = []Balance{{ata, t.Mint, w.Wallet, raw, 6}, {vault, t.Mint, pool.Address, vaultTok, 6}}
			spec.PostTok = []Balance{{ata, t.Mint, w.Wallet, post, 6}, {vault, t.Mint, pool.Address, vpost, 6}}
			if pool.Quote == USDC {
				uvault := Key("vault:" + pool.Address + USDC)
				up := usdc
				if side == "buy" {
					up -= q
				} else {
					up += q
				}
				spec.PreTok = append(spec.PreTok, Balance{uata, USDC, w.Wallet, usdc, 6}, Balance{uvault, USDC, pool.Address, 80_000_000_000, 6})
				spec.PostTok = append(spec.PostTok, Balance{uata, USDC, w.Wallet, up, 6}, Balance{uvault, USDC, pool.Address, 80_000_000_000 + usdc - up, 6})
				spec.PreLamports[uata] = rentToken
				usdc = up
				lam = lam - fee - tip - rent
				delete(spec.PreLamports, qvault)
			} else {
				if side == "buy" {
					lam = lam - q - fee - tip - rent
					spec.PostLamports[qvault] = 900_000_000_000 + q
				} else {
					lam = lam + q - fee - tip - rent
					spec.PostLamports[qvault] = 900_000_000_000 - q
				}
			}
			spec.PostLamports[w.Wallet] = lam
			toks[t.Mint] = post
			tx.SwapPool, tx.Side, tx.TokenAmt, tx.QuoteAmt = pool, side, float64(tokRaw)/1e6, quoteAmt
			if e.tie {
				bot := 2 + pr.Float64()*6
				bpx := w.Exec(pool, e.at, side, bot)
				bq := bot
				if pool.Quote == USDC {
					bq = bot * w.SOLUSD(e.at)
				}
				w.ties[pool.Address] = append(w.ties[pool.Address], Trade{ID: Key("tie:" + label)[:24], Pool: pool,
					TxHash: Key("tie-sig:"+label) + "x", Sender: Key("bot:1"), Slot: slot, At: e.at, Side: side, TokenAmt: bq / bpx, QuoteAmt: bq})
			}
		case "t2t":
			a, b := e.pool.Token, e.pool2.Token
			ataA, ataB := Key("ata:"+w.Wallet+a.Mint), Key("ata:"+w.Wallet+b.Mint)
			sellRaw := toks[a.Mint] / 5
			gotRaw := uint64(float64(sellRaw) * w.MarketSOL(a, e.at) / w.MarketSOL(b, e.at) * 0.985)
			spec.Outer = []Ix{cb, {Program: Jupiter, Accounts: []string{w.Wallet, ataA, ataB, e.pool.Address, e.pool2.Address}, Data: []byte{0xe5, 0x17}}}
			spec.Inner = map[int][]Ix{1: {{Program: e.pool.Program, Accounts: []string{e.pool.Address}, Data: []byte{9}}, {Program: e.pool2.Program, Accounts: []string{e.pool2.Address}, Data: []byte{9}}}}
			spec.PreLamports[w.Wallet] = lam
			spec.PreLamports[ataA], spec.PreLamports[ataB] = rentToken, rentToken
			lam -= fee
			spec.PostLamports[w.Wallet] = lam
			spec.PreTok = []Balance{{ataA, a.Mint, w.Wallet, toks[a.Mint], 6}, {ataB, b.Mint, w.Wallet, toks[b.Mint], 6}}
			toks[a.Mint] -= sellRaw
			toks[b.Mint] += gotRaw
			spec.PostTok = []Balance{{ataA, a.Mint, w.Wallet, toks[a.Mint], 6}, {ataB, b.Mint, w.Wallet, toks[b.Mint], 6}}
		case "solin", "solout":
			other := Key("counterparty:" + e.tag)
			amt := uint64(e.amt * 1e9)
			if e.kind == "solin" {
				spec.Signers = []string{other}
				spec.Outer = []Ix{{Program: SystemProgram, Accounts: []string{other, w.Wallet}, Data: append([]byte{2, 0, 0, 0}, U64(amt)...)}}
				spec.PreLamports[other] = amt + 1_000_000_000
				spec.PostLamports[other] = 1_000_000_000 - fee
				spec.PreLamports[w.Wallet] = lam
				lam += amt
				spec.PostLamports[w.Wallet] = lam
			} else {
				spec.Outer = []Ix{cb, {Program: SystemProgram, Accounts: []string{w.Wallet, other}, Data: append([]byte{2, 0, 0, 0}, U64(amt)...)}}
				spec.PreLamports[w.Wallet] = lam
				spec.PreLamports[other] = 3_000_000_000
				spec.PostLamports[other] = 3_000_000_000 + amt
				lam = lam - amt - fee
				spec.PostLamports[w.Wallet] = lam
			}
		case "tokin", "tokout":
			other := Key("counterparty:" + e.tag)
			ata := Key("ata:" + w.Wallet + e.tok.Mint)
			oata := Key("ata:" + other + e.tok.Mint)
			raw := uint64(e.amt * 1e6)
			if e.kind == "tokin" {
				spec.Signers = []string{other}
				spec.Outer = []Ix{{Program: TokenProgram, Accounts: []string{oata, ata, other}, Data: append([]byte{3}, U64(raw)...)}}
				spec.PreLamports[other] = 2_000_000_000
				spec.PostLamports[other] = 2_000_000_000 - fee
				spec.PreLamports[ata], spec.PostLamports[ata] = rentToken, rentToken
				if !hasAcct[e.tok.Mint] {
					spec.PreLamports[ata] = 0
					spec.PostLamports[other] -= rentToken
					hasAcct[e.tok.Mint] = true
				}
				spec.PreTok = []Balance{{oata, e.tok.Mint, other, raw * 3, 6}, {ata, e.tok.Mint, w.Wallet, toks[e.tok.Mint], 6}}
				toks[e.tok.Mint] += raw
				spec.PostTok = []Balance{{oata, e.tok.Mint, other, raw * 2, 6}, {ata, e.tok.Mint, w.Wallet, toks[e.tok.Mint], 6}}
				spec.PreLamports[w.Wallet], spec.PostLamports[w.Wallet] = lam, lam
			} else {
				if toks[e.tok.Mint] < raw {
					raw = toks[e.tok.Mint] / 2
				}
				spec.Outer = []Ix{cb, {Program: TokenProgram, Accounts: []string{ata, oata, w.Wallet}, Data: append([]byte{3}, U64(raw)...)}}
				spec.PreLamports[w.Wallet] = lam
				lam -= fee + rentToken
				spec.PostLamports[w.Wallet] = lam
				spec.PreLamports[oata], spec.PostLamports[oata] = 0, rentToken
				spec.PreLamports[ata], spec.PostLamports[ata] = rentToken, rentToken
				spec.PreTok = []Balance{{ata, e.tok.Mint, w.Wallet, toks[e.tok.Mint], 6}}
				toks[e.tok.Mint] -= raw
				spec.PostTok = []Balance{{ata, e.tok.Mint, w.Wallet, toks[e.tok.Mint], 6}, {oata, e.tok.Mint, other, raw, 6}}
			}
		case "approve":
			ata := Key("ata:" + w.Wallet + e.tok.Mint)
			delegate := Key("counterparty:delegate")
			spec.Outer = []Ix{cb, {Program: TokenProgram, Accounts: []string{ata, delegate, w.Wallet}, Data: append([]byte{4}, U64(math.MaxUint64)...)}}
			spec.PreLamports[w.Wallet] = lam
			lam -= fee
			spec.PostLamports[w.Wallet] = lam
		}
		tx.Sig, tx.Raw = Build(spec)
		w.Txs = append(w.Txs, tx)
		if tx.SwapPool != nil && tx.SwapPool.Listed && !tx.SwapPool.Dark {
			w.own[tx.SwapPool.Address] = append(w.own[tx.SwapPool.Address], Trade{ID: Key("own:" + label)[:24], Pool: tx.SwapPool,
				TxHash: tx.Sig, Sender: w.Wallet, Slot: slot, At: e.at, Side: tx.Side, TokenAmt: tx.TokenAmt, QuoteAmt: tx.QuoteAmt})
		}
	}
}
