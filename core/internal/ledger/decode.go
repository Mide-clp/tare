// Package ledger is the MS ledger (the MS brief 5.1 and 5.2; workstream S2):
// a venue agnostic reading of one wallet's balance changes per transaction,
// the tape copy, the history reads, and the positions built from the
// ledger with FIFO lots and marked at exitable value.
//
// The decoder classifies by balance changes, never by a list of DEX
// programs: a row is a buy or a sell when one non quote mint moves one way
// and a quote asset (SOL, WSOL, USDC, USDT) the other. No address is ever
// put in a log line or an error string here.
package ledger

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"sort"
	"time"

	"github.com/mide-clp/tare/internal/solana/decode"
)

// Quote mints. SOL itself is the lamport balance; WSOL is the same asset
// wrapped, so a wrap or unwrap nets to zero. USDC and USDT are converted to
// SOL at the block's SOL price.
const (
	WSOLMint = decode.WSOLMint
	USDCMint = decode.USDCMint
	USDTMint = "Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB"
)

// Programs that move no value of their own: never a venue.
const (
	SystemProgram        = decode.DefaultPubkey
	TokenProgram         = "TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA"
	Token2022Program     = "TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb"
	AssocTokenProgram    = "ATokenGPvbdGVxr1b2hvZbsiqW5xWH25efTNsLJA8knL"
	ComputeBudgetProgram = "ComputeBudget111111111111111111111111111111"
	MemoProgram          = "MemoSq4gqABAXKb96qnH8TysNcWxMyWCqXgDLGmfcHr"
)

// LamportsPerSignature is Solana's base fee: meta.fee less this per
// required signature is the priority fee (the compute budget's unit price
// times its limit gives the same figure; the arithmetic on meta.fee also
// covers v1 messages, whose budget is in the config values).
const LamportsPerSignature = 5000

// TransferThreshold: a non quote mint whose quote leg nets to less than
// this many lamports (after fees, tips and rent are taken out) is a
// transfer, not a trade.
const TransferThreshold = 1000

// SOLPrice gives SOL's USD price at a block time, from the desk's own
// Jupiter Price v3 series (meme_market_mood.sol_usd). ok false leaves a
// stable quoted row unpriced (quote_delta_lamports null), never priced at
// today's SOL price.
type SOLPrice func(at time.Time) (usd float64, ok bool)

// Decoder turns getTransaction replies into ledger rows.
type Decoder struct {
	Labels Labels   // nil: no tip or front end fee is recognised
	Price  SOLPrice // nil: stable quoted rows stay unpriced
}

// ErrNotTx is returned for a reply that is not a transaction.
var ErrNotTx = errors.New("ledger: not a transaction reply")

// txView is the decoder's normalised view of a getTransaction reply.
type txView struct {
	sig       string
	slot      int64
	blockTime time.Time
	accounts  []string
	programs  []string // top level programs, in order
	nsig      int
	fee       int64
	failed    bool
	pre, post []int64
	preTok    []decode.TokenBalance
	postTok   []decode.TokenBalance
}

