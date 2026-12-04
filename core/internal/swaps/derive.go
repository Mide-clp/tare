// Package swaps turns one transaction into what the wallet did in it (F2
// Swap reader): the swaps it made, priced in their quote, its fees and
// tips, its other balance changes, and the facts the pool matcher needs.
//
// The balance changes come from the carried ledger decoder; the venue and
// router from the carried program table. Nothing here calls out.
package swaps

import (
	"encoding/binary"
	"encoding/json"
	"math/big"
	"sort"
	"strconv"
	"time"

	"github.com/mide-clp/tare/internal/ledger"
	"github.com/mide-clp/tare/internal/solana/decode"
	"github.com/mide-clp/tare/internal/venues"
)

// Quote mints.
const (
	WSOL = decode.WSOLMint
	USDC = decode.USDCMint
	USDT = ledger.USDTMint
)

// JitoTipAccounts are Jito's eight public tip accounts. A wallet's lamports
// sent to one of them are a tip, not part of the swap's price. [VERIFY: the
// list against Jito's getTipAccounts]
var JitoTipAccounts = []string{
	"96gYZGLnJYVFmbjzopPSU6QiEV5fGqZNyN9nmNhvrZU5",
	"HFqU5x63VTqvQss8hp11i4wVV8bD44PvwucfZ2bU7gRe",
	"Cw8CFyM9FkoMi7K7Crf6HNQqf4uEMzpKw6QNghXLvLkY",
	"ADaUMid9yfUytqMBgopwjb2DTLSokTSzL1zt6iGPaS49",
	"DfXygSm4jCyNCybVYYK6DwvWqjKee8pbDmJGcLWNDXjh",
	"ADuUkR4vqLUMWXxW9gh6D6L8pMSawimctcNZ5pGwDcEt",
	"DttWaMuVvTiduZRnguLF7jNxTgiMBZ1hyAumKUiL2KRL",
	"3AVi9Tg9Uo68tJfuvoKvqKNWKkC5wPdSSdeBnizKZ6jT",
}

// Labels knows tip and fee accounts.
type Labels map[string]ledger.AddressLabel

// Label is ledger.Labels.
func (l Labels) Label(a string) (ledger.AddressLabel, bool) { v, ok := l[a]; return v, ok }

// DefaultLabels are the tip accounts.
func DefaultLabels() Labels {
	l := Labels{}
	for _, a := range JitoTipAccounts {
		l[a] = ledger.LabelTipAccount
	}
	return l
}

// Kind of a balance change on the wallet's ledger.
type Kind string

const (
	KindSwap        Kind = "swap"
	KindTransferIn  Kind = "transfer_in"
	KindTransferOut Kind = "transfer_out"
	KindFee         Kind = "fee"
	KindTip         Kind = "tip"
	KindRent        Kind = "rent"
	KindOther       Kind = "other"
)

// Entry is one row of the wallet's ledger (H1 Your wallet).
type Entry struct {
	Kind         Kind
	Mint         string // "" for SOL
	AmountRaw    string // signed, raw units (lamports for SOL)
	Decimals     int
	Counterparty string // the other side's address, before hashing; "" when unknown
	Venue        string
}

// Leg is one swapped token in the transaction.
type Leg struct {
	Mint          string
	Side          string // buy or sell
	TokenRaw      string // unsigned
	TokenDecimals int
	QuoteMint     string
	QuoteRaw      string // unsigned, before fees
	QuoteDecimals int
	// Fees are on the first leg of a transaction only.
	FeeBase, FeePriority, Tip, FrontEndFee, RentDelta int64
	// LeftOut is set when the leg is not priced: token_to_token.
	LeftOut string
}

// TokenAmount is the leg's token amount in whole units.
func (l Leg) TokenAmount() float64 { return whole(l.TokenRaw, l.TokenDecimals) }

// QuoteAmount is the leg's quote amount in whole units.
func (l Leg) QuoteAmount() float64 { return whole(l.QuoteRaw, l.QuoteDecimals) }

// Price is quote per token.
func (l Leg) Price() float64 {
	t := l.TokenAmount()
	if t <= 0 {
		return 0
	}
	return l.QuoteAmount() / t
}

// QuoteIsSOL reports a SOL or wrapped SOL quote.
func (l Leg) QuoteIsSOL() bool {
	return l.QuoteMint == WSOL || l.QuoteMint == decode.Token2022NativeMint
}