// view reads either encoding: json (message.accountKeys) or base64 (the
// shape Helius history and the desk's getTransaction reads return).
func view(raw json.RawMessage) (*txView, error) {
	var top struct {
		Result json.RawMessage `json:"result"`
	}
	body := raw
	if json.Unmarshal(raw, &top) == nil && len(top.Result) > 0 && string(top.Result) != "null" {
		body = top.Result
	}
	var res struct {
		Slot        int64           `json:"slot"`
		BlockTime   *int64          `json:"blockTime"`
		Transaction json.RawMessage `json:"transaction"`
		Meta        *struct {
			Err               json.RawMessage       `json:"err"`
			Fee               int64                 `json:"fee"`
			PreBalances       []int64               `json:"preBalances"`
			PostBalances      []int64               `json:"postBalances"`
			PreTokenBalances  []decode.TokenBalance `json:"preTokenBalances"`
			PostTokenBalances []decode.TokenBalance `json:"postTokenBalances"`
			LoadedAddresses   *struct {
				Writable []string `json:"writable"`
				Readonly []string `json:"readonly"`
			} `json:"loadedAddresses"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(body, &res); err != nil || len(res.Transaction) == 0 || res.Meta == nil {
		return nil, ErrNotTx
	}
	v := &txView{slot: res.Slot, fee: res.Meta.Fee, pre: res.Meta.PreBalances, post: res.Meta.PostBalances,
		preTok: res.Meta.PreTokenBalances, postTok: res.Meta.PostTokenBalances}
	if res.BlockTime != nil {
		v.blockTime = time.Unix(*res.BlockTime, 0).UTC()
	}
	v.failed = len(res.Meta.Err) > 0 && string(res.Meta.Err) != "null"
	t := res.Transaction
	switch {
	case len(t) > 0 && t[0] == '{':
		var tx struct {
			Signatures []string `json:"signatures"`
			Message    struct {
				AccountKeys  []json.RawMessage `json:"accountKeys"`
				Instructions []struct {
					ProgramIDIndex int    `json:"programIdIndex"`
					ProgramID      string `json:"programId"`
				} `json:"instructions"`
				Header struct {
					NumRequiredSignatures int `json:"numRequiredSignatures"`
				} `json:"header"`
			} `json:"message"`
		}
		if err := json.Unmarshal(t, &tx); err != nil {
			return nil, ErrNotTx
		}
		for _, k := range tx.Message.AccountKeys {
			var s string
			if json.Unmarshal(k, &s) != nil {
				var o struct {
					Pubkey string `json:"pubkey"`
				}
				_ = json.Unmarshal(k, &o)
				s = o.Pubkey
			}
			v.accounts = append(v.accounts, s)
		}
		if la := res.Meta.LoadedAddresses; la != nil {
			v.accounts = append(append(v.accounts, la.Writable...), la.Readonly...)
		}
		for _, ix := range tx.Message.Instructions {
			p := ix.ProgramID
			if p == "" && ix.ProgramIDIndex >= 0 && ix.ProgramIDIndex < len(v.accounts) {
				p = v.accounts[ix.ProgramIDIndex]
			}
			v.programs = append(v.programs, p)
		}
		v.nsig = tx.Message.Header.NumRequiredSignatures
		if v.nsig == 0 {
			v.nsig = len(tx.Signatures)
		}
		if len(tx.Signatures) > 0 {
			v.sig = tx.Signatures[0]
		}
	default:
		dt, err := decode.ParseNotification(body)
		if err != nil {
			return nil, ErrNotTx
		}
		v.sig = dt.Signature
		v.accounts = dt.Accounts
		for _, ix := range dt.Outer {
			v.programs = append(v.programs, ix.Program)
		}
		v.nsig = wireSigners(t)
	}
	if v.nsig <= 0 {
		v.nsig = 1
	}
	return v, nil
}

// wireSigners reads the required signature count from a base64 wire: the
// first byte of a legacy or v0 transaction (a compact u16 below 128), the
// header's first byte after the version byte of a v1 one.
func wireSigners(enc json.RawMessage) int {
	var pair []string
	if json.Unmarshal(enc, &pair) != nil || len(pair) != 2 {
		return 0
	}
	b, err := base64.StdEncoding.DecodeString(pair[0])
	if err != nil || len(b) < 2 {
		return 0
	}
	if b[0] == 0x81 {
		return int(b[1])
	}
	return int(b[0] & 0x7f)
}

func isQuote(mint string) bool {
	return mint == WSOLMint || mint == USDCMint || mint == USDTMint || mint == decode.Token2022NativeMint
}

func isStable(mint string) bool { return mint == USDCMint || mint == USDTMint }

func neutral(p string) bool {
	switch p {
	case SystemProgram, TokenProgram, Token2022Program, AssocTokenProgram, ComputeBudgetProgram, MemoProgram, "":
		return true
	}
	return false
}

func lamports(v []int64, i int) int64 {
	if i < 0 || i >= len(v) {
		return 0
	}
	return v[i]
}

// Decode turns one transaction into the wallet's ledger rows (5.1). A
// transaction the wallet is not in, a failed one, and one where only quote
// assets moved (a WSOL wrap, a plain SOL transfer) give no rows. Fees are
// on the first row of the transaction (rows sorted by mint) and zero on the
// others, so a sum over rows never counts a fee twice.
func (d *Decoder) Decode(raw json.RawMessage, wallet string, source LedgerSource) ([]LedgerRow, error) {
	v, err := view(raw)
	if err != nil {
		return nil, err
	}
	if v.failed {
		return nil, nil
	}
	wi := -1
	for i, a := range v.accounts {
		if a == wallet {
			wi = i
			break
		}
	}
	// Token accounts the wallet owns, by account index.
	type tokAcct struct {
		mint     string
		decimals int
		pre, pst *big.Int
	}
	owned := map[int]*tokAcct{}
	add := func(tb decode.TokenBalance, post bool) {
		if tb.Owner != wallet {
			return
		}
		a := owned[tb.AccountIndex]
		if a == nil {
			a = &tokAcct{mint: tb.Mint, decimals: tb.UITokenAmount.Decimals, pre: new(big.Int), pst: new(big.Int)}
			owned[tb.AccountIndex] = a
		}
		n, ok := new(big.Int).SetString(tb.UITokenAmount.Amount, 10)
		if !ok {
			n = new(big.Int)
		}
		if post {
			a.pst = n
		} else {
			a.pre = n
		}
	}
	for _, tb := range v.preTok {
		add(tb, false)
	}
	for _, tb := range v.postTok {
		add(tb, true)
	}
	if wi < 0 && len(owned) == 0 {
		return nil, nil
	}
	// Per mint deltas; WSOL and the other quotes kept apart.
	deltas := map[string]*big.Int{}
	decimals := map[string]int{}
	var wsolDelta int64
	stable := map[string]*big.Int{}
	var rent int64
	for idx, a := range owned {
		dlt := new(big.Int).Sub(a.pst, a.pre)
		lam := lamports(v.post, idx) - lamports(v.pre, idx)
		switch {
		case a.mint == WSOLMint || a.mint == decode.Token2022NativeMint:
			wsolDelta += dlt.Int64()
			rent -= lam - dlt.Int64() // the account's lamports carry the wrapped SOL and its rent
		case isStable(a.mint):
			if stable[a.mint] == nil {
				stable[a.mint] = new(big.Int)
			}
			stable[a.mint].Add(stable[a.mint], dlt)
			decimals[a.mint] = a.decimals
			rent -= lam
		default:
			if deltas[a.mint] == nil {
				deltas[a.mint] = new(big.Int)
			}
			deltas[a.mint].Add(deltas[a.mint], dlt)
			decimals[a.mint] = a.decimals
			rent -= lam
		}
	}
	// rent is the change in the rent the wallet's token accounts hold, signed
	// from the wallet: paid (an account opened) is negative, refunded (an
	// account closed) positive. A deposit, never PnL.
	rentDelta := rent
	var mints []string
	for m, dl := range deltas {
		if dl.Sign() != 0 {
			mints = append(mints, m)
		}
	}
	sort.Strings(mints)
	if len(mints) == 0 {
		return nil, nil
	}
	payer := wi == 0
	var solDelta int64
	if wi >= 0 {
		solDelta = lamports(v.post, wi) - lamports(v.pre, wi)
	}
	// Rent for the wallet's token accounts that someone else paid (a sender
	// opening the wallet's account) is not the wallet's deposit.
	if !payer && rentDelta < 0 && solDelta+wsolDelta >= 0 {
		rentDelta = 0
	}
	var feeBase, feePrio, tip, feFee int64
	if payer {
		feeBase = int64(v.nsig) * LamportsPerSignature
		if feeBase > v.fee {
			feeBase = v.fee
		}
		feePrio = v.fee - feeBase
	}
	// Tips and front end fees: lamports labelled accounts received, counted
	// only when the wallet signed and paid, and never more than it spent.
	if payer && d.Labels != nil {
		for i, a := range v.accounts {
			if i == wi {
				continue
			}
			got := lamports(v.post, i) - lamports(v.pre, i)
			if got <= 0 {
				continue
			}
			if l, ok := d.Labels.Label(a); ok {
				switch l {
				case LabelTipAccount:
					tip += got
				case LabelFrontEndFee, LabelFeeAccount:
					feFee += got
				}
			}
		}
		spent := -solDelta - wsolDelta
		if spent < 0 {
			spent = 0
		}
		// Tare change: on a sell the wallet's SOL goes up, so "spent" is
		// zero even when it paid a tip. When the wallet is the only signer
		// nobody else can have paid the labelled accounts, so the guard is
		// applied only to transactions with other signers.
		if tip+feFee > spent && v.nsig > 1 {
			tip, feFee = 0, 0 // the labelled accounts were paid by someone else
		}
	}
	// The quote leg before fees: the wallet's SOL change with the network
	// fee, tips, front end fees and rent put back, plus its WSOL change.
	solQuote := solDelta + wsolDelta
	if payer {
		solQuote += v.fee
	}
	solQuote += tip + feFee - rentDelta
	quoteMint := WSOLMint
	var quote *int64
	q := solQuote
	quote = &q
	quoteRaw := big.NewInt(solQuote).String()
	quoteDec := 9
	if abs(solQuote) < TransferThreshold {
		for m, amt := range stable {
			if amt.Sign() == 0 {
				continue
			}
			quoteMint = m
			quoteRaw = amt.String()
			quoteDec = decimals[m]
			quote = nil
			if d.Price != nil {
				if usd, ok := d.Price(v.blockTime); ok && usd > 0 {
					f, _ := new(big.Float).SetInt(amt).Float64()
					l := int64(f / pow10(decimals[m]) / usd * 1e9)
					quote = &l
				}
			}
			break
		}
	}
	venue := ""
	for _, p := range v.programs {
		if !neutral(p) {
			venue = p
			break
		}
	}
	self := payer
	rows := make([]LedgerRow, 0, len(mints))
	for i, m := range mints {
		dl := deltas[m]
		dec := decimals[m]
		r := LedgerRow{Wallet: wallet, Signature: v.sig, Mint: m, Slot: v.slot, BlockTime: v.blockTime,
			TokenDelta: dl.String(), TokenDecimals: &dec, FeePayerSelf: &self, Source: source,
			QuoteRaw: quoteRaw, QuoteDecimals: quoteDec}
		if venue != "" {
			vp := venue
			r.VenueProgram = &vp
		}
		if i == 0 {
			r.FeeBase, r.FeePriority, r.Tip, r.FrontEndFee, r.RentDelta = feeBase, feePrio, tip, feFee, rentDelta
		}
		switch {
		case len(mints) > 1:
			r.Kind = LedgerComplex
			if i == 0 {
				qm := quoteMint
				r.QuoteMint = &qm
				r.QuoteDeltaLamports = quote
			}
		case quote == nil && quoteMint != WSOLMint:
			// a stable leg with no SOL price at the block: a trade, unpriced
			qm := quoteMint
			r.QuoteMint = &qm
			if dl.Sign() > 0 {
				r.Kind = LedgerBuy
			} else {
				r.Kind = LedgerSell
			}
		case abs(*quote) < TransferThreshold:
			if dl.Sign() > 0 {
				r.Kind = LedgerTransferIn
			} else {
				r.Kind = LedgerTransferOut
			}
		case dl.Sign() > 0 && *quote < 0:
			r.Kind = LedgerBuy
			qm := quoteMint
			r.QuoteMint, r.QuoteDeltaLamports = &qm, quote
		case dl.Sign() < 0 && *quote > 0:
			r.Kind = LedgerSell
			qm := quoteMint
			r.QuoteMint, r.QuoteDeltaLamports = &qm, quote
		default:
			// tokens and SOL moved the same way: not a trade (an airdrop with
			// a refund, a send that also paid someone)
			if dl.Sign() > 0 {
				r.Kind = LedgerTransferIn
			} else {
				r.Kind = LedgerTransferOut
			}
		}
		rows = append(rows, r)
	}
	return rows, nil
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func pow10(n int) float64 {
	f := 1.0
	for i := 0; i < n; i++ {
		f *= 10
	}
	return f
}