// Facts is one transaction read for the wallet.
type Facts struct {
	Signature   string
	Slot        int64
	BlockTime   time.Time
	Failed      bool
	FeeLamports int64 // meta.fee when the wallet paid it, else 0
	FeePayer    bool
	Accounts    []string // every account the transaction touched, lookup tables resolved
	Route       venues.Route
	Legs        []Leg
	Entries     []Entry
	SOLDelta    int64 // the wallet's lamport change, fees included
	SOLAfter    int64 // the wallet's lamports after the transaction; -1 when unknown
	// Payments are the SOL the wallet sent, inside a trade, to accounts
	// outside the trade (trading-app fees and tips to sending services, F18).
	// They are out of the swap's quote and in its FrontEndFee.
	Payments []Payment
}

// Payment is SOL sent to one account outside the trade.
type Payment struct {
	Account  string
	Lamports int64
}

// Derive reads one getTransaction result for wallet.
func Derive(raw json.RawMessage, wallet string, labels ledger.Labels) (*Facts, error) {
	tx, err := decode.ParseNotification(raw)
	if err != nil {
		return nil, err
	}
	var meta struct {
		Slot      int64  `json:"slot"`
		BlockTime *int64 `json:"blockTime"`
		Meta      struct {
			Fee int64 `json:"fee"`
		} `json:"meta"`
	}
	_ = json.Unmarshal(raw, &meta)
	f := &Facts{Signature: tx.Signature, Slot: int64(tx.Slot), Failed: tx.Failed, Accounts: tx.Accounts}
	if f.Slot == 0 {
		f.Slot = meta.Slot
	}
	if tx.BlockTime != 0 {
		f.BlockTime = time.Unix(tx.BlockTime, 0).UTC()
	} else if meta.BlockTime != nil {
		f.BlockTime = time.Unix(*meta.BlockTime, 0).UTC()
	}
	wi := -1
	for i, a := range tx.Accounts {
		if a == wallet {
			wi = i
			break
		}
	}
	f.FeePayer = wi == 0
	if f.FeePayer {
		f.FeeLamports = meta.Meta.Fee
	}
	f.SOLAfter = -1
	if wi >= 0 && wi < len(tx.Meta.PostBalances) && wi < len(tx.Meta.PreBalances) {
		f.SOLDelta = int64(tx.Meta.PostBalances[wi]) - int64(tx.Meta.PreBalances[wi])
		f.SOLAfter = int64(tx.Meta.PostBalances[wi])
	}
	var outer, inner []string
	for _, ix := range tx.Outer {
		outer = append(outer, ix.Program)
	}
	keys := make([]int, 0, len(tx.Inner))
	for k := range tx.Inner {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	for _, k := range keys {
		for _, ix := range tx.Inner[k] {
			inner = append(inner, ix.Program)
		}
	}
	f.Route = venues.RouteOf(outer, inner)

	if f.Failed {
		if f.FeePayer && f.FeeLamports > 0 {
			f.Entries = append(f.Entries, Entry{Kind: KindFee, AmountRaw: neg(f.FeeLamports)})
		}
		return f, nil
	}

	paid := paidOut(tx, wi, labels)
	rows, err := decodeWith(raw, wallet, labels, paid)
	if err != nil {
		return nil, err
	}
	// A payment as large as half the trade is the trade itself (or a
	// transfer made alongside it), not a fee: decode again without it.
	if len(paid) > 0 {
		q := int64(0)
		for _, r := range rows {
			if r.QuoteMint == nil || *r.QuoteMint == WSOL || *r.QuoteMint == decode.Token2022NativeMint {
				if n, err := strconv.ParseInt(abs(r.QuoteRaw), 10, 64); err == nil && n > q {
					q = n
				}
			}
		}
		kept := map[string]int64{}
		for a, lam := range paid {
			if q > 0 && lam*2 < q {
				kept[a] = lam
			}
		}
		if len(kept) != len(paid) {
			paid = kept
			if rows, err = decodeWith(raw, wallet, labels, paid); err != nil {
				return nil, err
			}
		}
	}
	var feeBase, feePrio, tip, fe, rent int64
	haveFees := false
	for _, r := range rows {
		if r.FeeBase != 0 || r.FeePriority != 0 || r.Tip != 0 || r.FrontEndFee != 0 || r.RentDelta != 0 {
			feeBase, feePrio, tip, fe, rent = r.FeeBase, r.FeePriority, r.Tip, r.FrontEndFee, r.RentDelta
			haveFees = true
		}
	}
	if !haveFees && f.FeePayer {
		// no token rows: split the fee the same way the decoder does
		nsig := int64(1)
		feeBase = nsig * ledger.LamportsPerSignature
		if feeBase > f.FeeLamports {
			feeBase = f.FeeLamports
		}
		feePrio = f.FeeLamports - feeBase
		tip = tipsPaid(tx, wi, labels)
	}
	first := true
	for _, r := range rows {
		dec := 0
		if r.TokenDecimals != nil {
			dec = *r.TokenDecimals
		}
		switch r.Kind {
		case ledger.LedgerBuy, ledger.LedgerSell, ledger.LedgerComplex:
			l := Leg{Mint: r.Mint, Side: string(r.Kind), TokenRaw: abs(r.TokenDelta), TokenDecimals: dec,
				QuoteRaw: abs(r.QuoteRaw), QuoteDecimals: r.QuoteDecimals}
			if r.QuoteMint != nil {
				l.QuoteMint = *r.QuoteMint
			}
			if r.Kind == ledger.LedgerComplex {
				l.LeftOut = "token_to_token"
				l.Side = sideOf(r.TokenDelta)
				if l.QuoteMint == "" {
					l.QuoteMint = WSOL
					l.QuoteDecimals = 9
				}
			}
			if first {
				l.FeeBase, l.FeePriority, l.Tip, l.FrontEndFee, l.RentDelta = feeBase, feePrio, tip, fe, rent
				first = false
			}

			f.Legs = append(f.Legs, l)
			f.Entries = append(f.Entries, Entry{Kind: KindSwap, Mint: r.Mint, AmountRaw: r.TokenDelta, Decimals: dec, Venue: f.Route.Label()})
		case ledger.LedgerTransferIn, ledger.LedgerTransferOut:
			k := KindTransferIn
			if r.Kind == ledger.LedgerTransferOut {
				k = KindTransferOut
			}
			f.Entries = append(f.Entries, Entry{Kind: k, Mint: r.Mint, AmountRaw: r.TokenDelta, Decimals: dec,
				Counterparty: tokenCounterparty(tx, r.Mint, wallet, r.TokenDelta)})
		}
	}
	if len(f.Legs) > 0 && fe > 0 {
		var keys []string
		for a := range paid {
			keys = append(keys, a)
		}
		sort.Strings(keys)
		for _, a := range keys {
			f.Payments = append(f.Payments, Payment{Account: a, Lamports: paid[a]})
		}
	}
	if f.FeePayer {
		if feeBase+feePrio > 0 {
			f.Entries = append(f.Entries, Entry{Kind: KindFee, AmountRaw: neg(feeBase + feePrio)})
		}
		if tip > 0 {
			f.Entries = append(f.Entries, Entry{Kind: KindTip, AmountRaw: neg(tip)})
		}
		if fe > 0 {
			f.Entries = append(f.Entries, Entry{Kind: KindFee, AmountRaw: neg(fe), Venue: "front-end fee"})
		}
	}
	if rent != 0 {
		f.Entries = append(f.Entries, Entry{Kind: KindRent, AmountRaw: strconv.FormatInt(rent, 10)})
	}
	// SOL moved outside any swap: a plain transfer.
	if len(f.Legs) == 0 && wi >= 0 {
		rest := f.SOLDelta + f.FeeLamports + tip - rent
		if rest > ledger.TransferThreshold || rest < -ledger.TransferThreshold {
			k := KindTransferIn
			if rest < 0 {
				k = KindTransferOut
			}
			f.Entries = append(f.Entries, Entry{Kind: k, AmountRaw: strconv.FormatInt(rest, 10), Decimals: 9,
				Counterparty: solCounterparty(tx, wi, rest)})
		}
	}
	return f, nil
}

// withPaid adds this transaction's outside payments to the known labels, so
// the ledger decoder takes them out of the quote as front end fees.
type withPaid struct {
	base ledger.Labels
	paid map[string]int64
}

func (w withPaid) Label(a string) (ledger.AddressLabel, bool) {
	if _, ok := w.paid[a]; ok {
		return ledger.LabelFrontEndFee, true
	}
	if w.base == nil {
		return "", false
	}
	return w.base.Label(a)
}

func decodeWith(raw json.RawMessage, wallet string, labels ledger.Labels, paid map[string]int64) ([]ledger.LedgerRow, error) {
	l := labels
	if len(paid) > 0 {
		l = withPaid{base: labels, paid: paid}
	}
	d := ledger.Decoder{Labels: l}
	return d.Decode(raw, wallet, ledger.LedgerFromHistory)
}

// systemTransfer is the System Program's Transfer instruction.
const systemTransfer = 2

// paidOut finds SOL the wallet (the fee payer) sent to accounts outside the
// trade: System transfers it signed at the top of the transaction, or that a
// router program (one not in the venue table) made for it one level down.
// Transfers an exchange's own program makes are the pool's fee, already in
// the price, and are not looked at. Token accounts (wrapped SOL), the wallet
// itself and labelled accounts (Jito's tip accounts) are skipped, and so is
// an account that kept nothing (a temporary wrapped SOL account closed in
// the same transaction). [Heuristic, checked on the preview's wallets, 4 Dec]
func paidOut(tx *decode.Tx, wi int, labels ledger.Labels) map[string]int64 {
	if wi != 0 || tx.Failed {
		return nil
	}
	tok := map[int]bool{}
	for _, b := range tx.Meta.PreTokenBalances {
		tok[b.AccountIndex] = true
	}
	for _, b := range tx.Meta.PostTokenBalances {
		tok[b.AccountIndex] = true
	}
	n := len(tx.Accounts)
	if len(tx.Meta.PostBalances) < n {
		n = len(tx.Meta.PostBalances)
	}
	if len(tx.Meta.PreBalances) < n {
		n = len(tx.Meta.PreBalances)
	}
	sent := map[int]int64{}
	take := func(ix decode.Ix) {
		if ix.Program != ledger.SystemProgram || len(ix.Data) < 12 || len(ix.Accounts) < 2 {
			return
		}
		if binary.LittleEndian.Uint32(ix.Data) != systemTransfer || ix.Accounts[0] != wi {
			return
		}
		to := ix.Accounts[1]
		if to == wi || to < 0 || to >= n || tok[to] {
			return
		}
		if labels != nil {
			if _, ok := labels.Label(tx.Accounts[to]); ok {
				return
			}
		}
		sent[to] += int64(binary.LittleEndian.Uint64(ix.Data[4:12]))
	}
	for oi, ix := range tx.Outer {
		take(ix)
		if ix.Program == ledger.SystemProgram {
			continue
		}
		if _, known := venues.Programs[ix.Program]; known {
			continue
		}
		for _, in := range tx.Inner[oi] {
			if in.StackHeight == 2 {
				take(in)
			}
		}
	}
	out := map[string]int64{}
	for i, lam := range sent {
		net := int64(tx.Meta.PostBalances[i]) - int64(tx.Meta.PreBalances[i])
		if net <= 0 || lam <= 0 {
			continue
		}
		if lam > net {
			lam = net
		}
		out[tx.Accounts[i]] += lam
	}
	return out
}

func tipsPaid(tx *decode.Tx, wi int, labels ledger.Labels) int64 {
	if labels == nil || wi != 0 {
		return 0
	}
	var t int64
	for i, a := range tx.Accounts {
		if l, ok := labels.Label(a); ok && l == ledger.LabelTipAccount && i < len(tx.Meta.PostBalances) {
			t += int64(tx.Meta.PostBalances[i]) - int64(tx.Meta.PreBalances[i])
		}
	}
	if t < 0 {
		return 0
	}
	return t
}

// solCounterparty is the account whose lamports moved most the other way.
func solCounterparty(tx *decode.Tx, wi int, rest int64) string {
	best, bestV := "", int64(0)
	for i, a := range tx.Accounts {
		if i == wi || i >= len(tx.Meta.PostBalances) {
			continue
		}
		d := int64(tx.Meta.PostBalances[i]) - int64(tx.Meta.PreBalances[i])
		if (rest < 0 && d > bestV) || (rest > 0 && -d > bestV) {
			best, bestV = a, abs64(d)
		}
	}
	return best
}

// tokenCounterparty is the owner of the token account that moved the mint
// the other way.
func tokenCounterparty(tx *decode.Tx, mint, wallet, delta string) string {
	pre := map[int]*big.Int{}
	owner := map[int]string{}
	for _, b := range tx.Meta.PreTokenBalances {
		if b.Mint == mint {
			n, _ := new(big.Int).SetString(b.UITokenAmount.Amount, 10)
			pre[b.AccountIndex] = n
			owner[b.AccountIndex] = b.Owner
		}
	}
	in := len(delta) > 0 && delta[0] != '-'
	for _, b := range tx.Meta.PostTokenBalances {
		if b.Mint != mint || b.Owner == wallet {
			continue
		}
		n, _ := new(big.Int).SetString(b.UITokenAmount.Amount, 10)
		p := pre[b.AccountIndex]
		if p == nil {
			p = new(big.Int)
		}
		d := new(big.Int).Sub(n, p)
		if (in && d.Sign() < 0) || (!in && d.Sign() > 0) {
			return b.Owner
		}
	}
	return ""
}

func sideOf(delta string) string {
	if len(delta) > 0 && delta[0] == '-' {
		return "sell"
	}
	return "buy"
}

func abs(s string) string {
	if len(s) > 0 && s[0] == '-' {
		return s[1:]
	}
	return s
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func neg(v int64) string { return strconv.FormatInt(-v, 10) }

func whole(raw string, dec int) float64 {
	n, ok := new(big.Float).SetString(raw)
	if !ok {
		return 0
	}
	d := new(big.Float).SetFloat64(1)
	for i := 0; i < dec; i++ {
		d.Mul(d, big.NewFloat(10))
	}
	v, _ := new(big.Float).Quo(n, d).Float64()
	return v
}
